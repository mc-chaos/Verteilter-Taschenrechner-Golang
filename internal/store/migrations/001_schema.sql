CREATE TABLE IF NOT EXISTS calculations (
    id            TEXT PRIMARY KEY,
    operator      TEXT NOT NULL,
    left_operand  TEXT NOT NULL,
    right_operand TEXT NOT NULL,
    result        TEXT,
    status        TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    owner_sub     TEXT NOT NULL,
    owner_name    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_calculations_created_at
    ON calculations (created_at DESC);

CREATE INDEX IF NOT EXISTS idx_calculations_owner_created
    ON calculations (owner_sub, created_at DESC);
