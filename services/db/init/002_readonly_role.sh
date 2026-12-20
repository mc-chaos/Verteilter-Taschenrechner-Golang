#!/usr/bin/env bash
# Create the frontend's read-only database role (ADR-004).
# Runs once during PostgreSQL initialization from
# /docker-entrypoint-initdb.d. Idempotent: safe to re-run manually.
set -euo pipefail

if [ -z "${PG_READONLY_PASSWORD:-}" ]; then
    echo "002_readonly_role: PG_READONLY_PASSWORD is not set" >&2
    exit 1
fi

: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"

psql -v ON_ERROR_STOP=1 \
    --username "$POSTGRES_USER" \
    --dbname "$POSTGRES_DB" \
    -v reader_password="$PG_READONLY_PASSWORD" \
    -v db_name="$POSTGRES_DB" <<'SQL'
-- Idempotent: create the role, or reset its password if it exists.
SELECT format(
    '%s ROLE calc_reader LOGIN PASSWORD %L',
    CASE WHEN EXISTS (
        SELECT 1 FROM pg_roles WHERE rolname = 'calc_reader'
    ) THEN 'ALTER' ELSE 'CREATE' END,
    :'reader_password'
)\gexec

GRANT CONNECT ON DATABASE :"db_name" TO calc_reader;
GRANT USAGE ON SCHEMA public TO calc_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO calc_reader;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT ON TABLES TO calc_reader;
SQL

echo "002_readonly_role: calc_reader ready"
