package store

// These tests describe the PostgreSQL store contract (ADR-004) without a real
// database: a hand-written database/sql/driver records every statement and its
// parameters and returns canned rows. No mock library is involved.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// calculationColumns is the column order a SELECT is expected to scan: one
// column per Calculation field, created_at last.
var calculationColumns = []string{"id", "operator", "left", "right", "result", "status", "created_at"}

// rowValues flattens a Calculation into driver values matching
// calculationColumns.
func rowValues(c Calculation) []driver.Value {
	return []driver.Value{c.ID, c.Operator, c.Left, c.Right, c.Result, c.Status, c.CreatedAt}
}

// recordedQuery is one statement the fake driver saw.
type recordedQuery struct {
	query string
	args  []driver.Value
}

// replyFunc decides what the fake database answers for one statement.
type replyFunc func(query string, args []driver.Value) (columns []string, rows [][]driver.Value, err error)

// fakeDB records statements and answers through reply.
type fakeDB struct {
	mu      sync.Mutex
	queries []recordedQuery
	reply   replyFunc
	// affected is the row count Exec reports; openFake sets it to 1.
	affected int64
}

func (db *fakeDB) record(query string, args []driver.Value) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.queries = append(db.queries, recordedQuery{query: query, args: append([]driver.Value(nil), args...)})
}

func (db *fakeDB) recorded() []recordedQuery {
	db.mu.Lock()
	defer db.mu.Unlock()
	return append([]recordedQuery(nil), db.queries...)
}

// fakeDriver hands out connections that share one fakeDB.
type fakeDriver struct{ db *fakeDB }

func (d *fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{db: d.db}, nil }

type fakeConn struct{ db *fakeDB }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return &fakeStmt{db: c.db, query: query}, nil
}

func (c *fakeConn) Close() error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) { return &fakeTx{}, nil }

type fakeTx struct{}

func (*fakeTx) Commit() error   { return nil }
func (*fakeTx) Rollback() error { return nil }

type fakeStmt struct {
	db    *fakeDB
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.db.record(s.query, args)
	if s.db.reply != nil {
		if _, _, err := s.db.reply(s.query, args); err != nil {
			return nil, err
		}
	}
	return driver.RowsAffected(s.db.affected), nil
}

func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.db.record(s.query, args)
	var columns []string
	var rows [][]driver.Value
	if s.db.reply != nil {
		var err error
		columns, rows, err = s.db.reply(s.query, args)
		if err != nil {
			return nil, err
		}
	}
	return &fakeRows{columns: columns, values: rows}, nil
}

type fakeRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *fakeRows) Columns() []string { return r.columns }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}

var (
	registerMu     sync.Mutex
	driverSequence int
)

// openFake registers a fresh fake driver and opens a *sql.DB against it. A
// unique driver name per call avoids sql.Register's duplicate panic.
func openFake(t *testing.T, reply replyFunc) (*sql.DB, *fakeDB) {
	t.Helper()
	registerMu.Lock()
	driverSequence++
	name := fmt.Sprintf("store-fake-%d", driverSequence)
	registerMu.Unlock()

	db := &fakeDB{reply: reply, affected: 1}
	sql.Register(name, &fakeDriver{db: db})

	sqlDB, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("open fake database: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB, db
}

// singleQuery returns the only statement the fake saw.
func singleQuery(t *testing.T, db *fakeDB) recordedQuery {
	t.Helper()
	queries := db.recorded()
	if len(queries) != 1 {
		t.Fatalf("expected exactly one statement, got %d: %#v", len(queries), queries)
	}
	return queries[0]
}

// requireMentionsCalculations checks the statement targets the calculations
// table without pinning its exact text.
func requireMentionsCalculations(t *testing.T, query string) {
	t.Helper()
	if !strings.Contains(strings.ToLower(query), "calculations") {
		t.Fatalf("statement must name the calculations table, got %q", query)
	}
}

// requireArgs checks the parameter values, in order.
func requireArgs(t *testing.T, got []driver.Value, want ...driver.Value) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("parameter count = %d, want %d (got %#v, want %#v)", len(got), len(want), got, want)
	}
	for i := range want {
		if !sameValue(got[i], want[i]) {
			t.Fatalf("parameter %d = %#v, want %#v (all: %#v)", i, got[i], want[i], got)
		}
	}
}

