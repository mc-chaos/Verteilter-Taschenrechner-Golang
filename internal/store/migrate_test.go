package store

// Contract tests for Migrate and the embedded Migrations FS (TASK-34.4,
// SPECS 7.4, FR-024, ADR-004).

import (
	"context"
	"database/sql/driver"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	sqlAlpha = "CREATE TABLE alpha (id text);"
	sqlBeta  = "CREATE TABLE beta (id text);"
	sqlGamma = "CREATE TABLE gamma (id text);"
)

func migrationFS() fstest.MapFS {
	// Numeric order differs from lexical order (10 sorts before 2 as text).
	return fstest.MapFS{
		"1_first.sql":  &fstest.MapFile{Data: []byte(sqlAlpha)},
		"2_second.sql": &fstest.MapFile{Data: []byte(sqlBeta)},
		"10_third.sql": &fstest.MapFile{Data: []byte(sqlGamma)},
	}
}

func containsInt64(list []int64, v int64) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// migrateResponder answers schema_migrations bookkeeping queries and fails
// on the migration whose SQL contains failMarker.
func migrateResponder(applied []int64, failMarker string, boom error) func(string, []driver.Value) (driver.Result, driver.Rows, error) {
	return func(q string, args []driver.Value) (driver.Result, driver.Rows, error) {
		n := normSQL(q)
		if failMarker != "" && strings.Contains(n, failMarker) {
			return nil, nil, boom
		}
		if strings.Contains(n, "pg_advisory_unlock") {
			return nil, &fakeRows{cols: []string{"pg_advisory_unlock"}, data: [][]driver.Value{{true}}}, nil
		}
		if strings.Contains(n, "pg_advisory_lock") {
			return nil, &fakeRows{cols: []string{"pg_advisory_lock"}, data: [][]driver.Value{{nil}}}, nil
		}
		if strings.Contains(n, "schema_migrations") && strings.HasPrefix(n, "select") {
			var argV int64
			hasArg := false
			if len(args) > 0 {
				argV, hasArg = asInt64(args[0])
			}
			switch {
			case strings.HasPrefix(n, "select exists"):
				v := hasArg && containsInt64(applied, argV)
				return nil, &fakeRows{cols: []string{"exists"}, data: [][]driver.Value{{v}}}, nil
			case strings.HasPrefix(n, "select count"):
				var c int64
				if hasArg && containsInt64(applied, argV) {
					c = 1
				}
				return nil, &fakeRows{cols: []string{"count"}, data: [][]driver.Value{{c}}}, nil
			default:
				var data [][]driver.Value
				if hasArg {
					if containsInt64(applied, argV) {
						data = append(data, []driver.Value{argV})
					}
				} else {
					for _, v := range applied {
						data = append(data, []driver.Value{v})
					}
				}
				return nil, &fakeRows{cols: []string{"version"}, data: data}, nil
			}
		}
		return fakeResult{affected: 1}, nil, nil
	}
}

// assertMigrationTx checks: executed inside its own transaction, committed,
// and the schema_migrations insert with the version happens in that same
// transaction after the migration SQL.
func assertMigrationTx(t *testing.T, evts []fakeEvent, marker string, version int64) {
	t.Helper()
	i := firstExec(evts, marker)
	if i < 0 {
		t.Fatalf("migration %q was not executed; events: %+v", marker, evts)
	}
	tx := evts[i].tx
	if tx == 0 {
		t.Fatalf("migration %q ran outside a transaction", marker)
	}
	begin, commit, rollback := txBounds(evts, tx)
	if begin < 0 || begin > i {
		t.Errorf("migration %q: BEGIN missing before execution", marker)
	}
	if commit < 0 || commit < i {
		t.Errorf("migration %q: COMMIT missing after execution", marker)
	}
	if rollback >= 0 {
		t.Errorf("migration %q: unexpected rollback in successful migration tx", marker)
	}
	recorded := false
	for j := i + 1; j < len(evts) && (commit < 0 || j < commit); j++ {
		ev := evts[j]
		if ev.kind == "exec" && ev.tx == tx &&
			strings.Contains(normSQL(ev.query), "insert into schema_migrations") &&
			argsContainInt(ev.args, version) {
			recorded = true
		}
	}
	if !recorded {
		t.Errorf("migration %q: no INSERT INTO schema_migrations with version %d in the same transaction", marker, version)
	}
	for _, other := range []string{"create table alpha", "create table beta", "create table gamma"} {
		if other == marker {
			continue
		}
		for _, ev := range evts {
			if ev.tx == tx && ev.kind == "exec" && strings.Contains(normSQL(ev.query), other) {
				t.Errorf("migration %q shares its transaction with %q", marker, other)
			}
		}
	}
}

