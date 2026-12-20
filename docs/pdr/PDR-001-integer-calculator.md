# PDR-001: Integer Calculator with Asynchronous Processing, Anonymous First and a Bilingual UI

## Date/Author

- **Date:** 2026-12-20
- **Author:** documenter, on behalf of the human project owner (decisions Q1–Q38)

## Task-ID

`TASK-1.3`

## Status

`accepted`

## Context

The project is a distributed calculator written in Go and intended as a
public reference for a clean, observable service architecture. Before the
start, 38 clarification questions (Q1–Q38) were answered by the human. The
answers fix the calculation contract, the processing model, the
authentication path, the UI language, and the repository and license
settings. This record captures the product decisions; the detailed
requirements are in [SPECS.md](../SPECS.md).

## Decision

1. **Integer calculator.** Arithmetic uses `math/big` with arbitrary
   precision. Two operands and one operator `+ - * /` are supported,
   operands may carry a sign, and each operand is limited to 100 digits.
   Operand `0` is invalid, including as a divisor. Division truncates toward
   zero (`7/2 = 3`, `-7/2 = -3`). Negative and zero results are valid.
   Parentheses, precedence, free text, floating point and scientific
   notation are non-goals.
2. **Asynchronous processing.** `POST /api/calculate` returns `202` with a
   UUID `calculation_id`. The backend persists first in PostgreSQL, then
   appends to a Redis Stream. The frontend reads results with
   `XREAD BLOCK 5000`, and the UI polls `GET /api/results/{id}` every 500 ms
   for at most 5 s. Backpressure at 16 concurrent and 128 waiting requests
   yields `503`. Invalid input yields `400` without a database row or queue
   job.
3. **Anonymous first, authentication in M10.** Before M10 there is one
   anonymous owner. In M10 Rauthy provides OIDC with PKCE S256, the roles
   `admin` and `user`, a session cookie for `/api/*`, and per-user history.
   There is no own user table; the IdP is the account source.
4. **Bilingual UI.** The WebUI is English by default with a German toggle
   and shows the project name in the header. Code, commits, documents and
   error messages are English; German is used in the chat with the human and
   in the UI toggle.
5. **Public repository under GPL-3.0.** The project lives in its own public
   GitHub repository `mc-chaos/Verteilter-Taschenrechner-Golang` with module
   path `github.com/mc-chaos/Verteilter-Taschenrechner-Golang`. `main` is
   protected and pull-request-only, branches are deleted on merge, and the
   wiki is disabled.

The decisions on Go 1.27.5, the deployment with rootless Podman and Compose,
the SOAP interface between frontend and backend, OTel observability and the
milestone plan are documented in [architecture.md](../architecture.md) and
[SPECS.md](../SPECS.md).

## Consequences

- Positive: The scope stays small and testable, the asynchronous design
  matches the distributed reference goal, anonymous use keeps the first
  milestones simple, and the bilingual UI widens the audience.
- Negative: Asynchronous processing adds race and timeout handling; a
  hand-written SOAP layer and two languages increase maintenance effort.
- Risks: Stream and database can drift if persistence and queueing are not
  ordered correctly; browser polling may show timeouts under load. These are
  mitigated by persist-before-queue ordering, idempotent consumers,
  integration tests and an explicit timeout state.

## Alternatives

- Floating-point or expression-parsing calculator — rejected, because the
  integer contract is simpler, exactly testable and sufficient for the
  reference purpose.
- Synchronous request/response calculation — rejected, because the project
  is meant to demonstrate asynchronous, decoupled services.
- Authentication from the first milestone — rejected, because anonymous use
  keeps early milestones small; auth arrives in M10.
- German-only or English-only UI — rejected in favor of a bilingual UI.
- Private repository or a permissive non-GPL license — rejected; the project
  is intended as a public, freely shareable reference under GPL-3.0.

## References

- [SPECS.md](../SPECS.md) — requirements and user stories
- [architecture.md](../architecture.md) — component and deployment design
- [pdr/README.md](README.md) — PDR process and template
- [task-management.md](../task-management.md) — backlog and milestone rules
- [principles.md](../principles.md) — binding working principles
- [docs/index.md](../index.md) — documentation index
