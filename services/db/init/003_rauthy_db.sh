#!/usr/bin/env bash
# Create the Rauthy database role and database (M10, ADR-004 style).
# Rauthy runs its own schema migrations on startup; this only prepares the
# role and an empty database. Idempotent: safe to re-run manually.
set -euo pipefail

if [ -z "${RAUTHY_DB_PASSWORD:-}" ]; then
    echo "003_rauthy_db: RAUTHY_DB_PASSWORD is not set" >&2
    exit 1
fi

: "${POSTGRES_USER:?POSTGRES_USER is required}"

psql -v ON_ERROR_STOP=1 \
    --username "$POSTGRES_USER" \
    --dbname postgres \
    -v rauthy_password="$RAUTHY_DB_PASSWORD" <<'SQL'
-- Idempotent: create the role, or reset its password if it exists.
SELECT format(
    '%s ROLE rauthy LOGIN PASSWORD %L',
    CASE WHEN EXISTS (
        SELECT 1 FROM pg_roles WHERE rolname = 'rauthy'
    ) THEN 'ALTER' ELSE 'CREATE' END,
    :'rauthy_password'
)\gexec

-- CREATE DATABASE cannot run inside a transaction; \gexec keeps it outside.
SELECT 'CREATE DATABASE rauthy OWNER rauthy'
WHERE NOT EXISTS (
    SELECT 1 FROM pg_database WHERE datname = 'rauthy'
)\gexec
SQL

echo "003_rauthy_db: rauthy database ready"