func sameValue(got, want driver.Value) bool {
	if gt, ok := got.(time.Time); ok {
		wt, ok := want.(time.Time)
		return ok && gt.Equal(wt)
	}
	return got == want
}

// requireCalculation compares every field; timestamps by instant.
func requireCalculation(t *testing.T, got, want Calculation) {
	t.Helper()
	if got.ID != want.ID || got.Operator != want.Operator || got.Left != want.Left ||
		got.Right != want.Right || got.Result != want.Result || got.Status != want.Status {
		t.Fatalf("calculation = %#v, want %#v", got, want)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("created_at = %v, want %v", got.CreatedAt, want.CreatedAt)
	}
}

func sampleCalculation() Calculation {
	return Calculation{
		ID:        "calc-1",
		Operator:  "+",
		Left:      "1",
		Right:     "2",
		Result:    "3",
		Status:    "done",
		CreatedAt: time.Date(2026, 12, 20, 10, 11, 12, 0, time.UTC),
		OwnerSub:  "auth0|owner-1",
		OwnerName: "Ada Lovelace",
	}
}

// insertColumns returns the column names of the INSERT's column list, in
// order and lowercased. It reads the first parenthesised group of the
// statement, which is the column list, not the ON CONFLICT target.
func insertColumns(t *testing.T, query string) []string {
	t.Helper()
	open := strings.Index(query, "(")
	close := strings.Index(query, ")")
	if open < 0 || close < open {
		t.Fatalf("INSERT without a column list: %q", query)
	}
	parts := strings.Split(query[open+1:close], ",")
	columns := make([]string, 0, len(parts))
	for _, part := range parts {
		columns = append(columns, strings.ToLower(strings.TrimSpace(part)))
	}
	return columns
}

// requireInsertArgs checks that every parameter sits at the position of its
// column and that all wanted columns are written. It does not pin the column
// order, only the column-to-value mapping.
func requireInsertArgs(t *testing.T, q recordedQuery, want map[string]driver.Value) {
	t.Helper()
	columns := insertColumns(t, q.query)
	if len(columns) != len(q.args) {
		t.Fatalf("INSERT has %d columns but %d parameters", len(columns), len(q.args))
	}
	seen := make(map[string]bool, len(columns))
	for i, column := range columns {
		value, ok := want[column]
		if !ok {
			t.Fatalf("INSERT writes unexpected column %q (all: %v)", column, columns)
		}
		seen[column] = true
		if !sameValue(q.args[i], value) {
			t.Fatalf("parameter for %q = %#v, want %#v", column, q.args[i], value)
		}
	}
	for column := range want {
		if !seen[column] {
			t.Fatalf("INSERT misses column %q (all: %v)", column, columns)
		}
	}
}

func TestSaveInsertsAllFields(t *testing.T) {
	sqlDB, fake := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, nil
	})
	c := sampleCalculation()

	if err := New(sqlDB).Save(context.Background(), c); err != nil {
		t.Fatalf("Save: unexpected error: %v", err)
	}

	q := singleQuery(t, fake)
	requireMentionsCalculations(t, q.query)
	if !strings.Contains(strings.ToUpper(q.query), "INSERT") {
		t.Fatalf("Save must INSERT (or upsert), got %q", q.query)
	}
	requireInsertArgs(t, q, map[string]driver.Value{
		"id":            c.ID,
		"operator":      c.Operator,
		"left_operand":  c.Left,
		"right_operand": c.Right,
		"result":        c.Result,
		"status":        c.Status,
		"created_at":    c.CreatedAt,
		"owner_sub":     c.OwnerSub,
		"owner_name":    c.OwnerName,
	})
}

