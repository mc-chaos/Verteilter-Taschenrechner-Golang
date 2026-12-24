# ADR-003: SOAP 1.1 Between Frontend and Backend

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`superseded by ADR-014`

## Context

The frontend submits calculations to the backend. The interface must have an
explicit, verifiable contract and must treat XML input as hostile. A decision
is needed on the protocol, on how the contract is described, and on how the
parser is hardened.

## Decision

The frontend and backend communicate over SOAP 1.1. The operation is
`SubmitCalculation` in namespace `urn:verteilter-taschenrechner:soap:v1`. The
service is implemented by hand with `encoding/xml` (no SOAP framework), and a
WSDL document is the contract that tests validate against. The exchange is
request-response with a pure acceptance confirmation (`accepted` and
`calculation_id`), not the arithmetic result. The parser rejects DOCTYPE
declarations and external entities (XXE protection), and request bodies are
limited to 64 KiB.

The rationale: a hand-written SOAP layer with a WSDL contract exercises XML
hardening and contract testing, which is exactly the reference value the
project wants, and keeping the response to an acceptance confirmation matches
the asynchronous model.

## Consequences

- Positive: an explicit, versioned contract; no heavy framework dependency;
  and a parser that is demonstrably hardened against XXE.
- Negative: hand-written XML marshalling is error-prone and needs contract
  tests against the WSDL.
- Risks: malformed or oversized payloads. These are mitigated by rejecting
  DOCTYPE and external entities and by the 64 KiB limit.

## Alternatives

- HTTP/JSON between frontend and backend — rejected because a plain JSON hop
  would not demonstrate the XML contract and hardening that give this
  boundary its reference value.
- gRPC — rejected because it needs a protobuf toolchain and code generation,
  and its binary contract is less transparent to inspect than a WSDL.

## References

- [SPECS.md](../SPECS.md) — FR-019 to FR-022, NFR-002
- [architecture.md](../architecture.md) — interfaces
- [threat-model.md](../threat-model.md) — XML parser threats