func TestMigrateAppliesInNumericOrderWithinTransactions(t *testing.T) {
	db, rec := newFakeDB(t, migrateResponder(nil, "", nil))
	if err := Migrate(context.Background(), db, migrationFS()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	evts := rec.snapshot()
	ia := firstExec(evts, "create table alpha")
	ib := firstExec(evts, "create table beta")
	ic := firstExec(evts, "create table gamma")
	if ia < 0 || ib < 0 || ic < 0 {
		t.Fatalf("not all migrations executed (alpha=%d beta=%d gamma=%d); events: %+v", ia, ib, ic, evts)
	}
	if ia >= ib || ib >= ic {
		t.Errorf("execution order alpha=%d beta=%d gamma=%d, want numeric version order 1,2,10", ia, ib, ic)
	}
	assertMigrationTx(t, evts, "create table alpha", 1)
	assertMigrationTx(t, evts, "create table beta", 2)
	assertMigrationTx(t, evts, "create table gamma", 10)
	created := false
	for _, ev := range evts {
		n := normSQL(ev.query)
		if ev.kind == "exec" && strings.Contains(n, "create table") &&
			strings.Contains(n, "schema_migrations") &&
			strings.Contains(n, "version") && strings.Contains(n, "applied_at") {
			created = true
		}
	}
	if !created {
		t.Errorf("Migrate must create schema_migrations (version, applied_at)")
	}
}

func TestMigrateSkipsAppliedVersions(t *testing.T) {
	db, rec := newFakeDB(t, migrateResponder([]int64{2}, "", nil))
	if err := Migrate(context.Background(), db, migrationFS()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	evts := rec.snapshot()
	if firstExec(evts, "create table beta") >= 0 {
		t.Errorf("already applied version 2 must be skipped")
	}
	if firstExec(evts, "create table alpha") < 0 || firstExec(evts, "create table gamma") < 0 {
		t.Errorf("unapplied versions 1 and 10 must run; events: %+v", evts)
	}
	for _, ev := range evts {
		if ev.kind == "exec" && strings.Contains(normSQL(ev.query), "insert into schema_migrations") && argsContainInt(ev.args, 2) {
			t.Errorf("version 2 must not be recorded again")
		}
	}
}

func TestMigrateStopsAndRollsBackOnError(t *testing.T) {
	boom := errors.New("syntax error at or near")
	db, rec := newFakeDB(t, migrateResponder(nil, "create table beta", boom))
	err := Migrate(context.Background(), db, migrationFS())
	if err == nil {
		t.Fatalf("Migrate must fail when a migration fails")
	}
	if !errors.Is(err, boom) {
		t.Errorf("Migrate error = %v, want wrapped %v", err, boom)
	}
	evts := rec.snapshot()
	if firstExec(evts, "create table gamma") >= 0 {
		t.Errorf("migration after the failure must not run")
	}
	ib := firstExec(evts, "create table beta")
	if ib < 0 {
		t.Fatalf("failing migration was never attempted; events: %+v", evts)
	}
	tx := evts[ib].tx
	if tx == 0 {
		t.Fatalf("failing migration ran outside a transaction")
	}
	_, commit, rollback := txBounds(evts, tx)
	if rollback < 0 {
		t.Errorf("failing migration transaction must be rolled back")
	}
	if commit >= 0 {
		t.Errorf("failing migration transaction must not be committed")
	}
	ia := firstExec(evts, "create table alpha")
	if ia < 0 {
		t.Fatalf("first migration should have run before the failure")
	}
	if _, commitA, _ := txBounds(evts, evts[ia].tx); commitA < 0 {
		t.Errorf("successful earlier migration must stay committed")
	}
}

func TestMigrateRejectsInvalidFilename(t *testing.T) {
	fsys := fstest.MapFS{"oops.sql": &fstest.MapFile{Data: []byte(sqlAlpha)}}
	db, rec := newFakeDB(t, migrateResponder(nil, "", nil))
	if err := Migrate(context.Background(), db, fsys); err == nil {
		t.Fatalf("Migrate must reject a SQL file without <version>_<name>.sql pattern")
	}
	if firstExec(rec.snapshot(), "create table alpha") >= 0 {
		t.Errorf("invalid migration file must not be executed")
	}
}

func TestMigrateRejectsDuplicateVersions(t *testing.T) {
	fsys := fstest.MapFS{
		"1_a.sql":  &fstest.MapFile{Data: []byte(sqlAlpha)},
		"01_b.sql": &fstest.MapFile{Data: []byte(sqlBeta)},
	}
	db, _ := newFakeDB(t, migrateResponder(nil, "", nil))
	if err := Migrate(context.Background(), db, fsys); err == nil {
		t.Fatalf("Migrate must reject duplicate numeric versions (1_a.sql, 01_b.sql)")
	}
}

// --- R1: serialization via session-level advisory lock ----------------------

// lockKey extracts the constant advisory-lock key from a lock/unlock event.
func lockKey(t *testing.T, ev fakeEvent) int64 {
	t.Helper()
	if len(ev.args) != 1 {
		t.Fatalf("advisory lock/unlock must take exactly one key argument, got %v (%q)", ev.args, ev.query)
	}
	k, ok := asInt64(ev.args[0])
	if !ok {
		t.Fatalf("advisory lock key %v (%T) is not an integer constant", ev.args[0], ev.args[0])
	}
	return k
}

func TestMigrateSerializesWithAdvisoryLockOnDedicatedConn(t *testing.T) {
	db, rec := newFakeDB(t, migrateResponder(nil, "", nil))
	if err := Migrate(context.Background(), db, migrationFS()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	evts := rec.snapshot()
	iLock := findEvent(evts, "pg_advisory_lock")
	iUnlock := findEvent(evts, "pg_advisory_unlock")
	if iLock < 0 || iUnlock < 0 {
		t.Fatalf("Migrate must take pg_advisory_lock and release pg_advisory_unlock (lock=%d unlock=%d); events: %+v", iLock, iUnlock, evts)
	}
	if strings.Contains(normSQL(evts[iLock].query), "xact") {
		t.Errorf("migration lock must be session-level pg_advisory_lock, not xact: %q", evts[iLock].query)
	}
	iSchema := findEvent(evts, "schema_migrations")
	iApply := firstExec(evts, "create table alpha")
	if iSchema < 0 || iApply < 0 {
		t.Fatalf("schema_migrations bookkeeping or migration missing; events: %+v", evts)
	}
	if iLock > iSchema || iLock > iApply {
		t.Errorf("advisory lock (idx %d) must precede schema_migrations create/read (idx %d) and applying (idx %d)", iLock, iSchema, iApply)
	}
	lastCommit := -1
	for i, ev := range evts {
		if ev.kind == "commit" {
			lastCommit = i
		}
	}
	if iUnlock < lastCommit {
		t.Errorf("unlock (idx %d) must come after the last migration commit (idx %d)", iUnlock, lastCommit)
	}
	key := lockKey(t, evts[iLock])
	if got := lockKey(t, evts[iUnlock]); got != key {
		t.Errorf("unlock key %d != lock key %d", got, key)
	}
	conn := evts[iLock].conn
	if evts[iUnlock].conn != conn {
		t.Errorf("unlock must run on the locked connection (conn %d, want %d)", evts[iUnlock].conn, conn)
	}
	for i, ev := range evts {
		if ev.kind == "begin" || ev.kind == "commit" || ev.kind == "rollback" ||
			(ev.kind == "exec" && strings.Contains(normSQL(ev.query), "create table")) {
			if ev.conn != conn {
				t.Errorf("event %d (%s) ran on conn %d, want the dedicated locked conn %d", i, ev.kind, ev.conn, conn)
			}
		}
	}
	// The key is a fixed constant: a second run locks with the same key.
	db2, rec2 := newFakeDB(t, migrateResponder([]int64{1, 2, 10}, "", nil))
	if err := Migrate(context.Background(), db2, migrationFS()); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	evts2 := rec2.snapshot()
	iLock2 := findEvent(evts2, "pg_advisory_lock")
	if iLock2 < 0 {
		t.Fatalf("second Migrate must also lock; events: %+v", evts2)
	}
	if got := lockKey(t, evts2[iLock2]); got != key {
		t.Errorf("lock key must be constant across runs: %d != %d", got, key)
	}
}

func TestMigrateUnlocksOnError(t *testing.T) {
	boom := errors.New("syntax error at or near")
	db, rec := newFakeDB(t, migrateResponder(nil, "create table beta", boom))
	err := Migrate(context.Background(), db, migrationFS())
	if !errors.Is(err, boom) {
		t.Fatalf("Migrate error = %v, want wrapped %v", err, boom)
	}
	evts := rec.snapshot()
	iLock := findEvent(evts, "pg_advisory_lock")
	iUnlock := findEvent(evts, "pg_advisory_unlock")
	if iLock < 0 || iUnlock < 0 {
		t.Fatalf("Migrate must unlock even when a migration fails (lock=%d unlock=%d); events: %+v", iLock, iUnlock, evts)
	}
	if iUnlock < iLock {
		t.Errorf("unlock must follow lock")
	}
	if got, want := lockKey(t, evts[iUnlock]), lockKey(t, evts[iLock]); got != want {
		t.Errorf("unlock key %d != lock key %d", got, want)
	}
	if evts[iUnlock].conn != evts[iLock].conn {
		t.Errorf("unlock must run on the locked connection")
	}
	iRollback := firstKind(evts, "rollback")
	if iRollback < 0 || iUnlock < iRollback {
		t.Errorf("unlock must happen after the failing transaction was rolled back")
	}
}

func TestMigratePropagatesLockError(t *testing.T) {
	boom := errors.New("could not obtain lock")
	db, rec := newFakeDB(t, migrateResponder(nil, "pg_advisory_lock", boom))
	err := Migrate(context.Background(), db, migrationFS())
	if !errors.Is(err, boom) {
		t.Fatalf("Migrate error = %v, want wrapped lock failure %v", err, boom)
	}
	evts := rec.snapshot()
	if findEvent(evts, "schema_migrations") >= 0 {
		t.Errorf("no schema_migrations access may happen before the lock is held")
	}
	if firstExec(evts, "create table alpha") >= 0 {
		t.Errorf("no migration may run when the lock fails")
	}
}

// --- embedded Migrations FS ------------------------------------------------

func TestMigrationsFSEmbedsDocumentedSchema(t *testing.T) {
	var names []string
	var buf strings.Builder
	err := fs.WalkDir(Migrations, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".sql") {
			return nil
		}
		b, err := fs.ReadFile(Migrations, p)
		if err != nil {
			return err
		}
		names = append(names, p)
		buf.Write(b)
		buf.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded Migrations: %v", err)
	}
	if len(names) == 0 {
		t.Fatalf("Migrations embeds no .sql files")
	}
	baseFile := regexp.MustCompile(`^0*1_.*\.sql$`)
	found := false
	for _, n := range names {
		if baseFile.MatchString(path.Base(n)) {
			found = true
		}
	}
	if !found {
		t.Errorf("Migrations must contain an initial version-1 migration, got %v", names)
	}

	n := normSQL(buf.String())
	if !strings.Contains(n, "create table if not exists calculations") {
		t.Fatalf("schema must idempotently create calculations; SQL: %s", n)
	}
	for _, col := range []string{"id", "operator", "left_operand", "right_operand", "result", "status", "created_at", "owner_sub", "owner_name"} {
		if !regexp.MustCompile(`\b` + col + `\b`).MatchString(n) {
			t.Errorf("schema missing column %s", col)
		}
	}
	if !regexp.MustCompile(`created_at\s+timestamptz[^,]*default`).MatchString(n) {
		t.Errorf("created_at must be TIMESTAMPTZ with a DEFAULT (FR-024: database sets the timestamp)")
	}
	if m := regexp.MustCompile(`\bresult\s+text([^,]*)`).FindStringSubmatch(n); m == nil {
		t.Errorf("result column must be text")
	} else if strings.Contains(m[1], "not null") {
		t.Errorf("result must stay nullable until computed, got: result text%s", m[1])
	}
	if !regexp.MustCompile(`create (unique )?index[^;]*on calculations\s*\(\s*created_at\b`).MatchString(n) {
		t.Errorf("schema needs an index on created_at for newest-first history")
	}
	if !regexp.MustCompile(`create index[^;]*on calculations\s*\(\s*owner_sub\s*,\s*created_at`).MatchString(n) {
		t.Errorf("schema needs an index on (owner_sub, created_at) for per-owner history and retention")
	}
	for _, stmt := range regexp.MustCompile(`create\s+(?:unique\s+)?(?:table|index)[^;]*`).FindAllString(n, -1) {
		if !strings.Contains(stmt, "if not exists") {
			t.Errorf("DDL must be idempotent (IF NOT EXISTS): %q", stmt)
		}
	}
}
