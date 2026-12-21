# ADR-012: Asynchronous Calculation Split Between Backend and Result Worker

## Date and author

- **Date:** 2026-12-21
- **Author:** governance (Documenter)

## Task ID

`TASK-8.6`

## Status

`accepted`

## Context

ADR-002 established asynchronous jobs over Redis Streams, but the backend
still calculated synchronously: it called the operator service, persisted the
result and published it to the stream the frontend reads. The result worker
consumed the calculation stream and only logged entries. That left the
pipeline half-async: the SOAP request blocked on the calculation, and the
worker had no real duty.

A decision is needed on who owns the calculation, how the job and the result
are separated, and how the frontend recognises a result.

## Decision

The calculation is split into two stages over two streams.

- **Backend:** validates the request, generates the `calculation_id`,
  persists the row with status `pending` and publishes the job
  (`calculation_id`, operator, operands and a JSON `payload`) to the job
  stream (`CALCULATION_STREAM`, default `calculations`). It answers
  `accepted` with the `calculation_id` and never calls the operator service.
- **Result worker:** consumes the job stream (`JOB_STREAM`) as a member of a
  consumer group (`CONSUMER_GROUP`, `CONSUMER_NAME`), evaluates each job over
  the operator service (`OPERATOR_URL`), updates the row to `done` or
  `error`, publishes the outcome to the result stream (`RESULT_STREAM`,
  default `results`) and acknowledges the job entry.
- **Frontend:** reads `RESULT_STREAM` and filters entries by
  `calculation_id` and `status`. A job entry has no `status` and is not a
  result; it is skipped until the matching result entry appears.

A calculation moves from `pending` to `done` (with `result`) or `error`
(empty result, published error code `CALCULATION_FAILED`).

## Consequences

- Positive: the SOAP path returns immediately, the worker scales through the
  consumer group, and the job stream and result stream have distinct,
  explicit contracts.
- Negative: the result is eventually consistent; the frontend must poll
  within a bounded window and handle the timeout state. Two streams must be
  configured consistently.
- Risks: a mismatch of `RESULT_STREAM` between worker and frontend loses
  results (the worker defaults to `results`, the frontend reads
  `FRONTEND_RESULT_STREAM` and otherwise falls back to `RESULT_STREAM`), and a
  malformed payload or store error leaves the entry unacknowledged. Mitigated
  by explicit configuration and the unacknowledged-entry retry.

## Alternatives

- Keep synchronous calculation in the backend — rejected because it defeats
  the asynchronous pipeline ADR-002 chose and leaves the worker idle.
- One stream for jobs and results — rejected because the frontend would read
  its own submissions and would have to guess entry types; a separate result
  stream plus a `status` field keeps the contract explicit.
- Redis Pub/Sub between stages — rejected for the same reason as in ADR-002:
  no replay for a slow or reconnecting consumer.

## References

- [ADR-002](ADR-002-async-jobs-redis-streams.md) — asynchronous jobs
- [ADR-011](ADR-011-operator-service-split.md) — operator service split
- [architecture.md](../architecture.md) — sections 4 and 5