func TestSavePropagatesDriverError(t *testing.T) {
	driverErr := errors.New("driver: disk full")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, driverErr
	})

	err := New(sqlDB).Save(context.Background(), sampleCalculation())
	if !errors.Is(err, driverErr) {
		t.Fatalf("Save must propagate the driver error, got %v", err)
	}
}

func TestResultReturnsCalculation(t *testing.T) {
	want := sampleCalculation()
	sqlDB, _ := openFake(t, func(query string, args []driver.Value) ([]string, [][]driver.Value, error) {
		requireMentionsCalculations(t, query)
		requireArgs(t, args, want.ID)
		return calculationColumns, [][]driver.Value{rowValues(want)}, nil
	})

	got, err := New(sqlDB).Result(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("Result: unexpected error: %v", err)
	}
	requireCalculation(t, got, want)
}

func TestResultUnknownIDIsErrNotFound(t *testing.T) {
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return calculationColumns, nil, nil
	})

	_, err := New(sqlDB).Result(context.Background(), "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Result must return ErrNotFound for an unknown id, got %v", err)
	}
}

func TestResultPropagatesSQLError(t *testing.T) {
	sqlErr := errors.New("driver: connection reset")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, sqlErr
	})

	_, err := New(sqlDB).Result(context.Background(), "calc-1")
	if !errors.Is(err, sqlErr) {
		t.Fatalf("Result must propagate the SQL error, got %v", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("a SQL error must not be reported as ErrNotFound: %v", err)
	}
}

func TestHistoryReturnsNewestFirstWithLimit(t *testing.T) {
	base := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	newest := Calculation{ID: "newest", Operator: "+", Left: "1", Right: "1", Result: "2", Status: "done", CreatedAt: base.Add(2 * time.Hour)}
	middle := Calculation{ID: "middle", Operator: "-", Left: "2", Right: "1", Result: "1", Status: "done", CreatedAt: base.Add(time.Hour)}
	oldest := Calculation{ID: "oldest", Operator: "*", Left: "2", Right: "2", Result: "4", Status: "done", CreatedAt: base}

	sqlDB, fake := openFake(t, func(query string, args []driver.Value) ([]string, [][]driver.Value, error) {
		requireMentionsCalculations(t, query)
		upper := strings.ToUpper(query)
		if !strings.Contains(upper, "ORDER BY") || !strings.Contains(upper, "DESC") {
			t.Fatalf("History must order newest first, got %q", query)
		}
		requireArgs(t, args, int64(3))
		return calculationColumns, [][]driver.Value{rowValues(newest), rowValues(middle), rowValues(oldest)}, nil
	})

	got, err := New(sqlDB).History(context.Background(), 3)
	if err != nil {
		t.Fatalf("History: unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("History returned %d rows, want 3", len(got))
	}
	requireCalculation(t, got[0], newest)
	requireCalculation(t, got[1], middle)
	requireCalculation(t, got[2], oldest)

	if q := singleQuery(t, fake); len(q.args) != 1 {
		t.Fatalf("limit must be passed as one parameter, got %#v", q.args)
	}
}

func TestHistoryPropagatesSQLError(t *testing.T) {
	sqlErr := errors.New("driver: query timeout")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, sqlErr
	})

	_, err := New(sqlDB).History(context.Background(), 10)
	if !errors.Is(err, sqlErr) {
		t.Fatalf("History must propagate the SQL error, got %v", err)
	}
}

