package store

// Contract tests for the PostgreSQL store (TASK-34.4, SPECS 7.4, FR-024,
// FR-026, ADR-004, architecture 4.3/6). They test behaviour and the SQL
// contract, not exact SQL strings.

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sampleCalc() Calculation {
	return Calculation{
		ID:        "0b9c6a2e-0000-4000-8000-000000000001",
		Operator:  "+",
		Left:      "12",
		Right:     "30",
		Result:    "42",
		Status:    "done",
		CreatedAt: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
		OwnerSub:  "sub-alice",
		OwnerName: "Alice",
	}
}

// --- helpers ---------------------------------------------------------------

func calcValue(c Calculation, col string) (driver.Value, bool) {
	switch col {
	case "id":
		return c.ID, true
	case "operator":
		return c.Operator, true
	case "left_operand":
		return c.Left, true
	case "right_operand":
		return c.Right, true
	case "result":
		return c.Result, true
	case "status":
		return c.Status, true
	case "created_at":
		return c.CreatedAt, true
	case "owner_sub":
		return c.OwnerSub, true
	case "owner_name":
		return c.OwnerName, true
	}
	// Tolerate wrappers such as coalesce(result, '').
	for _, name := range []string{"id", "operator", "left_operand", "right_operand", "result", "status", "created_at", "owner_sub", "owner_name"} {
		if strings.Contains(col, name) {
			return calcValue(c, name)
		}
	}
	return nil, false
}

var selectListRe = regexp.MustCompile(`(?s)^select\s+(.*?)\s+from\s`)

// selectColumns derives the result column order from the SELECT list so the
// fake answers whatever explicit column order the implementation uses.
func selectColumns(query string) ([]string, error) {
	n := normSQL(query)
	m := selectListRe.FindStringSubmatch(n)
	if m == nil {
		return nil, fmt.Errorf("fake: cannot parse SELECT list from %q", query)
	}
	list := strings.TrimSpace(m[1])
	if list == "*" {
		// SPECS 7.4 table order.
		return []string{"id", "left_operand", "right_operand", "operator", "result", "created_at", "owner_sub", "owner_name", "status"}, nil
	}
	var cols []string
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if i := strings.Index(item, " as "); i >= 0 {
			item = strings.TrimSpace(item[i+4:])
		}
		cols = append(cols, item)
	}
	return cols, nil
}

// calcRows builds result rows in the order of the query's SELECT list.
func calcRows(query string, nullResult bool, cs ...Calculation) (driver.Rows, error) {
	cols, err := selectColumns(query)
	if err != nil {
		return nil, err
	}
	r := &fakeRows{cols: cols}
	for _, c := range cs {
		row := make([]driver.Value, len(cols))
		for i, col := range cols {
			v, ok := calcValue(c, col)
			if !ok {
				return nil, fmt.Errorf("fake: unsupported SELECT column %q in %q", col, query)
			}
			if col == "result" && nullResult {
				v = nil
			}
			row[i] = v
		}
		r.data = append(r.data, row)
	}
	return r, nil
}

func argEqual(got, want driver.Value) bool {
	if wt, ok := want.(time.Time); ok {
		switch g := got.(type) {
		case time.Time:
			return g.Equal(wt)
		case string:
			pt, err := time.Parse(time.RFC3339Nano, g)
			return err == nil && pt.Equal(wt)
		}
		return false
	}
	return got == want
}

func asInt64(v driver.Value) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func argsContainInt(args []driver.Value, want int64) bool {
	for _, a := range args {
		if n, ok := asInt64(a); ok && n == want {
			return true
		}
	}
	return false
}

func argsContainString(args []driver.Value, want string) bool {
	for _, a := range args {
		if s, ok := a.(string); ok && s == want {
			return true
		}
	}
	return false
}

var (
	insertRe    = regexp.MustCompile(`insert into calculations\s*\(([^)]*)\)\s*values\s*\(([^)]*)\)`)
	placeholdRe = regexp.MustCompile(`^\$(\d+)$`)
)

