// Package store persists calculations in PostgreSQL and provides the read
// and retention paths described in SPECS 7.4, ADR-004 and architecture 4.3/6.
// It depends only on the standard database/sql interfaces.
package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound is returned when a requested calculation does not exist. It is
// matchable with errors.Is.
var ErrNotFound = errors.New("store: not found")

// Calculation is a single stored calculation as documented in SPECS 7.4.
type Calculation struct {
	ID        string
	Operator  string
	Left      string
	Right     string
	Result    string
	Status    string
	CreatedAt time.Time
	OwnerSub  string
	OwnerName string
}

// Postgres is a calculation store backed by a PostgreSQL database.
type Postgres struct {
	db *sql.DB
}

// New returns a Postgres store that uses db for all reads and writes.
func New(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

const calcColumns = "id, operator, left_operand, right_operand, result, status, created_at, owner_sub, owner_name"

// insertQuery writes the eight non-timestamp columns; created_at is set by
// the database DEFAULT now() (FR-024).
const insertQuery = `INSERT INTO calculations (id, operator, left_operand, right_operand, result, status, owner_sub, owner_name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

// saveLockQuery serialises retention per owner for the duration of the Save
// transaction (FR-026).
const saveLockQuery = `SELECT pg_advisory_xact_lock(hashtext($1))`

// retentionDeleteQuery deletes every row of one owner except the newest 10.
const retentionDeleteQuery = `DELETE FROM calculations
WHERE id IN (
    SELECT id FROM (
        SELECT id, row_number() OVER (PARTITION BY owner_sub ORDER BY created_at DESC) AS rn
        FROM calculations
        WHERE owner_sub = $1
    ) AS ranked
    WHERE rn > 10
)`

const resultQuery = `SELECT ` + calcColumns + `
FROM calculations
WHERE id = $1`

const updateResultQuery = `UPDATE calculations
SET result = $1, status = $2
WHERE id = $3`

const historyQuery = `SELECT ` + calcColumns + `
FROM calculations
ORDER BY created_at DESC
LIMIT $1`

const historyForOwnerQuery = `SELECT ` + calcColumns + `
FROM calculations
WHERE owner_sub = $1
ORDER BY created_at DESC
LIMIT $2`

// adminHistoryQuery returns the union of the newest 10 rows per owner, newest
// first, capped by the caller-supplied limit.
const adminHistoryQuery = `SELECT ` + calcColumns + `
FROM (
    SELECT ` + calcColumns + `, row_number() OVER (PARTITION BY owner_sub ORDER BY created_at DESC) AS rn
    FROM calculations
) AS ranked
WHERE rn <= 10
ORDER BY created_at DESC
LIMIT $1`

const pruneQuery = `DELETE FROM calculations
WHERE id IN (
    SELECT id FROM (
        SELECT id, row_number() OVER (PARTITION BY owner_sub ORDER BY created_at DESC) AS rn
        FROM calculations
    ) AS ranked
    WHERE rn > $1
)`

// adminHistoryMax is the hard cap on AdminHistory's effective limit (ADR-004).
const adminHistoryMax = 30

// Save inserts c and enforces per-owner retention inside a single
// transaction: it takes a per-owner advisory lock, inserts the row and then
// deletes every row of that owner except the newest 10. Any failure rolls the
// transaction back and is returned.
func (p *Postgres) Save(ctx context.Context, c Calculation) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, saveLockQuery, c.OwnerSub); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, insertQuery,
		c.ID, c.Operator, c.Left, c.Right,
		nullableResult(c.Result), c.Status, c.OwnerSub, c.OwnerName,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, retentionDeleteQuery, c.OwnerSub); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Result returns the calculation with the given id. It returns ErrNotFound
// when no such calculation exists and propagates any other database error.
func (p *Postgres) Result(ctx context.Context, id string) (Calculation, error) {
	row := p.db.QueryRowContext(ctx, resultQuery, id)
	c, err := scanCalc(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Calculation{}, ErrNotFound
	}
	if err != nil {
		return Calculation{}, err
	}
	return c, nil
}

// UpdateResult sets the result and status of the calculation identified by
// id. It returns ErrNotFound when the id matches no stored calculation and
// propagates any other database error.
func (p *Postgres) UpdateResult(ctx context.Context, id, result, status string) error {
	res, err := p.db.ExecContext(ctx, updateResultQuery, nullableResult(result), status, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// History returns up to limit calculations, newest first.
func (p *Postgres) History(ctx context.Context, limit int) ([]Calculation, error) {
	return p.queryAll(ctx, historyQuery, int64(limit))
}

// HistoryForOwner returns up to limit calculations belonging to ownerSub,
// newest first.
func (p *Postgres) HistoryForOwner(ctx context.Context, ownerSub string, limit int) ([]Calculation, error) {
	return p.queryAll(ctx, historyForOwnerQuery, ownerSub, int64(limit))
}

// AdminHistory returns the union of the newest 10 rows per owner, newest
// first. The effective limit is capped at 30 regardless of the requested
// limit.
func (p *Postgres) AdminHistory(ctx context.Context, limit int) ([]Calculation, error) {
	if limit > adminHistoryMax {
		limit = adminHistoryMax
	}
	return p.queryAll(ctx, adminHistoryQuery, int64(limit))
}

// Prune deletes every calculation except the newest keep rows per owner and
// returns the number of deleted rows. keep must be positive.
func (p *Postgres) Prune(ctx context.Context, keep int) (int64, error) {
	if keep <= 0 {
		return 0, errors.New("store: keep must be positive")
	}
	res, err := p.db.ExecContext(ctx, pruneQuery, int64(keep))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// queryAll executes query with args and scans all resulting rows into
// calculations.
func (p *Postgres) queryAll(ctx context.Context, query string, args ...any) ([]Calculation, error) {
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Calculation
	for rows.Next() {
		c, err := scanCalc(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// scanCalc reads a single calculation row using scan. The result column is
// nullable and is mapped to the empty string.
func scanCalc(scan func(dest ...any) error) (Calculation, error) {
	var c Calculation
	var result sql.NullString
	err := scan(
		&c.ID, &c.Operator, &c.Left, &c.Right,
		&result, &c.Status, &c.CreatedAt, &c.OwnerSub, &c.OwnerName,
	)
	if err != nil {
		return Calculation{}, err
	}
	c.Result = result.String
	return c, nil
}

// nullableResult maps the empty string to SQL NULL so that an uncomputed
// result stays NULL rather than an empty text value.
func nullableResult(s string) any {
	if s == "" {
		return nil
	}
	return s
}