func TestHistoryForOwnerFiltersOwnerAndLimits(t *testing.T) {
	const owner = "auth0|owner-1"
	sqlDB, _ := openFake(t, func(query string, args []driver.Value) ([]string, [][]driver.Value, error) {
		requireMentionsCalculations(t, query)
		upper := strings.ToUpper(query)
		where := strings.Index(upper, "WHERE")
		order := strings.Index(upper, "ORDER BY")
		if where < 0 || order < 0 || order < where {
			t.Fatalf("HistoryForOwner must filter before ordering, got %q", query)
		}
		if filter := upper[where:order]; !strings.Contains(filter, "OWNER_SUB") {
			t.Fatalf("HistoryForOwner must filter on owner_sub, got %q", query)
		}
		if !strings.Contains(upper[order:], "DESC") {
			t.Fatalf("HistoryForOwner must order newest first, got %q", query)
		}
		if !strings.Contains(upper, "LIMIT") {
			t.Fatalf("HistoryForOwner must cap the result with LIMIT, got %q", query)
		}
		requireArgs(t, args, owner, int64(5))
		return calculationColumns, nil, nil
	})

	if _, err := New(sqlDB).HistoryForOwner(context.Background(), owner, 5); err != nil {
		t.Fatalf("HistoryForOwner: unexpected error: %v", err)
	}
}

func TestHistoryForOwnerPropagatesSQLError(t *testing.T) {
	sqlErr := errors.New("driver: query timeout")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, sqlErr
	})

	_, err := New(sqlDB).HistoryForOwner(context.Background(), "auth0|owner-1", 10)
	if !errors.Is(err, sqlErr) {
		t.Fatalf("HistoryForOwner must propagate the SQL error, got %v", err)
	}
}

// TestAdminHistoryReturnsUnionAcrossOwners pins US-009: the admin view is the
// union of every owner's retained rows (at most 10 per owner, 30 in total),
// not a single row per owner.
func TestAdminHistoryReturnsUnionAcrossOwners(t *testing.T) {
	base := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	rows := []Calculation{
		{ID: "a-newest", Operator: "+", Left: "1", Right: "1", Result: "2", Status: "done", CreatedAt: base.Add(3 * time.Hour), OwnerSub: "owner-a"},
		{ID: "a-older", Operator: "+", Left: "2", Right: "2", Result: "4", Status: "done", CreatedAt: base.Add(2 * time.Hour), OwnerSub: "owner-a"},
		{ID: "b-only", Operator: "-", Left: "5", Right: "3", Result: "2", Status: "done", CreatedAt: base.Add(time.Hour), OwnerSub: "owner-b"},
	}

	sqlDB, _ := openFake(t, func(query string, args []driver.Value) ([]string, [][]driver.Value, error) {
		requireMentionsCalculations(t, query)
		upper := strings.ToUpper(query)
		// The buggy query ranked each owner's rows and kept only rank 1.
		if strings.Contains(upper, "RANK = 1") || strings.Contains(upper, "RANK=1") {
			t.Fatalf("AdminHistory must not collapse each owner to its newest row, got %q", query)
		}
		if !strings.Contains(upper, "ORDER BY") || !strings.Contains(upper, "DESC") {
			t.Fatalf("AdminHistory must order newest first, got %q", query)
		}
		if !strings.Contains(upper, "LIMIT") {
			t.Fatalf("AdminHistory must cap the result with LIMIT, got %q", query)
		}
		requireArgs(t, args, int64(30))
		values := make([][]driver.Value, 0, len(rows))
		for _, row := range rows {
			values = append(values, rowValues(row))
		}
		return calculationColumns, values, nil
	})

	got, err := New(sqlDB).AdminHistory(context.Background(), 30)
	if err != nil {
		t.Fatalf("AdminHistory: unexpected error: %v", err)
	}
	if len(got) != len(rows) {
		t.Fatalf("AdminHistory returned %d rows, want %d (all rows of both owners)", len(got), len(rows))
	}
	for i, want := range rows {
		requireCalculation(t, got[i], want)
	}
}

func TestAdminHistoryPropagatesSQLError(t *testing.T) {
	sqlErr := errors.New("driver: connection reset")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, sqlErr
	})

	_, err := New(sqlDB).AdminHistory(context.Background(), 30)
	if !errors.Is(err, sqlErr) {
		t.Fatalf("AdminHistory must propagate the SQL error, got %v", err)
	}
}

// TestPruneKeepsNewestPerOwner pins FR-026 and US-008: retention keeps the
// newest rows of every owner and never deletes another owner's rows just
// because one owner has more than keep rows.

