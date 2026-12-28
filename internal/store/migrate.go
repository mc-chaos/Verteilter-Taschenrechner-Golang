package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Migrations is the embedded set of schema migrations. Each file is named
// <version>_<name>.sql and applied in ascending numeric version order.
//
//go:embed migrations/*.sql
var Migrations embed.FS

const createSchemaMigrations = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version BIGINT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// migrationLockKey is the fixed advisory-lock key that serialises parallel
// Migrate runs.
const migrationLockKey int64 = 72044001

const migrationLockQuery = `SELECT pg_advisory_lock($1)`

const migrationUnlockQuery = `SELECT pg_advisory_unlock($1)`

type migration struct {
	version int64
	name    string
	sql     string
}

// Migrate applies all pending migrations from fsys against db. It serialises
// parallel runs with a session-level advisory lock on a dedicated connection,
// then applies each migration in its own transaction, recording the version in
// schema_migrations after it succeeds. Migration stops at the first error and
// leaves the failed migration's transaction rolled back.
func Migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	migrations, err := loadMigrations(fsys)
	if err != nil {
		return err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, migrationLockQuery, migrationLockKey); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), migrationUnlockQuery, migrationLockKey)
	}()

	if _, err := conn.ExecContext(ctx, createSchemaMigrations); err != nil {
		return err
	}
	applied, err := appliedVersions(ctx, conn)
	if err != nil {
		return err
	}
	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			return err
		}
	}
	return nil
}

// loadMigrations walks fsys, validates each <version>_<name>.sql filename and
// returns the migrations sorted by numeric version.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	var migrations []migration
	seen := map[int64]string{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".sql") {
			return nil
		}
		name := path.Base(p)
		version, err := parseVersion(name)
		if err != nil {
			return err
		}
		if prev, ok := seen[version]; ok {
			return fmt.Errorf("store: duplicate migration version %d in %q and %q", version, prev, name)
		}
		seen[version] = name
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		migrations = append(migrations, migration{version: version, name: name, sql: string(b)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	return migrations, nil
}

// parseVersion extracts the numeric version from a <version>_<name>.sql
// filename.
func parseVersion(name string) (int64, error) {
	if !strings.HasSuffix(name, ".sql") {
		return 0, fmt.Errorf("store: invalid migration filename %q: expected <version>_<name>.sql", name)
	}
	stem := strings.TrimSuffix(name, ".sql")
	idx := strings.IndexByte(stem, '_')
	if idx <= 0 || idx == len(stem)-1 {
		return 0, fmt.Errorf("store: invalid migration filename %q: expected <version>_<name>.sql", name)
	}
	versionPart := stem[:idx]
	for i := 0; i < len(versionPart); i++ {
		if versionPart[i] < '0' || versionPart[i] > '9' {
			return 0, fmt.Errorf("store: invalid migration version %q in %q", versionPart, name)
		}
	}
	version, err := strconv.ParseInt(versionPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("store: invalid migration version %q in %q: %w", versionPart, name, err)
	}
	return version, nil
}

// appliedVersions returns the set of versions already recorded in
// schema_migrations, read on the dedicated connection.
func appliedVersions(ctx context.Context, conn *sql.Conn) (map[int64]bool, error) {
	rows, err := conn.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	applied := map[int64]bool{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return applied, nil
}

// applyMigration runs m inside its own transaction on conn, records the
// version and commits. On error the transaction is rolled back.
func applyMigration(ctx context.Context, conn *sql.Conn, m migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("store: migration %s: %w", m.name, err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES ($1, now())", m.version); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("store: migration %s: %w", m.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: migration %s: %w", m.name, err)
	}
	return nil
}
