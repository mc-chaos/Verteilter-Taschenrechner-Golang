package store

// These tests pin the contract of the embedded migration runner: migrations
// run once, in numeric order, and a failure stops the run. The PostgreSQL
// backend owns the schema (ADR-004); the fake driver from store_test.go
// records every statement, so no database is needed.
//
// The fake keeps an in-memory schema_migrations table: a SELECT against it
// answers with the versions recorded so far, any other statement against it
// records the version parameters it was given. That makes a second Migrate
// call on the same *sql.DB observable as "nothing runs again".

import (
	"context"
	"database/sql/driver"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

var errMigrationBoom = errors.New("migration: boom")

// migrationState is the in-memory schema_migrations table behind the fake.
type migrationState struct {
	mu       sync.Mutex
	versions []string
}

// record takes the first version-like parameter of an INSERT.
func (s *migrationState) record(args []driver.Value) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, arg := range args {
		switch v := arg.(type) {
		case string:
			s.versions = append(s.versions, v)
		case []byte:
			s.versions = append(s.versions, string(v))
		case int64:
			s.versions = append(s.versions, strconv.FormatInt(v, 10))
		default:
			continue
		}
		return
	}
}

func (s *migrationState) applied() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.versions...)
}

// migrationReply answers like a database whose schema_migrations table holds
// state, and fails any migration that contains MIG-BOOM.
func migrationReply(state *migrationState) replyFunc {
	return func(query string, args []driver.Value) ([]string, [][]driver.Value, error) {
		lower := strings.ToLower(strings.TrimSpace(query))
		if !strings.Contains(lower, "schema_migrations") {
			if strings.Contains(query, "MIG-BOOM") {
				return nil, nil, errMigrationBoom
			}
			return nil, nil, nil
		}
		if strings.HasPrefix(lower, "select") || strings.HasPrefix(lower, "with") {
			versions := state.applied()
			if strings.Contains(lower, "count(") {
				return []string{"count"}, [][]driver.Value{{int64(len(versions))}}, nil
			}
			rows := make([][]driver.Value, 0, len(versions))
			for _, v := range versions {
				rows = append(rows, []driver.Value{v})
			}
			return []string{"version"}, rows, nil
		}
		state.record(args)
		return nil, nil, nil
	}
}

// markerCount counts how often a migration body was executed.
func markerCount(db *fakeDB, marker string) int {
	n := 0
	for _, q := range db.recorded() {
		if strings.Contains(q.query, marker) {
			n++
		}
	}
	return n
}

// markerOrder lists executed migration bodies in the order the fake saw them.
func markerOrder(db *fakeDB, markers ...string) []string {
	var got []string
	for _, q := range db.recorded() {
		for _, m := range markers {
			if strings.Contains(q.query, m) {
				got = append(got, m)
			}
		}
	}
	return got
}

// firstIndex returns the index of the first statement matching test, or -1.
func firstIndex(db *fakeDB, test func(string) bool) int {
	for i, q := range db.recorded() {
		if test(q.query) {
			return i
		}
	}
	return -1
}

func requireStrings(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("executed migrations = %v, want %v", got, want)
	}
}

func TestMigrateAppliesMigrationsInNumericOrder(t *testing.T) {
	state := &migrationState{}
	sqlDB, fake := openFake(t, migrationReply(state))
	fsys := fstest.MapFS{
		"1_first.sql":  {Data: []byte("MIG-ONE")},
		"2_second.sql": {Data: []byte("MIG-TWO")},
		"10_tenth.sql": {Data: []byte("MIG-TEN")},
	}

	if err := Migrate(context.Background(), sqlDB, fsys); err != nil {
		t.Fatalf("Migrate: unexpected error: %v", err)
	}

	// Numeric order: 10 comes last, not after 1.
	requireStrings(t, markerOrder(fake, "MIG-ONE", "MIG-TWO", "MIG-TEN"),
		[]string{"MIG-ONE", "MIG-TWO", "MIG-TEN"})

	// The bookkeeping table is created before any migration runs.
	admin := firstIndex(fake, func(q string) bool {
		return strings.Contains(strings.ToLower(q), "schema_migrations")
	})
	firstMigration := firstIndex(fake, func(q string) bool { return strings.Contains(q, "MIG-") })
	if admin < 0 || firstMigration < 0 || admin > firstMigration {
		t.Fatalf("schema_migrations must be set up first (admin at %d, migration at %d)", admin, firstMigration)
	}

	// Every migration version was recorded exactly once.
	if applied := state.applied(); len(applied) != 3 {
		t.Fatalf("recorded versions = %v, want 3 entries", applied)
	}
}

