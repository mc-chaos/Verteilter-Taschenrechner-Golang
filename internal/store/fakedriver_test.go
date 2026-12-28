package store

// Hand-written database/sql/driver fake. No external mock package, no real
// database. It records every interaction (SQL text, args, transaction
// boundaries) and answers through a per-test responder function.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

// fakeEvent records one interaction with the fake database.
type fakeEvent struct {
	kind  string // "exec", "query", "begin", "commit", "rollback"
	query string
	args  []driver.Value
	tx    int // transaction id, 0 outside a transaction
}

type fakeRecorder struct {
	mu      sync.Mutex
	events  []fakeEvent
	txSeq   int
	respond func(query string, args []driver.Value) (driver.Result, driver.Rows, error)
}

func (r *fakeRecorder) record(kind, query string, args []driver.Value, tx int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fakeEvent{kind: kind, query: query, args: args, tx: tx})
}

func (r *fakeRecorder) nextTxID() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.txSeq++
	return r.txSeq
}

func (r *fakeRecorder) snapshot() []fakeEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]fakeEvent, len(r.events))
	copy(out, r.events)
	return out
}

func (r *fakeRecorder) answer(query string, args []driver.Value) (driver.Result, driver.Rows, error) {
	r.mu.Lock()
	fn := r.respond
	r.mu.Unlock()
	if fn == nil {
		return fakeResult{affected: 1}, &fakeRows{}, nil
	}
	return fn(query, args)
}

var fakeDriverSeq int

// newFakeDB opens a *sql.DB backed by the fake driver. The responder may be
// nil (default: exec affects one row, queries return zero rows).
func newFakeDB(t *testing.T, respond func(string, []driver.Value) (driver.Result, driver.Rows, error)) (*sql.DB, *fakeRecorder) {
	t.Helper()
	fakeDriverSeq++
	rec := &fakeRecorder{respond: respond}
	name := fmt.Sprintf("store-fake-%d", fakeDriverSeq)
	sql.Register(name, fakeDriver{rec: rec})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("sql.Open(fake): %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db, rec
}

type fakeDriver struct{ rec *fakeRecorder }

func (d fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{rec: d.rec}, nil }

type fakeConn struct {
	rec   *fakeRecorder
	curTx int
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return &fakeStmt{c: c, query: query}, nil
}
func (c *fakeConn) Close() error               { return nil }
func (c *fakeConn) Ping(context.Context) error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	id := c.rec.nextTxID()
	c.curTx = id
	c.rec.record("begin", "", nil, id)
	return &fakeTx{c: c, id: id}, nil
}

func namedToValues(na []driver.NamedValue) []driver.Value {
	args := make([]driver.Value, len(na))
	for i, a := range na {
		args[i] = a.Value
	}
	return args
}

func (c *fakeConn) ExecContext(_ context.Context, query string, na []driver.NamedValue) (driver.Result, error) {
	args := namedToValues(na)
	c.rec.record("exec", query, args, c.curTx)
	res, _, err := c.rec.answer(query, args)
	if err != nil {
		return nil, err
	}
	if res == nil {
		res = fakeResult{affected: 1}
	}
	return res, nil
}

func (c *fakeConn) QueryContext(_ context.Context, query string, na []driver.NamedValue) (driver.Rows, error) {
	args := namedToValues(na)
	c.rec.record("query", query, args, c.curTx)
	_, rows, err := c.rec.answer(query, args)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = &fakeRows{}
	}
	return rows, nil
}

type fakeTx struct {
	c  *fakeConn
	id int
}

func (t *fakeTx) Commit() error {
	t.c.rec.record("commit", "", nil, t.id)
	t.c.curTx = 0
	return nil
}

func (t *fakeTx) Rollback() error {
	t.c.rec.record("rollback", "", nil, t.id)
	t.c.curTx = 0
	return nil
}

type fakeStmt struct {
	c     *fakeConn
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.c.ExecContext(context.Background(), s.query, valuesToNamed(args))
}

func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.c.QueryContext(context.Background(), s.query, valuesToNamed(args))
}

func valuesToNamed(args []driver.Value) []driver.NamedValue {
	na := make([]driver.NamedValue, len(args))
	for i, a := range args {
		na[i] = driver.NamedValue{Ordinal: i + 1, Value: a}
	}
	return na
}

type fakeResult struct{ affected int64 }

func (r fakeResult) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("fake: LastInsertId not supported")
}
func (r fakeResult) RowsAffected() (int64, error) { return r.affected, nil }

type fakeRows struct {
	cols []string
	data [][]driver.Value
	pos  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.pos])
	r.pos++
	return nil
}

// normSQL lowercases and collapses whitespace so contract checks do not
// depend on formatting.
func normSQL(q string) string {
	return strings.Join(strings.Fields(strings.ToLower(q)), " ")
}

// firstExec returns the index of the first recorded exec whose normalized
// SQL contains marker, or -1.
func firstExec(evts []fakeEvent, marker string) int {
	for i, ev := range evts {
		if ev.kind == "exec" && strings.Contains(normSQL(ev.query), marker) {
			return i
		}
	}
	return -1
}

// txBounds returns the first begin/commit/rollback index for a transaction
// id (-1 when absent).
func txBounds(evts []fakeEvent, tx int) (begin, commit, rollback int) {
	begin, commit, rollback = -1, -1, -1
	for i, ev := range evts {
		if ev.tx != tx {
			continue
		}
		switch ev.kind {
		case "begin":
			if begin == -1 {
				begin = i
			}
		case "commit":
			if commit == -1 {
				commit = i
			}
		case "rollback":
			if rollback == -1 {
				rollback = i
			}
		}
	}
	return
}
