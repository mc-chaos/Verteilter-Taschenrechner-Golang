# ADR-002: Asynchronous Jobs with Redis Streams

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The project is a reference for a decoupled, distributed service architecture.
Calculation requests must not block the browser, accepted work must survive a
restart, and results must flow back to the waiting client. A decision is
needed on the processing model, the correlation mechanism and the transport
between backend, operator services and frontend.

## Decision

Processing is asynchronous. `POST /api/calculate` returns `202` with a UUID
`calculation_id` that acts as the correlation ID. The backend commits the
calculation to PostgreSQL **before** it publishes the job, then appends it to
a Redis Stream with `XADD`. Results are published to a result stream with
`XADD MAXLEN 1` and a key TTL of 60 s; the frontend consumes them with
`XREAD BLOCK 5000`. The UI polls `GET /api/results/{id}` every 500 ms for at
most 5 s.

The rationale: persisting before publishing makes the database the source of
truth, so a queue failure never loses accepted work. Redis Streams provide
blocking reads and replayable entries with a single, lightweight broker.

## Consequences

- Positive: durable state before queueing, decoupled services, blocking reads
  without busy waiting, and a clear correlation ID across services.
- Negative: the two-system write needs care; a consumer must be idempotent so
  a re-read does not duplicate results.
- Risks: stream and database can drift if ordering is violated, and the fixed
  polling window can surface a timeout under load. These are mitigated by
  persist-before-publish ordering, idempotent consumers and an explicit
  `timeout` state.

## Alternatives

- Synchronous request/response calculation — rejected because the project is
  meant to demonstrate asynchronous, decoupled services.
- MQTT — rejected because its lightweight pub/sub semantics lack the
  replayable, ordered stream entries this pipeline relies on.
- AMQP (for example RabbitMQ) — rejected because a full broker is heavier to
  operate on a single host than Redis, which already serves the result path.
- Redis Pub/Sub — rejected because messages are fire-and-forget with no
  persistence for a slow or reconnecting consumer.

## References

- [SPECS.md](../SPECS.md) — FR-009 to FR-018, NFR-003, NFR-004
- [architecture.md](../architecture.md) — data flow
- [ADR-004-postgres-history.md](ADR-004-postgres-history.md) — durable store
