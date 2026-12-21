// Package store persists calculations in PostgreSQL (ADR-004).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound reports that no calculation exists for the requested id.
var ErrNotFound = errors.New("store: calculation not found")

// Calculation is one row of the calculations table. Operands and result are
// exact decimal text; CreatedAt is the only timestamp.
type Calculation struct {
	ID        string
	Operator  string
	Left      string
	Right     string
	Result    string
	Status    string
	CreatedAt time.Time
}

// Postgres is the PostgreSQL-backed history store.
type Postgres struct {
	db *sql.DB
}

// New wraps an open database handle.
func New(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

const insertCalculation = `
INSERT INTO calculations (id, operator, left_operand, right_operand, result, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
	operator = EXCLUDED.operator,
	left_operand = EXCLUDED.left_operand,
	right_operand = EXCLUDED.right_operand,
	result = EXCLUDED.result,
	status = EXCLUDED.status,
	created_at = EXCLUDED.created_at`

// Save inserts a calculation or replaces the row with the same id.
func (p *Postgres) Save(ctx context.Context, c Calculation) error {
	if _, err := p.db.ExecContext(ctx, insertCalculation,
		c.ID, c.Operator, c.Left, c.Right, c.Result, c.Status, c.CreatedAt,
	); err != nil {
		return fmt.Errorf("store: save calculation %q: %w", c.ID, err)
	}
	return nil
}

const selectCalculation = `
SELECT id, operator, left_operand, right_operand, result, status, created_at
FROM calculations
WHERE id = $1`

// Result returns the calculation with the given id, or ErrNotFound.
func (p *Postgres) Result(ctx context.Context, id string) (Calculation, error) {
	row := p.db.QueryRowContext(ctx, selectCalculation, id)

	var c Calculation
	err := row.Scan(&c.ID, &c.Operator, &c.Left, &c.Right, &c.Result, &c.Status, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Calculation{}, fmt.Errorf("store: result %q: %w", id, ErrNotFound)
	}
	if err != nil {
		return Calculation{}, fmt.Errorf("store: result %q: %w", id, err)
	}
	return c, nil
}

const selectHistory = `
SELECT id, operator, left_operand, right_operand, result, status, created_at
FROM calculations
ORDER BY created_at DESC
LIMIT $1`

const pruneCalculations = `
DELETE FROM calculations
WHERE id NOT IN (
	SELECT id FROM calculations
	ORDER BY created_at DESC
	LIMIT $1
)`

// Prune deletes all calculations except the newest keep rows and returns the
// number of deleted rows. A non-positive keep is rejected without SQL.
func (p *Postgres) Prune(ctx context.Context, keep int) (int64, error) {
	if keep <= 0 {
		return 0, fmt.Errorf("store: prune: keep must be positive, got %d", keep)
	}
	res, err := p.db.ExecContext(ctx, pruneCalculations, int64(keep))
	if err != nil {
		return 0, fmt.Errorf("store: prune: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: prune rows affected: %w", err)
	}
	return affected, nil
}

const updateCalculationResult = `
UPDATE calculations
SET result = $1, status = $2
WHERE id = $3`

// UpdateResult sets result and status of the calculation with the given id.
// It returns ErrNotFound when no row matches and propagates driver errors.
func (p *Postgres) UpdateResult(ctx context.Context, id, result, status string) error {
	res, err := p.db.ExecContext(ctx, updateCalculationResult, result, status, id)
	if err != nil {
		return fmt.Errorf("store: update result %q: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: update result %q rows affected: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("store: update result %q: %w", id, ErrNotFound)
	}
	return nil
}

// History returns the newest calculations first, at most limit rows.
func (p *Postgres) History(ctx context.Context, limit int) ([]Calculation, error) {
	rows, err := p.db.QueryContext(ctx, selectHistory, int64(limit))
	if err != nil {
		return nil, fmt.Errorf("store: history: %w", err)
	}
	// rows.Err() below reports any error that matters; Close only releases the cursor.
	defer func() { _ = rows.Close() }()

	var history []Calculation
	for rows.Next() {
		var c Calculation
		if err := rows.Scan(&c.ID, &c.Operator, &c.Left, &c.Right, &c.Result, &c.Status, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: history scan: %w", err)
		}
		history = append(history, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: history: %w", err)
	}
	return history, nil
}