// assertInsertMapping checks that every documented column except created_at
// is bound to the matching Calculation field via its placeholder. created_at
// must NOT be written by the INSERT (FR-024: the database DEFAULT sets it).
func assertInsertMapping(t *testing.T, ev fakeEvent, c Calculation) {
	t.Helper()
	n := normSQL(ev.query)
	m := insertRe.FindStringSubmatch(n)
	if m == nil {
		t.Fatalf("Save SQL is not an INSERT INTO calculations with a column list: %q", ev.query)
	}
	var cols, vals []string
	for _, s := range strings.Split(m[1], ",") {
		cols = append(cols, strings.TrimSpace(s))
	}
	for _, s := range strings.Split(m[2], ",") {
		vals = append(vals, strings.TrimSpace(s))
	}
	if len(cols) != len(vals) {
		t.Fatalf("INSERT column count %d != value count %d: %q", len(cols), len(vals), ev.query)
	}
	want := map[string]driver.Value{
		"id": c.ID, "operator": c.Operator, "left_operand": c.Left,
		"right_operand": c.Right, "result": c.Result, "status": c.Status,
		"owner_sub": c.OwnerSub, "owner_name": c.OwnerName,
	}
	seen := map[string]bool{}
	for i, col := range cols {
		seen[col] = true
		pm := placeholdRe.FindStringSubmatch(vals[i])
		if pm == nil {
			t.Errorf("column %s is not bound to a placeholder (value %q)", col, vals[i])
			continue
		}
		idx, _ := strconv.Atoi(pm[1])
		if idx < 1 || idx > len(ev.args) {
			t.Errorf("column %s bound to %s but only %d args given", col, vals[i], len(ev.args))
			continue
		}
		got := ev.args[idx-1]
		if col == "result" && c.Result == "" && (got == nil || got == "") {
			continue // nullable until computed
		}
		if !argEqual(got, want[col]) {
			t.Errorf("column %s: arg %v (%T) != expected %v", col, got, got, want[col])
		}
	}
	for _, req := range []string{"id", "operator", "left_operand", "right_operand", "result", "status", "owner_sub", "owner_name"} {
		if !seen[req] {
			t.Errorf("INSERT is missing column %s", req)
		}
	}
	if seen["created_at"] {
		t.Errorf("INSERT must not write created_at; the database DEFAULT sets it (FR-024)")
	}
	if len(cols) != 8 {
		t.Errorf("INSERT must list exactly the 8 non-timestamp columns, got %d: %v", len(cols), cols)
	}
}

func findCalcInsert(t *testing.T, rec *fakeRecorder) fakeEvent {
	t.Helper()
	for _, ev := range rec.snapshot() {
		if ev.kind == "exec" && strings.Contains(normSQL(ev.query), "insert into calculations") {
			return ev
		}
	}
	t.Fatalf("no INSERT INTO calculations recorded; events: %+v", rec.snapshot())
	return fakeEvent{}
}

func findQuery(t *testing.T, rec *fakeRecorder) fakeEvent {
	t.Helper()
	for _, ev := range rec.snapshot() {
		if ev.kind == "query" && strings.Contains(normSQL(ev.query), "calculations") {
			return ev
		}
	}
	t.Fatalf("no SELECT on calculations recorded; events: %+v", rec.snapshot())
	return fakeEvent{}
}

// --- Save ------------------------------------------------------------------

func TestSaveInsertsDocumentedColumnsWithoutCreatedAt(t *testing.T) {
	db, rec := newFakeDB(t, nil)
	c := sampleCalc()
	if err := New(db).Save(context.Background(), c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	assertInsertMapping(t, findCalcInsert(t, rec), c)
}

func TestSavePendingRowAllowsEmptyResult(t *testing.T) {
	db, rec := newFakeDB(t, nil)
	c := sampleCalc()
	c.Result = ""
	c.Status = "pending"
	if err := New(db).Save(context.Background(), c); err != nil {
		t.Fatalf("Save(pending): %v", err)
	}
	assertInsertMapping(t, findCalcInsert(t, rec), c)
}

func TestSavePropagatesSQLError(t *testing.T) {
	boom := errors.New("db down")
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return nil, nil, boom
	})
	err := New(db).Save(context.Background(), sampleCalc())
	if !errors.Is(err, boom) {
		t.Fatalf("Save error = %v, want wrapped %v", err, boom)
	}
}

