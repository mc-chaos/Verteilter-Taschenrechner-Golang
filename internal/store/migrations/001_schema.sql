-- Initial schema for the calculation history (ADR-004).
-- Column names and types must match internal/store/store.go exactly.
-- Idempotent: safe to re-run on an existing database.

CREATE TABLE IF NOT EXISTS calculations (
    id            TEXT        PRIMARY KEY,
    operator      TEXT        NOT NULL,
    left_operand  TEXT        NOT NULL,
    right_operand TEXT        NOT NULL,
    result        TEXT        NOT NULL,
    status        TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);

-- History is read newest first:
--   SELECT ... ORDER BY created_at DESC LIMIT $1
CREATE INDEX IF NOT EXISTS calculations_created_at_idx
    ON calculations (created_at DESC);
