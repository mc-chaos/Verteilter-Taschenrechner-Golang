# ADR-004: PostgreSQL as the Single History Store

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

Accepted calculations and their history must be durable across restarts,
shared between services, and bounded in size. Both the backend and the
frontend need access to the data, but with different privileges. A decision is
needed on the store, on who owns the schema, on how the frontend reads, and on
the retention policy.

## Decision

PostgreSQL 16 is the only history store. The backend owns the schema and
migrations and performs all writes; the frontend reads history through a
read-only database role. Retention keeps the newest 10 rows per owner, enforced after each insert in the same transaction under an advisory lock. The
admin view shows the union of the newest 10 rows per user, capped at 30 rows.
Operands and results are stored as exact decimal text, and `created_at`
(`TIMESTAMPTZ`) is the only timestamp source.

The rationale: a single relational store gives durable, queryable history,
and separating a writing from a read-only role demonstrates least privilege
across a real service boundary.

## Consequences

- Positive: durable history, one source of truth, and a clear privilege split.
- Negative: two services depend on one database, and retention inside the
  insert transaction adds lock contention under high write rates.
- Risks: the frontend could be tempted to write; the read-only role prevents
  it. Retention could race between owners; the per-owner advisory lock avoids
  it.

## Alternatives

- SQLite — rejected because it offers no separate roles for concurrent
  service access and would not demonstrate a least-privilege boundary.
- Frontend without direct database access (history only via the backend) —
  rejected because it would concentrate all reads on the backend and lose the
  read-only-role demonstration; the frontend's read path is a deliberate part
  of the architecture.

## Implementation note

The stack uses `pgx/v5` (v5.13.0) through its `database/sql` adapter
(`github.com/jackc/pgx/v5/stdlib`, driver name `pgx`). This keeps the `store`
package on the standard `database/sql` interfaces while relying on a
maintained PostgreSQL driver. It does not change the decision above.

## References

- [SPECS.md](../SPECS.md) — FR-024 to FR-031, NFR-010
- [architecture.md](../architecture.md) — data model
- [security.md](../security.md) — privilege separation