func TestPruneKeepsNewestPerOwner(t *testing.T) {
	sqlDB, fake := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, nil
	})

	got, err := New(sqlDB).Prune(context.Background(), 10)
	if err != nil {
		t.Fatalf("Prune: unexpected error: %v", err)
	}
	// The fake reports RowsAffected(1); Prune must return that count.
	if got != 1 {
		t.Fatalf("Prune returned %d, want the fake's RowsAffected (1)", got)
	}

	q := singleQuery(t, fake)
	requireMentionsCalculations(t, q.query)
	upper := strings.ToUpper(q.query)
	if !strings.Contains(upper, "DELETE") {
		t.Fatalf("Prune must DELETE, got %q", q.query)
	}
	// The kept set is computed per owner: without owner_sub the global newest
	// rows win and one busy owner can wipe out every other owner.
	if !strings.Contains(upper, "OWNER_SUB") {
		t.Fatalf("Prune must scope retention to each owner (owner_sub), got %q", q.query)
	}
	if !strings.Contains(upper, "ORDER BY") || !strings.Contains(upper, "DESC") {
		t.Fatalf("Prune must keep the newest rows per owner (ORDER BY ... DESC), got %q", q.query)
	}
	requireArgs(t, q.args, int64(10))
}

func TestPruneNonPositiveKeepDoesNotDelete(t *testing.T) {
	for _, keep := range []int{0, -5} {
		t.Run(fmt.Sprintf("keep=%d", keep), func(t *testing.T) {
			sqlDB, fake := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
				return nil, nil, nil
			})

			if _, err := New(sqlDB).Prune(context.Background(), keep); err == nil {
				t.Fatalf("Prune(%d) must return an error", keep)
			}
			if queries := fake.recorded(); len(queries) != 0 {
				t.Fatalf("Prune(%d) must not execute SQL, got %#v", keep, queries)
			}
		})
	}
}

func TestPrunePropagatesDriverError(t *testing.T) {
	driverErr := errors.New("driver: deadlock")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, driverErr
	})

	_, err := New(sqlDB).Prune(context.Background(), 10)
	if !errors.Is(err, driverErr) {
		t.Fatalf("Prune must propagate the driver error, got %v", err)
	}
}

func TestUpdateResultUpdatesResultAndStatus(t *testing.T) {
	sqlDB, fake := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, nil
	})

	if err := New(sqlDB).UpdateResult(context.Background(), "calc-1", "5", "done"); err != nil {
		t.Fatalf("UpdateResult: unexpected error: %v", err)
	}

	q := singleQuery(t, fake)
	requireMentionsCalculations(t, q.query)
	upper := strings.ToUpper(q.query)
	if !strings.Contains(upper, "UPDATE") {
		t.Fatalf("UpdateResult must UPDATE, got %q", q.query)
	}
	if !strings.Contains(upper, "SET") {
		t.Fatalf("UpdateResult must SET columns, got %q", q.query)
	}
	requireArgs(t, q.args, "5", "done", "calc-1")
}

func TestUpdateResultNoMatchingRowIsErrNotFound(t *testing.T) {
	sqlDB, fake := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, nil
	})
	fake.affected = 0

	err := New(sqlDB).UpdateResult(context.Background(), "missing", "5", "done")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateResult must return ErrNotFound when no row matches, got %v", err)
	}
}

func TestUpdateResultPropagatesDriverError(t *testing.T) {
	driverErr := errors.New("driver: lock timeout")
	sqlDB, _ := openFake(t, func(string, []driver.Value) ([]string, [][]driver.Value, error) {
		return nil, nil, driverErr
	})

	err := New(sqlDB).UpdateResult(context.Background(), "calc-1", "5", "done")
	if !errors.Is(err, driverErr) {
		t.Fatalf("UpdateResult must propagate the driver error, got %v", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("a driver error must not be reported as ErrNotFound: %v", err)
	}
}
