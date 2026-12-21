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

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// Migrations is the embedded set of SQL migrations shipped with the backend.
var Migrations fs.FS = embeddedMigrations

const createSchemaMigrations = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    BIGINT      PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// migration is one parsed SQL migration file.
type migration struct {
	version int
	name    string
	body    []byte
}

// Migrate applies every migration in fsys that schema_migrations does not
// record yet, in numeric filename order. Each migration runs in its own
// transaction together with its version bookkeeping; the first failure stops
// the run and is returned.
func Migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if _, err := db.ExecContext(ctx, createSchemaMigrations); err != nil {
		return fmt.Errorf("migrate: create schema_migrations: %w", err)
	}

	applied, err := appliedVersions(ctx, db)
	if err != nil {
		return err
	}

	migrations, err := loadMigrations(fsys)
	if err != nil {
		return err
	}

	for _, m := range migrations {
		if applied[int64(m.version)] {
			continue
		}
		if err := applyMigration(ctx, db, m); err != nil {
			return fmt.Errorf("migrate: %s: %w", m.name, err)
		}
	}
	return nil
}

// appliedVersions returns the versions already recorded in schema_migrations.
func appliedVersions(ctx context.Context, db *sql.DB) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("migrate: read applied versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	applied := make(map[int64]bool)
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("migrate: scan applied version: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: read applied versions: %w", err)
	}
	return applied, nil
}

// applyMigration executes one migration and records its version atomically.
func applyMigration(ctx context.Context, db *sql.DB, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit

	if _, err := tx.ExecContext(ctx, string(m.body)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations (version) VALUES ($1)", int64(m.version),
	); err != nil {
		return fmt.Errorf("record version %d: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// loadMigrations reads and validates every migration file in fsys, sorted by
// version number.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	var migrations []migration
	seen := make(map[int]string)

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		version, ok := parseMigrationName(p)
		if !ok {
			return fmt.Errorf("migrate: invalid migration filename %q", p)
		}
		if prev, duplicate := seen[version]; duplicate {
			return fmt.Errorf("migrate: duplicate migration version %d (%q and %q)", version, prev, p)
		}
		seen[version] = p

		body, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("migrate: read %q: %w", p, err)
		}
		migrations = append(migrations, migration{version: version, name: p, body: body})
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

// parseMigrationName accepts NNN_name.sql and returns the leading number.
func parseMigrationName(name string) (int, bool) {
	base := path.Base(name)
	if !strings.HasSuffix(base, ".sql") {
		return 0, false
	}
	stem := strings.TrimSuffix(base, ".sql")
	number, rest, ok := strings.Cut(stem, "_")
	if !ok || rest == "" || number == "" {
		return 0, false
	}
	for _, r := range number {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	version, err := strconv.Atoi(number)
	if err != nil {
		return 0, false
	}
	return version, true
}