// FR-026 / SPECS 7.4: retention runs after every insert, in the SAME
// transaction, under a per-owner advisory lock, keeping the newest 10 rows
// of that owner.
func TestSaveEnforcesRetentionInOneTransaction(t *testing.T) {
	db, rec := newFakeDB(t, nil)
	c := sampleCalc()
	if err := New(db).Save(context.Background(), c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	evts := rec.snapshot()
	iBegin := firstKind(evts, "begin")
	iLock := findEvent(evts, "pg_advisory_xact_lock")
	iIns := firstExec(evts, "insert into calculations")
	iDel := findEvent(evts, "delete from calculations", "exec")
	iCommit := firstKind(evts, "commit")
	if iBegin < 0 || iLock < 0 || iIns < 0 || iDel < 0 || iCommit < 0 {
		t.Fatalf("Save must BEGIN, take pg_advisory_xact_lock, INSERT, DELETE old rows and COMMIT (begin=%d lock=%d insert=%d delete=%d commit=%d); events: %+v",
			iBegin, iLock, iIns, iDel, iCommit, evts)
	}
	if iBegin >= iLock || iLock >= iIns || iIns >= iDel || iDel >= iCommit {
		t.Errorf("Save order begin=%d lock=%d insert=%d delete=%d commit=%d, want lock before insert, retention delete after insert, all before commit",
			iBegin, iLock, iIns, iDel, iCommit)
	}
	tx := evts[iBegin].tx
	for name, i := range map[string]int{"lock": iLock, "insert": iIns, "delete": iDel, "commit": iCommit} {
		if evts[i].tx != tx {
			t.Errorf("%s ran outside the Save transaction (tx=%d, want %d)", name, evts[i].tx, tx)
		}
	}
	if firstKind(evts, "rollback") >= 0 {
		t.Errorf("successful Save must not rollback")
	}
	lock := evts[iLock]
	lq := normSQL(lock.query)
	if !strings.Contains(lq, "hashtext") || !strings.Contains(lq, "$1") {
		t.Errorf("advisory lock must be pg_advisory_xact_lock(hashtext($1)): %q", lock.query)
	}
	if len(lock.args) != 1 || lock.args[0] != c.OwnerSub {
		t.Errorf("advisory lock args = %v, want [%s]", lock.args, c.OwnerSub)
	}
	del := evts[iDel]
	dq := normSQL(del.query)
	if !strings.Contains(dq, "owner_sub") {
		t.Errorf("retention DELETE must be scoped per owner (owner_sub): %q", del.query)
	}
	if !strings.Contains(dq, "desc") {
		t.Errorf("retention DELETE must keep the newest rows (ORDER BY created_at DESC): %q", del.query)
	}
	if !strings.Contains(dq, "row_number") && !strings.Contains(dq, "rank(") && !strings.Contains(dq, "not in") {
		t.Errorf("retention DELETE must rank or exclude the newest rows per owner: %q", del.query)
	}
	if !argsContainInt(del.args, 10) && !strings.Contains(dq, "10") {
		t.Errorf("retention DELETE must keep 10 rows (param or literal): %q args %v", del.query, del.args)
	}
	if !argsContainString(del.args, c.OwnerSub) {
		t.Errorf("retention DELETE must bind the inserted owner %q, args %v", c.OwnerSub, del.args)
	}
}

func TestSaveRollsBackOnInsertError(t *testing.T) {
	boom := errors.New("unique violation")
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		if strings.Contains(normSQL(q), "insert into calculations") {
			return nil, nil, boom
		}
		return fakeResult{affected: 1}, nil, nil
	})
	err := New(db).Save(context.Background(), sampleCalc())
	if !errors.Is(err, boom) {
		t.Fatalf("Save error = %v, want wrapped %v", err, boom)
	}
	evts := rec.snapshot()
	if firstKind(evts, "rollback") < 0 {
		t.Errorf("failed INSERT must roll back the Save transaction; events: %+v", evts)
	}
	if firstKind(evts, "commit") >= 0 {
		t.Errorf("failed Save must not commit")
	}
	if findEvent(evts, "delete from calculations", "exec") >= 0 {
		t.Errorf("retention must not run after a failed INSERT")
	}
}

