# Verteilter Taschenrechner (Distributed Calculator) — Project Overview

[README](../README.md) → [docs/index.md](index.md) → **PROJECT.md**

## 1. Short description

A web-based integer calculator built as a small distributed system. A
browser-facing WebUI talks to a Go frontend, which submits calculations over
gRPC with TLS to a Go backend. The backend persists every accepted calculation in
PostgreSQL, hands it to Redis Streams, and the operator service computes the
result. The frontend streams the results back and the UI polls until the
answer arrives. The project is a reference for a cleanly separated,
observable, reproducible service architecture.

| Field | Value |
|-------|-------|
| Project name | `Verteilter Taschenrechner` |
| Status | `active` |
| Responsible | `mc-chaos` |
| Repository | `https://github.com/mc-chaos/Verteilter-Taschenrechner-Golang` |
| Start date | `2026-12-20` |
| Target date | not fixed; tracked per milestone |

## 2. Purpose and vision

- **Problem:** The project demonstrates how a small, understandable feature
  (integer arithmetic) is implemented across real service boundaries with
  asynchronous processing, persistence, observability and deployment
  automation.
- **Vision:** A public reference project that shows a correct, secure and
  fully documented distributed Go application that others can run and study
  on a single machine.
- **Benefit:** Learners and contributors see the complete path from browser
  input through nginx, frontend, gRPC, backend, database, queue and worker,
  including traces, metrics, logs and acceptance tests.

## 3. Goals and non-goals

### Goals

- Correct integer arithmetic with arbitrary precision and an explicit,
  testable calculation contract.
- An asynchronous request path with durable persistence before queueing.
- Clean service boundaries: WebUI, frontend, backend and operator service.
- Observability from the first milestone: traces, metrics and structured
  logs correlated by a correlation ID.
- A bilingual web UI (English default, German toggle).
- A reproducible single-host deployment with rootless Podman and Compose.

### Non-goals

- Floating-point arithmetic, scientific notation, parentheses or operator
  precedence.
- Free-text expressions or a formula parser.
- High availability, horizontal scaling or multi-host operation.
- An own user-management system; authentication is delegated to an IdP.

## 4. Scope

### In scope

- Integer calculation with two operands, one operator (`+ - * /`) and
  arbitrary precision via `math/big`.
- REST/JSON API for the UI, gRPC with TLS between frontend and backend,
  HTTP/JSON between worker and operator services.
- PostgreSQL persistence, Redis Streams as the work queue, history and
  retention.
- Anonymous use first; Rauthy-based authentication in M10.
- OTel/OTLP telemetry, Robot Framework acceptance tests and GitHub CI.

### Out of scope

- Multi-tenant operation beyond the per-user history introduced in M10.
- Native mobile applications.
- Storing or managing user passwords.

## 5. Stakeholders and roles

| Role | Name | Responsibility |
|-------|------|---------------|
| Client | Human (project owner) | Requirements, decisions, final acceptance |
| Project lead | Orchestrator agent | Coordination, routing and integration |
| Development | Agent team (documenter, explorer, fixer, validator, and others) | Specification, implementation, tests, docs |
| Operations | `mc-chaos` | Hosting, deployment and repository administration |

## 6. Architecture (overview)

The system is split into a static WebUI behind nginx, a Go frontend, a Go
backend, Go operator services, PostgreSQL and Redis. Telemetry goes to an
OTel collector. The frontend is the only component exposed to the browser;
everything else stays on internal container networks.

### Components

| Component | Responsibility | Technology |
|-----------|----------------|------------|
| WebUI / nginx | Serves static UI assets and proxies the REST API | nginx (pinned image) |
| Frontend | REST/JSON API, gRPC client, Redis stream consumer, history via read-only DB role | Go 1.27.5 |
| Backend | gRPC server, validation, persistence, queue producer | Go 1.27.5 |
| Result worker | Consumes the job stream, calls the operator service, writes results | Go 1.27.5 |
| Operator service | Executes arithmetic per operator endpoint | Go 1.27.5 |
| Database | Durable calculation and history storage | PostgreSQL 16 |
| Queue | Work distribution and result stream | Redis 7 |
| Telemetry | Receives OTLP traces, metrics and logs | OTel Collector |
| Identity (M10) | OIDC provider with roles | Rauthy 0.38.4 |
| Trace viewer | Local inspection of telemetry | `otel-tui` |

### Architecture diagram

```text
Browser
  │ HTTP
  ▼
WebUI (nginx) ── REST/JSON ──► Frontend (Go)
                                 │  │  │
                                 │  │  └── read-only SQL ──► PostgreSQL 16
                                 │  └── XREAD stream ─────► Redis 7
                                 │ gRPC with TLS (SubmitCalculation)
                                 ▼
                              Backend (Go)
                                 │
                                 └── SQL + XADD ──────► PostgreSQL / Redis

result-worker (Go) ── XREADGROUP ──► Redis 7
result-worker (Go) ── HTTP/JSON ───► Operator service (Go)
result-worker (Go) ── UPDATE + XADD ► PostgreSQL / Redis

All services ── OTLP ──► OTel Collector ──► otel-tui (development)
```

## 7. Technology stack

