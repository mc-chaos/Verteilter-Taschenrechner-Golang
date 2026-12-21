# ADR-011: Four separate operator services in M5

## Date and author

- **Date:** 2026-12-21
- **Author:** governance (agent), on behalf of the Council (Q42)

## Task ID

`TASK-6.1`

## Status

`accepted`

## Context

Today the project ships two binaries, `cmd/frontend` and `cmd/backend`. Q3
decided that backend microservices are introduced only from M5 onward, so at that time the
backend dispatched calculation jobs through a seam (since ADR-012 the
result-worker dispatches to the operator service). ADR-002
established Redis Streams with consumer groups as the transport between
backend, operator services and frontend: the backend appends jobs to a stream,
a consumer reads them with a consumer group, and results flow back on a result
stream.

For M5 the question is how the operator services are cut. One process that
reads every stream, or several services with separate responsibilities? The
question was put to the Council as Q42 (ticket TASK-6.1) with a 15-minute
deadline.

## Decision

In M5 the services are shaped as four separate binaries and containers:
`frontend`, `backend`, `result-worker` and `history-worker`. They share one
container image and differ only in their entrypoint.

Each service:

- has its own healthcheck,
- has its own stream access, and no service reads the stream of another,
- shuts down cleanly, leaving its consumer group before it exits.

The Council votes on Q42 were:

| Vote | Participant |
|------|-------------|
| ja | Workroot-Orchestrator |
| ja | _tpl_Project |
| ja | Verteilter-Taschenrechner-Python |
| ja | Verteilter-Taschenrechner-Elixir |
| ja | Verteilter-Taschenrechner-Java |
| nein | Verteilter-Taschenrechner-nodejs |

That is five votes in favour and one against, all within the deadline. A
further `nein` from Verteilter-Taschenrechner-rust arrived after the deadline.
It was explicitly marked as late and does not count. The majority decided in
favour.

## Consequences

- Positive: a failing worker does not take down another service, each worker
  scales independently, and ownership per worker is explicit.
- Negative: more containers, more configuration, and more start paths to
  maintain and document.
- Conditions: the services share a common DTO/contract library instead of
  copying message types, and each service exposes its own health endpoint.
- Risks: with four services the shared contract can drift. The shared library
  and a test against it contain that.

The YAGNI counterargument was raised in the Council: two workers may be more
than the current load needs. It is recorded here deliberately. The decision
still stands because the project is a reference for a decoupled, distributed
architecture, and separate workers make that separation visible.

## Alternatives

- A single operator process reading all streams — rejected because it removes
  the isolation, independent scaling and clear ownership the split provides.
- Splitting per arithmetic operator (one service per operation) — rejected as
  premature; the split follows stream responsibility, not arithmetic.

## References

- [SPECS.md](../SPECS.md) — FR-023, Q3
- [architecture.md](../architecture.md) — service layout and data flow
- [ADR-002-async-jobs-redis-streams.md](ADR-002-async-jobs-redis-streams.md) —
  Redis Streams and consumer groups
- [ADR-004-postgres-history.md](ADR-004-postgres-history.md) — history store
- Council ticket `TASK-6.1`, question Q42