func TestSaveRollsBackOnRetentionDeleteError(t *testing.T) {
	boom := errors.New("deadlock detected")
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		if strings.Contains(normSQL(q), "delete from calculations") {
			return nil, nil, boom
		}
		return fakeResult{affected: 1}, nil, nil
	})
	err := New(db).Save(context.Background(), sampleCalc())
	if !errors.Is(err, boom) {
		t.Fatalf("Save error = %v, want wrapped retention failure %v", err, boom)
	}
	evts := rec.snapshot()
	if firstKind(evts, "rollback") < 0 {
		t.Errorf("failed retention DELETE must roll back the insert too; events: %+v", evts)
	}
	if firstKind(evts, "commit") >= 0 {
		t.Errorf("failed Save must not commit")
	}
}

func TestSavePropagatesAdvisoryLockError(t *testing.T) {
	boom := errors.New("lock failure")
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		if strings.Contains(normSQL(q), "pg_advisory_xact_lock") {
			return nil, nil, boom
		}
		return fakeResult{affected: 1}, nil, nil
	})
	err := New(db).Save(context.Background(), sampleCalc())
	if !errors.Is(err, boom) {
		t.Fatalf("Save error = %v, want wrapped lock failure %v", err, boom)
	}
	evts := rec.snapshot()
	if firstExec(evts, "insert into calculations") >= 0 {
		t.Errorf("INSERT must not run when the advisory lock fails")
	}
	if firstKind(evts, "rollback") < 0 {
		t.Errorf("failed lock must roll back the Save transaction; events: %+v", evts)
	}
}

// --- Result ----------------------------------------------------------------

func TestResultReturnsStoredCalculation(t *testing.T) {
	c := sampleCalc()
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		rows, err := calcRows(q, false, c)
		return nil, rows, err
	})
	got, err := New(db).Result(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("Result: %v", err)
	}
	if got.ID != c.ID || got.Operator != c.Operator || got.Left != c.Left ||
		got.Right != c.Right || got.Result != c.Result || got.Status != c.Status ||
		got.OwnerSub != c.OwnerSub || got.OwnerName != c.OwnerName ||
		!got.CreatedAt.Equal(c.CreatedAt) {
		t.Fatalf("Result = %+v, want %+v", got, c)
	}
	ev := findQuery(t, rec)
	n := normSQL(ev.query)
	if !strings.Contains(n, "where") || !strings.Contains(n, "id") || !strings.Contains(n, "$1") {
		t.Errorf("Result SQL must filter by id placeholder: %q", ev.query)
	}
	if len(ev.args) != 1 || ev.args[0] != c.ID {
		t.Errorf("Result args = %v, want [%s]", ev.args, c.ID)
	}
}

func TestResultNullResultBecomesEmptyString(t *testing.T) {
	c := sampleCalc()
	c.Result = ""
	c.Status = "pending"
	db, _ := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		rows, err := calcRows(q, true, c)
		return nil, rows, err
	})
	got, err := New(db).Result(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("Result with NULL result must not fail: %v", err)
	}
	if got.Result != "" {
		t.Errorf("Result.Result = %q, want empty string for NULL", got.Result)
	}
}

func TestResultUnknownIDIsErrNotFound(t *testing.T) {
	db, _ := newFakeDB(t, nil) // default: zero rows
	_, err := New(db).Result(context.Background(), "missing-id")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Result(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestResultPropagatesSQLErrorNotErrNotFound(t *testing.T) {
	boom := errors.New("connection reset")
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return nil, nil, boom
	})
	_, err := New(db).Result(context.Background(), "any-id")
	if !errors.Is(err, boom) {
		t.Fatalf("Result error = %v, want wrapped %v", err, boom)
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("SQL error must not be reported as ErrNotFound: %v", err)
	}
}

