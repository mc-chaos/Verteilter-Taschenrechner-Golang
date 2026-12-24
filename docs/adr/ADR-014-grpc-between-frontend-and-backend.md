# ADR-014: gRPC Between Frontend and Backend

## Date and author

- **Date:** 2026-12-24
- **Author:** governance (Documenter)

## Task ID

`TASK-19.1`

## Status

`accepted`

## Context

ADR-003 chose SOAP 1.1 over XML for the internal hop between frontend and
backend: one `SubmitCalculation` operation, a WSDL contract, hand-written
XML hardening against XXE and a 64 KiB body limit. The Council (Q43/Q44)
has decided to replace that SOAP service with gRPC, so the protocol between
the two services changes while the asynchronous job model of ADR-002 and
ADR-012 stays in place.

A decision is needed on the RPC shape, on transport security for the
internal connection, and on how the previous SOAP contract and its fault
semantics map to gRPC.

## Decision

The frontend talks to the backend over gRPC with TLS.

- **Contract:** a unary RPC `SubmitCalculation` carrying a job ID. The RPC
  returns only an acceptance confirmation, as before; the result and job
  status continue to arrive asynchronously over the Redis stream or by
  polling. The request keeps the operands `operator`, `left`, `right`
  (required) and the optional `ownerSub` and `ownerName`; the response keeps
  `accepted` and `calculationId`.
- **Transport security:** TLS on the internal gRPC connection with
  certificates generated at runtime.
- **Error mapping:** client errors map to `invalid_argument` (invalid
  operands, division by zero, malformed request), overload maps to
  `resource_exhausted`, and server errors (store or publish failures) map to
  `internal`. The frontend translates overload into REST `503` as before.
- **Size limit:** the 64 KiB request limit is enforced through gRPC
  `MaxRecvMsgSize`; oversized requests are rejected.
- **Timeout:** unchanged; a timeout still only arises while waiting on the
  result stream (`504`).

This record **supersedes ADR-003** in full. The SOAP codec, the SOAP
handler, the SOAP submitter and `tests/acceptance/soap.robot` are removed.
The WSDL is no longer the contract; the protobuf definition takes its place.

## Consequences

- Positive: a typed, generated contract replaces hand-written XML
  marshalling and its error-prone parsing; the async split is untouched;
  internal transport is encrypted with runtime-generated certificates.
- Negative: the protobuf toolchain and code generation enter the build; the
  SOAP reference value (XML hardening, WSDL contract tests) is dropped and
  the SOAP code and acceptance suite must be removed.
- Risks: runtime-generated certificates need a defined rotation/renewal and
  trust setup between the two services; status-code mapping can drift from
  the REST surface. Mitigated by tests over the RPC error cases and the
  frontend translation.

## Alternatives

- Keep SOAP (ADR-003) — rejected by the Council decision.
- HTTP/JSON between frontend and backend — rejected because the Council
  chose gRPC and its typed contract over untyped JSON.
- gRPC without TLS on the internal hop — rejected; the Council requires
  TLS with runtime-generated certificates.

## References

- [ADR-003](ADR-003-soap-frontend-backend.md) — superseded by this record
- [ADR-002](ADR-002-async-jobs-redis-streams.md) — asynchronous jobs
- [ADR-012](ADR-012-async-calculation-split.md) — backend/result split
- [SPECS.md](../SPECS.md) — calculation submission
- [architecture.md](../architecture.md) — interfaces