func TestMigrateSecondRunIsIdempotent(t *testing.T) {
	state := &migrationState{}
	sqlDB, fake := openFake(t, migrationReply(state))
	fsys := fstest.MapFS{
		"1_first.sql":  {Data: []byte("MIG-ONE")},
		"2_second.sql": {Data: []byte("MIG-TWO")},
	}
	markers := []string{"MIG-ONE", "MIG-TWO"}

	if err := Migrate(context.Background(), sqlDB, fsys); err != nil {
		t.Fatalf("first Migrate: unexpected error: %v", err)
	}
	before := make([]int, len(markers))
	for i, m := range markers {
		before[i] = markerCount(fake, m)
		if before[i] != 1 {
			t.Fatalf("%s ran %d times on the first run, want 1", m, before[i])
		}
	}
	recordedBefore := len(fake.recorded())

	if err := Migrate(context.Background(), sqlDB, fsys); err != nil {
		t.Fatalf("second Migrate: unexpected error: %v", err)
	}

	for i, m := range markers {
		if got := markerCount(fake, m); got != before[i] {
			t.Fatalf("%s ran again on the second run (%d -> %d)", m, before[i], got)
		}
	}
	if got := len(state.applied()); got != len(markers) {
		t.Fatalf("recorded versions after second run = %d, want %d", got, len(markers))
	}
	// The second run may only touch the bookkeeping table.
	for _, q := range fake.recorded()[recordedBefore:] {
		if !strings.Contains(strings.ToLower(q.query), "schema_migrations") {
			t.Fatalf("second run executed a migration again: %q", q.query)
		}
	}
}

func TestMigrateStopsAtFirstError(t *testing.T) {
	state := &migrationState{}
	sqlDB, fake := openFake(t, migrationReply(state))
	fsys := fstest.MapFS{
		"1_ok.sql":   {Data: []byte("MIG-ONE")},
		"2_boom.sql": {Data: []byte("MIG-BOOM")},
		"3_late.sql": {Data: []byte("MIG-LATE")},
	}

	err := Migrate(context.Background(), sqlDB, fsys)
	if err == nil {
		t.Fatal("Migrate must return the migration error, got nil")
	}
	if !errors.Is(err, errMigrationBoom) && !strings.Contains(err.Error(), errMigrationBoom.Error()) {
		t.Fatalf("Migrate error = %v, want it to carry %v", err, errMigrationBoom)
	}
	if got := markerCount(fake, "MIG-LATE"); got != 0 {
		t.Fatalf("migration after the failure ran %d times, want 0", got)
	}
	if got := markerCount(fake, "MIG-ONE"); got != 1 {
		t.Fatalf("migration before the failure ran %d times, want 1", got)
	}
}

func TestMigrateRejectsInvalidMigrationFilename(t *testing.T) {
	for _, name := range []string{"init.sql", "abc_create.sql", "12missing.sql"} {
		t.Run(name, func(t *testing.T) {
			state := &migrationState{}
			sqlDB, fake := openFake(t, migrationReply(state))
			fsys := fstest.MapFS{
				name: {Data: []byte("MIG-INVALID")},
			}

			if err := Migrate(context.Background(), sqlDB, fsys); err == nil {
				t.Fatalf("Migrate must reject %q, got nil error", name)
			}
			if got := markerCount(fake, "MIG-INVALID"); got != 0 {
				t.Fatalf("invalid migration %q was executed %d times, want 0", name, got)
			}
		})
	}
}

func TestMigrateEmptyFS(t *testing.T) {
	state := &migrationState{}
	sqlDB, fake := openFake(t, migrationReply(state))

	if err := Migrate(context.Background(), sqlDB, fstest.MapFS{}); err != nil {
		t.Fatalf("Migrate on empty FS: unexpected error: %v", err)
	}

	queries := fake.recorded()
	if len(queries) == 0 {
		t.Fatal("Migrate must at least create the schema_migrations table")
	}
	for _, q := range queries {
		if !strings.Contains(strings.ToLower(q.query), "schema_migrations") {
			t.Fatalf("empty FS executed something besides bookkeeping: %q", q.query)
		}
	}
	if got := len(state.applied()); got != 0 {
		t.Fatalf("empty FS recorded %d versions, want 0", got)
	}
}