// --- UpdateResult ----------------------------------------------------------

func assertUpdateMapping(t *testing.T, ev fakeEvent, id, result, status string) {
	t.Helper()
	n := normSQL(ev.query)
	if !strings.Contains(n, "update calculations") || !strings.Contains(n, " set ") {
		t.Fatalf("UpdateResult SQL is not an UPDATE on calculations: %q", ev.query)
	}
	checks := []struct {
		re   *regexp.Regexp
		want driver.Value
		name string
	}{
		{regexp.MustCompile(`result\s*=\s*\$(\d+)`), result, "result"},
		{regexp.MustCompile(`status\s*=\s*\$(\d+)`), status, "status"},
		{regexp.MustCompile(`where\s+id\s*=\s*\$(\d+)`), id, "id"},
	}
	for _, c := range checks {
		m := c.re.FindStringSubmatch(n)
		if m == nil {
			t.Errorf("UpdateResult SQL missing %s assignment/filter with placeholder: %q", c.name, ev.query)
			continue
		}
		idx, _ := strconv.Atoi(m[1])
		if idx < 1 || idx > len(ev.args) || !argEqual(ev.args[idx-1], c.want) {
			t.Errorf("%s bound to %s, args %v, want %q", c.name, m[0], ev.args, c.want)
		}
	}
}

func findUpdate(t *testing.T, rec *fakeRecorder) fakeEvent {
	t.Helper()
	for _, ev := range rec.snapshot() {
		if ev.kind == "exec" && strings.Contains(normSQL(ev.query), "update calculations") {
			return ev
		}
	}
	t.Fatalf("no UPDATE calculations recorded; events: %+v", rec.snapshot())
	return fakeEvent{}
}

func TestUpdateResultSetAndStatus(t *testing.T) {
	db, rec := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return fakeResult{affected: 1}, nil, nil
	})
	if err := New(db).UpdateResult(context.Background(), "id-1", "42", "done"); err != nil {
		t.Fatalf("UpdateResult: %v", err)
	}
	assertUpdateMapping(t, findUpdate(t, rec), "id-1", "42", "done")
}

func TestUpdateResultMissingIDIsErrNotFound(t *testing.T) {
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return fakeResult{affected: 0}, nil, nil
	})
	err := New(db).UpdateResult(context.Background(), "missing", "42", "done")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateResult(0 rows) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateResultPropagatesSQLError(t *testing.T) {
	boom := errors.New("deadlock")
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return nil, nil, boom
	})
	err := New(db).UpdateResult(context.Background(), "id-1", "42", "done")
	if !errors.Is(err, boom) {
		t.Fatalf("UpdateResult error = %v, want wrapped %v", err, boom)
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("SQL error must not be reported as ErrNotFound: %v", err)
	}
}

// --- History ---------------------------------------------------------------

func assertHistoryContract(t *testing.T, ev fakeEvent, limitPlaceholder string) {
	t.Helper()
	n := normSQL(ev.query)
	if !strings.Contains(n, "from calculations") {
		t.Errorf("history SQL must read calculations: %q", ev.query)
	}
	if !strings.Contains(n, "order by created_at desc") {
		t.Errorf("history SQL must ORDER BY created_at DESC: %q", ev.query)
	}
	if !strings.Contains(n, "limit "+limitPlaceholder) {
		t.Errorf("history SQL must LIMIT %s: %q", limitPlaceholder, ev.query)
	}
}

func TestHistoryNewestFirstWithLimit(t *testing.T) {
	newer := sampleCalc()
	older := sampleCalc()
	older.ID = "0b9c6a2e-0000-4000-8000-000000000002"
	older.CreatedAt = newer.CreatedAt.Add(-time.Minute)
	older.Result = "7"
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		rows, err := calcRows(q, false, newer, older)
		return nil, rows, err
	})
	got, err := New(db).History(context.Background(), 5)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("History returned %d rows, want 2", len(got))
	}
	if got[0].ID != newer.ID || got[1].ID != older.ID {
		t.Errorf("History order = [%s %s], want [%s %s]", got[0].ID, got[1].ID, newer.ID, older.ID)
	}
	if got[0].Result != "42" || got[1].Result != "7" || !got[0].CreatedAt.Equal(newer.CreatedAt) {
		t.Errorf("History rows mis-scanned: %+v", got)
	}
	ev := findQuery(t, rec)
	assertHistoryContract(t, ev, "$1")
	if len(ev.args) != 1 || !argEqual(ev.args[0], int64(5)) {
		t.Errorf("History args = %v, want [5]", ev.args)
	}
}

