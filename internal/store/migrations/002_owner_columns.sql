-- Owner scoping for calculations (US-004, M10).
-- Idempotent: safe to re-run on an existing database.

ALTER TABLE calculations
    ADD COLUMN IF NOT EXISTS owner_sub  TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS owner_name TEXT NOT NULL DEFAULT '';

-- Per-owner history is read newest first:
--   SELECT ... WHERE owner_sub = $1 ORDER BY created_at DESC LIMIT $2
CREATE INDEX IF NOT EXISTS calculations_owner_created_at_idx
    ON calculations (owner_sub, created_at DESC);