| Area | Technology | Version |
|------|------------|---------|
| Language | Go | 1.27.5 (`go 1.27` in `go.mod`) |
| Module path | `github.com/mc-chaos/Verteilter-Taschenrechner-Golang` | — |
| Web server | nginx | pinned container image |
| Database | PostgreSQL | 16 |
| Queue | Redis | 7 |
| Identity provider | Rauthy | 0.38.4 (M10) |
| Observability | OTel Collector, `otel-tui` | pinned container image |
| Containers | rootless Podman + Compose | host-provided |
| Tooling | gopls v0.25.0, shfmt v3.15.0 | project-local in `.tools/bin` |
| Tests | `go test`, Robot Framework + Browser Library (Playwright) | project version pins |
| CI/CD | GitHub Actions | from M9 onward |

## 8. Data and interfaces

- **Data sources:** user input from the WebUI, the `calculations` table in
  PostgreSQL, and the Redis result stream.
- **Internal interfaces:** REST/JSON between WebUI and frontend; gRPC with
  TLS between frontend and backend; HTTP/JSON between result-worker and
  operator service; OTLP to the collector.
- **External systems:** Rauthy as OIDC provider from M10; no other external
  runtime dependency.

## 9. Security and compliance

- **Authentication/authorization:** anonymous owner first; from M10 Rauthy
  (OIDC, PKCE S256), roles `admin` and `user`, session cookie for `/api/*`,
  per-user history. No own user table; the IdP is the account source.
- **Data classification:** source code is public; calculation history is
  operational user data. From M10 only the IdP subject and display name are
  stored, never credentials.
- **Compliance requirements:** GPL-3.0 license; public repository with
  protected `main`, pull requests only, branch deletion on merge and the
  wiki disabled.
- **Secret management:** sensitive values only in local configuration that
  is ignored by Git; documentation uses placeholders such as `<DB_PASSWORD>`.

## 10. Quality assurance

- **Linting/format:** `gofmt`, `go vet`, `shfmt`; language support via gopls
  (project-local installation).
- **Tests:** TDD with a failing test first; `go test` for unit and
  integration tests including property-based tests; Robot Framework with
  Browser Library only for acceptance/E2E tests under `tests/acceptance/`.
- **Reviews:** a pull request is mandatory; gates are Test → Judge → Devil →
  Review → Documentation → Merge.

## 11. Milestones

| ID | Milestone | Target date | Status |
|----|-----------|-------------|--------|
| M0 | Skeleton | open | `abgeschlossen` |
| M1 | Walking Skeleton | open | `abgeschlossen` |
| M2 | Concept and specifications | open | `abgeschlossen` |
| M3 | Repository infrastructure | open | `abgeschlossen` |
| M4 | Calculation core | open | `abgeschlossen` |
| M5 | Services (backend microservices) | open | `abgeschlossen` |
| M6 | Database, queue and OTel | open | `abgeschlossen` |
| M7 | Acceptance tests | open | `abgeschlossen` |
| M8 | Documentation | open | `abgeschlossen` |
| M9 | GitHub CI | open | `abgeschlossen` |
| M10 | Authentication (Rauthy) | open | `abgeschlossen` |
| M11 | Human acceptance | open | `abgeschlossen` |
| M12 | Human directive (2026-12-21) | open | `abgeschlossen` |
| M13 | Restart v2 | open | `aktiv` |

M13 started on 2026-12-28 with a clean slate; the calculator is being rebuilt
from the existing documentation.

The ID follows the pattern `M<number>` or `M<number>.<number>`. Milestone
rules and allowed states are described in
[docs/task-management.md](task-management.md) and
[docs/project-start.md](project-start.md).

## 12. Risks and assumptions

| Risk | Impact | Measure |
|------|--------|---------|
| Runtime TLS certificate between frontend and backend | Untrusted or rotated certificates break the internal hop | Certificates generated at startup into `/run/grpc-tls`, server name verification; tests over the RPC path |
| Persisting and queueing are two systems | Lost or duplicated work if one step fails | Persist before `XADD`, idempotent stream consumer, integration tests |
| Single-host deployment | No availability if the host fails | Explicit non-goal, documented in architecture and operations |
| Browser polling has a fixed window | User sees a timeout instead of a result | Clear `timeout` status and a retry path in the UI |
| Arbitrary-precision input can be large | Memory and CPU pressure | Maximum 100 digits per operand and a request size limit |

### Assumptions

- The target environment is one Linux host with rootless Podman and Compose.
- Until M10 there is exactly one anonymous owner; per-user history starts
  with Rauthy.
- Operator services are called by the result-worker over HTTP/JSON; the
  backend only enqueues jobs.
- Container images can be pulled and pinned by digest or tag at deployment.

## 13. Open questions

- [x] All clarification questions Q1–Q38 were answered by the human on
  2026-12-20. New questions receive a sequential `Q` ID and a backlog task
  assigned to the human.

## 14. References

- [README.md](../README.md) — entry point and setup
- [AGENTS.md](../AGENTS.md) — project rules and workflow
- [docs/index.md](index.md) — documentation index
- [SPECS.md](SPECS.md) — requirements specification
- [architecture.md](architecture.md) — architecture
- [abnahme.md](abnahme.md) — acceptance catalog
- [pdr/PDR-001-integer-calculator.md](pdr/PDR-001-integer-calculator.md) — product decision

## 15. Change history

| Date | Version | Change | Author |
|------|---------|--------|--------|
| 2026-12-20 | 0.1.0 | Initial specification package from decisions Q1–Q38 | documenter |