func TestHistoryPropagatesSQLError(t *testing.T) {
	boom := errors.New("timeout")
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return nil, nil, boom
	})
	if _, err := New(db).History(context.Background(), 5); !errors.Is(err, boom) {
		t.Fatalf("History error = %v, want wrapped %v", err, boom)
	}
}

func TestHistoryForOwnerFiltersByOwner(t *testing.T) {
	c := sampleCalc()
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		rows, err := calcRows(q, false, c)
		return nil, rows, err
	})
	got, err := New(db).HistoryForOwner(context.Background(), "sub-alice", 10)
	if err != nil {
		t.Fatalf("HistoryForOwner: %v", err)
	}
	if len(got) != 1 || got[0].ID != c.ID || got[0].OwnerSub != "sub-alice" {
		t.Fatalf("HistoryForOwner = %+v, want the owner's row", got)
	}
	ev := findQuery(t, rec)
	n := normSQL(ev.query)
	if !strings.Contains(n, "where owner_sub = $1") {
		t.Errorf("HistoryForOwner must filter WHERE owner_sub = $1: %q", ev.query)
	}
	assertHistoryContract(t, ev, "$2")
	if len(ev.args) != 2 || ev.args[0] != "sub-alice" || !argEqual(ev.args[1], int64(10)) {
		t.Errorf("HistoryForOwner args = %v, want [sub-alice 10]", ev.args)
	}
}

// assertAdminHistoryContract checks the ADR-004 admin view: union of the
// newest 10 rows per owner (PARTITION BY owner_sub, rank filter <= 10),
// newest first, with the effective LIMIT capped at 30.
func assertAdminHistoryContract(t *testing.T, ev fakeEvent, wantLimit int64) {
	t.Helper()
	n := normSQL(ev.query)
	if !strings.Contains(n, "from calculations") {
		t.Errorf("AdminHistory must read calculations: %q", ev.query)
	}
	if !strings.Contains(n, "partition by owner_sub") {
		t.Errorf("AdminHistory must rank per owner (PARTITION BY owner_sub): %q", ev.query)
	}
	if !strings.Contains(n, "order by created_at desc") {
		t.Errorf("AdminHistory must order newest first: %q", ev.query)
	}
	if !strings.Contains(n, "row_number") && !strings.Contains(n, "rank(") {
		t.Errorf("AdminHistory needs row_number/rank for the per-owner top 10: %q", ev.query)
	}
	if !strings.Contains(n, "<= 10") && (!regexp.MustCompile(`<=\s*\$\d`).MatchString(n) || !argsContainInt(ev.args, 10)) {
		t.Errorf("AdminHistory must filter rank <= 10: %q args %v", ev.query, ev.args)
	}
	lm := regexp.MustCompile(`limit \$(\d+)`).FindStringSubmatch(n)
	if lm == nil {
		t.Errorf("AdminHistory must LIMIT via placeholder: %q", ev.query)
		return
	}
	idx, _ := strconv.Atoi(lm[1])
	if idx < 1 || idx > len(ev.args) || !argEqual(ev.args[idx-1], wantLimit) {
		t.Errorf("AdminHistory effective limit arg = %v, want %d at %s", ev.args, wantLimit, lm[0])
	}
}

func TestAdminHistoryReturnsUnionOfNewestPerOwner(t *testing.T) {
	var cs []Calculation
	for i := 0; i < 5; i++ {
		c := sampleCalc()
		c.ID = fmt.Sprintf("admin-%d", i)
		if i < 3 {
			c.OwnerSub, c.OwnerName = "sub-alice", "Alice"
		} else {
			c.OwnerSub, c.OwnerName = "sub-bob", "Bob"
		}
		c.CreatedAt = c.CreatedAt.Add(-time.Duration(i) * time.Minute)
		cs = append(cs, c)
	}
	db, rec := newFakeDB(t, func(q string, _ []driver.Value) (driver.Result, driver.Rows, error) {
		rows, err := calcRows(q, false, cs...)
		return nil, rows, err
	})
	got, err := New(db).AdminHistory(context.Background(), 30)
	if err != nil {
		t.Fatalf("AdminHistory: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("AdminHistory returned %d rows, want the union of all 5 rows across owners", len(got))
	}
	for i, c := range cs {
		if got[i].ID != c.ID {
			t.Errorf("AdminHistory[%d].ID = %s, want %s (newest first)", i, got[i].ID, c.ID)
		}
	}
	assertAdminHistoryContract(t, findQuery(t, rec), 30)
}

func TestAdminHistoryCapsLimitAt30(t *testing.T) {
	db, rec := newFakeDB(t, nil)
	if _, err := New(db).AdminHistory(context.Background(), 100); err != nil {
		t.Fatalf("AdminHistory: %v", err)
	}
	assertAdminHistoryContract(t, findQuery(t, rec), 30)
}

func TestAdminHistoryKeepsSmallerLimit(t *testing.T) {
	db, rec := newFakeDB(t, nil)
	if _, err := New(db).AdminHistory(context.Background(), 7); err != nil {
		t.Fatalf("AdminHistory: %v", err)
	}
	assertAdminHistoryContract(t, findQuery(t, rec), 7)
}

// --- Prune -----------------------------------------------------------------

func TestPruneDeletesOldestPerOwner(t *testing.T) {
	db, rec := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return fakeResult{affected: 7}, nil, nil
	})
	n, err := New(db).Prune(context.Background(), 3)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if n != 7 {
		t.Errorf("Prune returned %d, want RowsAffected 7", n)
	}
	var ev *fakeEvent
	evts := rec.snapshot()
	for i := range evts {
		if evts[i].kind == "exec" && strings.Contains(normSQL(evts[i].query), "delete") {
			ev = &evts[i]
			break
		}
	}
	if ev == nil {
		t.Fatalf("Prune did not issue a DELETE; events: %+v", evts)
	}
	q := normSQL(ev.query)
	if !strings.Contains(q, "delete from calculations") {
		t.Errorf("Prune must DELETE FROM calculations: %q", ev.query)
	}
	if !strings.Contains(q, "owner_sub") {
		t.Errorf("Prune must be scoped per owner (owner_sub): %q", ev.query)
	}
	if !strings.Contains(q, "desc") {
		t.Errorf("Prune must keep the newest rows (DESC ordering): %q", ev.query)
	}
	if !strings.Contains(q, "limit") && !strings.Contains(q, "row_number") && !strings.Contains(q, "rank(") {
		t.Errorf("Prune must bound kept rows via LIMIT or ranking: %q", ev.query)
	}
	if !argsContainInt(ev.args, 3) {
		t.Errorf("Prune args %v must carry keep=3 as a parameter", ev.args)
	}
}

func TestPruneRejectsNonPositiveKeepWithoutSQL(t *testing.T) {
	for _, keep := range []int{0, -1} {
		db, rec := newFakeDB(t, nil)
		if _, err := New(db).Prune(context.Background(), keep); err == nil {
			t.Errorf("Prune(keep=%d) must fail", keep)
		}
		if evts := rec.snapshot(); len(evts) != 0 {
			t.Errorf("Prune(keep=%d) must not touch the database, got events: %+v", keep, evts)
		}
	}
}

func TestPrunePropagatesSQLError(t *testing.T) {
	boom := errors.New("lock timeout")
	db, _ := newFakeDB(t, func(string, []driver.Value) (driver.Result, driver.Rows, error) {
		return nil, nil, boom
	})
	if _, err := New(db).Prune(context.Background(), 10); !errors.Is(err, boom) {
		t.Fatalf("Prune error = %v, want wrapped %v", err, boom)
	}
}
