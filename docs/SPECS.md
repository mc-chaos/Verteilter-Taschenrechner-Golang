# Specification — Verteilter Taschenrechner (Distributed Calculator)

[README](../README.md) → [docs/index.md](index.md) → **SPECS.md**

## 1. Purpose and scope

This specification defines the behavior and quality requirements of the
distributed integer calculator. It is the contract for the milestones M0 to
M11 and is refined only through versioned changes. The product decision that
frames it is recorded in
[PDR-001](pdr/PDR-001-integer-calculator.md); the architecture is described
in [architecture.md](architecture.md).

- **Scope:** integer calculation, asynchronous request processing, history,
  bilingual WebUI, authentication from M10, observability and deployment.
- **Version:** `0.1.0`
- **Status:** `accepted`

## 2. Summary

The user enters two integer operands and one operator in the WebUI. The
frontend submits the request over gRPC with TLS to the backend. The backend
validates the input, persists the accepted calculation in PostgreSQL, then
appends a job to a Redis Stream. Operator services consume the job, compute
the result with `math/big` and publish it to the result stream. The frontend
reads the stream and the UI polls `GET /api/results/{id}` every 500 ms for at
most 5 s. Invalid input is rejected before any database row or queue job is
created. The history is durable across restarts.

## 3. Goals and non-goals

### Goals

- A precise, testable integer calculation contract.
- Asynchronous processing with durable state before queueing.
- Clear API boundaries and stable error codes.
- End-to-end observability with correlated traces, metrics and logs.
- A bilingual UI and a reproducible single-host deployment.

### Non-goals

- Floating-point numbers, scientific notation, parentheses, precedence or
  free-text formulas.
- Operator zero as an operand or divisor.
- Multi-host scaling or high availability before any later milestone.
- Own password storage or user administration.

## 4. Functional requirements

Priorities use `must`, `should` and `could`. Each criterion is testable.

| ID | Requirement | Priority | Acceptance criterion |
|----|-------------|----------|----------------------|
| FR-001 | Evaluate exactly one binary expression with two operands and one operator from `+ - * /`. | must | Each supported operator returns the mathematically correct integer result. |
| FR-002 | Accept operands with an optional leading sign (`+`/`-`). | must | `-7` and `+7` are parsed as integers; a lone sign is rejected. |
| FR-003 | Use arbitrary-precision integers via `math/big`. | must | Results beyond 64-bit range (for example a product of two 100-digit numbers) are exact. |
| FR-004 | Limit each operand to at most 100 digits (excluding sign). | must | A 100-digit operand is accepted; a 101-digit operand is rejected with `400`. |
| FR-005 | Reject `0` as an operand and as a divisor. | must | `0+5`, `5/0` and `0*0` return `400` with a stable code. |
| FR-006 | Truncate division toward zero. | must | `7/2 = 3`, `-7/2 = -3`, `7/-2 = -3`, `-7/-2 = 3`. |
| FR-007 | Allow negative and zero results. | must | `3-5 = -2` and `3-3 = 0` are returned as valid results. |
| FR-008 | Reject unsupported syntax: parentheses, precedence chains, free text, decimals and scientific notation. | must | `1+2+3`, `(1+2)`, `1.5+2`, `1e3+2` and `one+two` return `400`. |
| FR-009 | Expose `POST /api/calculate` accepting a JSON body with operands and operator. | must | Valid input returns `202` with a JSON body containing `calculation_id` as UUID. |
| FR-010 | Persist an accepted calculation in PostgreSQL before enqueueing it. | must | An integration test provokes a queue failure and still finds the persisted row. |
| FR-011 | Publish accepted work on the Redis Stream via `XADD` after persistence. | must | Each accepted request produces exactly one stream entry with the calculation ID. |
| FR-012 | Reject invalid input with `400`, a JSON object `{detail, code}` and no database row and no queue job. | must | Counts of rows and stream entries stay unchanged for invalid requests. |
| FR-013 | Expose `GET /api/results/{id}` returning `200` with the result, `404` for an unknown ID and `504` when the result is not available within the timeout window. | must | All three responses are covered by API tests. |
| FR-014 | Expose `GET /api/history` returning the visible history for the caller. | must | Callers see their own history; unauthenticated callers get `401` (ADR-013). |
| FR-015 | Expose `GET /api/health` reporting the availability of frontend, backend, PostgreSQL and Redis. | must | Healthy returns `200`; an unavailable dependency is reported with a non-healthy state. |
| FR-016 | Poll `GET /api/results/{id}` from the UI every 500 ms for at most 5 s. | must | The UI stops polling after a result, an error or 5 s and shows a timeout state. |
| FR-017 | Consume results in the frontend with `XREAD BLOCK 5000`. | must | The frontend receives result entries within the blocking window without busy waiting. |
| FR-018 | Apply backpressure at 16 concurrent and 128 waiting calculations and return `503` beyond that. | must | The backend rejects requests beyond its configured positive limits with gRPC `resource_exhausted`; the frontend returns `503` with a stable code. |
| FR-019 | Provide a unary gRPC interface between frontend and backend with RPC `SubmitCalculation` defined in `internal/grpcapi/calculator.proto` (ADR-014). | must | Requests and responses conform to the protobuf contract. |
| FR-020 | Describe the gRPC contract with a protobuf definition and generate the Go stubs from it; `internal/grpcapi/calculator.proto` is the reference. | must | The generated stubs in `internal/grpcapi` match the proto file. |
| FR-021 | Answer `SubmitCalculation` with a pure acceptance confirmation (`accepted` and `calculation_id`), not with the arithmetic result. | must | The response contains no result field. |
| FR-022 | Protect the internal gRPC hop with TLS using runtime-generated certificates and limit requests to 64 KiB via `MaxRecvMsgSize`; map errors to `invalid_argument`, `resource_exhausted` and `internal`. | must | Certificates are generated at startup into `/run/grpc-tls` and configured via `BACKEND_GRPC_TLS_*`; invalid backend configuration or unusable TLS paths fail startup; oversized messages are rejected; error mapping is covered by tests. |
| FR-023 | Backend enqueues the calculation; the result-worker dispatches to the operator service over HTTP/JSON. | must | Each operator has a service endpoint and the result-worker uses it. |
| FR-024 | Store calculations in PostgreSQL 16 in the `calculations` table with a UUID, operands, operator, result and `created_at` (`TIMESTAMPTZ`) as the only timestamp source. | must | The schema migration exists and `created_at` is set by the database. |
| FR-025 | Extend the schema in M10 with `owner_sub`, `owner_name` and `status` (`done`, `error`, `timeout`). | must | A forward migration adds the columns without data loss. |
| FR-026 | Enforce retention: after every insert, delete all but the newest 10 rows per owner in the same transaction under an advisory lock. | must | Inserting row 11 removes the oldest row atomically for that owner. |
| FR-027 | Show admins the union of the newest 10 rows per user, at most 30 rows. | must | With four users the admin view shows at most 30 rows, newest 10 each. |
| FR-028 | Keep history across restarts. | must | After a container restart `GET /api/history` returns the same entries. |
| FR-029 | ~~Use one anonymous owner before M10.~~ Superseded by ADR-013: login is required, there is no anonymous owner. | must | Obsolete; covered by FR-030. |
| FR-030 | Authenticate from M10 with Rauthy (OIDC, PKCE S256), roles `admin`/`user`, a session cookie for `/api/*` and per-user history. | must | Login, role checks and per-user history pass acceptance tests. |
| FR-031 | Read the history in the frontend through a read-only database role. | must | The frontend role cannot insert, update or delete. |
| FR-032 | Provide a bilingual WebUI: English by default with a German toggle, project name in the header. | must | Every visible string switches language and the choice survives a reload. |
| FR-033 | Deploy with rootless Podman and Compose on one host, publishing only the WebUI on loopback, with internal networks and pinned images. | must | The compose file exposes exactly one loopback port; images carry pinned versions. |
| FR-034 | Emit OTel traces, metrics and structured logs with a correlation ID via OTLP to the collector. | must | A request produces one connected trace; logs and metrics carry the trace ID. |
| FR-035 | Return errors as a JSON object with `detail` (human-readable message) and `code` (stable machine-readable code). | must | All error responses share the shape and documented codes. |
| FR-036 | Use English for code, commits, documents and error messages; provide German only in the chat with the human and via the UI toggle. | must | Repository content is English; the UI toggle covers German. |

## 5. Non-functional requirements

| ID | Requirement | Category | Target value |
|----|-------------|----------|--------------|
| NFR-001 | Arithmetic is exact for all accepted inputs. | Correctness | Property tests compare against an independent reference implementation. |
| NFR-002 | Untrusted input is bounded and parsed safely. | Security | 64 KiB request limit (`MaxRecvMsgSize`), 100 digits per operand, TLS on the internal gRPC hop. |
| NFR-003 | A calculation is either answered or shown as a timeout within one waiting cycle. | Latency | UI feedback within 5 s. |
| NFR-004 | Accepted work and history survive process restarts. | Durability | Persistence before queueing; history verified after restart. |
| NFR-005 | Every request is traceable end to end. | Observability | One trace per request; logs and metrics correlated by trace ID. |
| NFR-006 | The deployment exposes no service except the WebUI. | Security | One loopback port; internal container networks; pinned images. |
| NFR-007 | The stack runs reproducibly on one Linux host. | Portability | Rootless Podman + Compose with documented start commands. |
| NFR-008 | The code base is testable and maintainable. | Maintainability | TDD, `go test` unit/integration/property tests, idiomatic Go layout, Conventional Commits. |
| NFR-009 | The UI is fully available in English and German. | Internationalization | No untranslated user-facing string in either language. |
| NFR-010 | No credentials or personal data are stored beyond what the IdP provides. | Privacy | No own user table; only IdP subject and display name from M10. |
| NFR-011 | Secrets never enter the repository. | Security | Local ignored configuration only; docs use placeholders. |

## 6. User stories

User stories use sequential IDs `US-001`, `US-002` and so on. Each story is
linked from its implementing tasks via `--ref` once those tasks exist.

### US-001: Calculate an integer expression anonymously

- **Actor:** Visitor without an account
- **Goal:** Submit two integers and one operator and receive the correct result
- **Benefit:** Use the calculator immediately without registration
- **Acceptance criteria:**
  - [ ] A valid request returns `202` and a UUID `calculation_id`.
  - [ ] The result appears in the UI within 5 s.
  - [ ] Negative and zero results are displayed correctly.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-001` when created.

### US-002: Receive a clear validation error

- **Actor:** Visitor
- **Goal:** Understand why an input was rejected
- **Benefit:** Correct the input without guessing
- **Acceptance criteria:**
  - [ ] Invalid input returns `400` with `detail` and a stable `code`.
  - [ ] No database row and no queue entry are created.
  - [ ] The UI shows the message in the selected language.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-002` when created.

### US-003: See a timeout instead of waiting forever

- **Actor:** Visitor
- **Goal:** Get feedback when no result arrives within 5 s
- **Benefit:** Know that the request may be retried
- **Acceptance criteria:**
  - [ ] Polling stops after 5 s.
  - [ ] A timeout state is shown.
  - [ ] The calculation remains visible in the history.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-003` when created.

### US-004: Browse the calculation history

- **Actor:** Visitor
- **Goal:** See previous calculations
- **Benefit:** Reuse and compare earlier results
- **Acceptance criteria:**
  - [ ] `GET /api/history` returns the newest entries first.
  - [ ] The list survives a restart of the stack.
  - [ ] At most 10 entries per owner are retained.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-004` when created.

### US-005: Know when the service is overloaded

- **Actor:** Visitor
- **Goal:** Receive an explicit `503` when capacity is exhausted
- **Benefit:** Understand that the request was not accepted
- **Acceptance criteria:**
  - [ ] Beyond 16 concurrent and 128 waiting requests the API returns `503`.
  - [ ] The response uses the standard error object.
  - [ ] The UI displays a retry hint.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-005` when created.

### US-006: Use the UI in English or German

- **Actor:** Visitor
- **Goal:** Switch the interface language
- **Benefit:** Read the UI in the preferred language
- **Acceptance criteria:**
  - [ ] English is the default.
  - [ ] A German toggle translates all visible strings.
  - [ ] The choice survives a reload.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-006` when created.

### US-007: Sign in with Rauthy (M10)

- **Actor:** Registered user
- **Goal:** Authenticate via OIDC with PKCE S256
- **Benefit:** Get a personal history and role-based access
- **Acceptance criteria:**
  - [ ] Login redirects to Rauthy and returns with a session cookie.
  - [ ] Roles `admin` and `user` are enforced.
  - [ ] Logout ends the session.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-007` when created.

### US-008: Keep a per-user history (M10)

- **Actor:** Signed-in user
- **Goal:** See only my own calculations
- **Benefit:** Privacy between users
- **Acceptance criteria:**
  - [ ] Each row carries `owner_sub` and `owner_name`.
  - [ ] A user sees only their own history.
  - [ ] Retention applies per owner.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-008` when created.

### US-009: Inspect retained history as admin (M10)

- **Actor:** Administrator
- **Goal:** See the newest entries of all users
- **Benefit:** Operate and support the system
- **Acceptance criteria:**
  - [ ] The view is the union of the newest 10 rows per user.
  - [ ] At most 30 rows are shown.
  - [ ] Non-admins receive `403`.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-009` when created.

### US-010: Trace a calculation end to end

- **Actor:** Developer or operator
- **Goal:** Follow one request through all components
- **Benefit:** Diagnose errors and verify behavior
- **Acceptance criteria:**
  - [ ] One trace contains connected spans from nginx to the database and queue.
  - [ ] Logs and metrics reference the trace ID.
  - [ ] The trace is visible in `otel-tui`.
- **Epic:** `M2` (Concept and specifications)
- **Implementing tasks:** none yet; linked via `--ref US-010` when created.

## 7. Interfaces and data

### 7.1 Public REST/JSON API

| Method | Path | Success | Errors |
|--------|------|---------|--------|
| `POST` | `/api/calculate` | `202` `{calculation_id}` | `400` invalid input, `503` overloaded |
| `GET` | `/api/results/{id}` | `200` result object | `404` unknown ID, `504` timeout |
| `GET` | `/api/history` | `200` list of entries | `401`/`403` from M10 |
| `GET` | `/api/health` | `200` dependency status | `503` when unhealthy |

The request body of `POST /api/calculate` contains `left`, `right`
and `operator`. Operands are decimal integer strings; the operator is one of
`+`, `-`, `*`, `/`. The frontend rejects request bodies larger than 64 KiB
with `413` and the standard `INVALID_REQUEST` error object.

The machine-readable contract is [specs/rest.yaml](specs/rest.yaml).

### 7.2 Internal gRPC interface

- Transport: HTTP/2 over TLS; unary RPC (ADR-014).
- Contract: protobuf definition `internal/grpcapi/calculator.proto` with
  generated Go stubs in `internal/grpcapi`.
- Service and RPC: `Calculator.SubmitCalculation`.
- Request: `operator`, `left`, `right` (required), `owner_sub` and
  `owner_name` (optional). Response: acceptance confirmation with `accepted`
  and `calculation_id`; never the arithmetic result.
- Transport security: TLS with certificates generated at runtime, shared
  through the `/run/grpc-tls` volume and configured via
  `BACKEND_GRPC_TLS_CERT`, `BACKEND_GRPC_TLS_KEY`, `BACKEND_GRPC_TLS_CA` and
  `BACKEND_GRPC_TLS_SERVER_NAME`. The backend listens on `:8083`
  (`BACKEND_GRPC_ADDR`); the frontend dials `backend:8083`.
- Limits: 64 KiB `MaxRecvMsgSize`.
- Error mapping: `invalid_argument` for invalid operands, division by zero
  and malformed requests; `resource_exhausted` for overload; `internal` for
  server errors. The result stays asynchronous over the Redis stream and
  polling.
- Health: the backend health endpoint remains HTTP on `:8081`.
- Environment: `BACKEND_GRPC_ADDR` defaults to `:8083`;
  `CALCULATION_STREAM` to `calculations`; `BACKEND_MAX_CONCURRENT` to `16`;
  `BACKEND_MAX_WAITING` to `128`; `BACKEND_GRPC_TLS_CERT`,
  `BACKEND_GRPC_TLS_KEY` and `BACKEND_GRPC_TLS_CA` to
  `/run/grpc-tls/backend.crt`, `/run/grpc-tls/backend.key` and
  `/run/grpc-tls/ca.crt`; and `BACKEND_GRPC_TLS_SERVER_NAME` to `backend`.
  `PG_DSN` is required. `REDIS_ADDR` defaults to `localhost:6379`. Health has
  no environment override and checks PostgreSQL and Redis.
- Startup validation: the gRPC and Redis addresses must have host-and-port
  form, concurrency and waiting limits must be positive integers, TLS
  settings must not be blank, and TLS paths must be usable for certificate
  generation/loading. Invalid values fail startup.
- Contract document: `internal/grpcapi/calculator.proto`. The former
  [specs/calculator.wsdl](specs/calculator.wsdl) is superseded by ADR-014 and
  kept for history.

### 7.3 Queue and result stream

The backend appends one entry per accepted calculation with `XADD` after the
database commit. The frontend consumes results with `XREAD BLOCK 5000`.
Stream entries carry the calculation ID, the status and, when available, the
result. Backpressure is applied at 16 concurrent and 128 waiting jobs.

### 7.4 Database

The `calculations` table stores:

| Column | Meaning |
|--------|---------|
| `id` | UUID primary key |
| `left_operand`, `right_operand` | Exact integer text, never floating point |
| `operator` | One of `+ - * /` |
| `result` | Exact integer text, nullable until computed |
| `created_at` | `TIMESTAMPTZ`, only timestamp source |
| `owner_sub`, `owner_name` | Added in M10 from IdP claims |
| `status` | Added in M10: `done`, `error` or `timeout` |

The backend owns the schema and all migrations. The frontend reads history
through a read-only role. Retention deletes all but the newest 10 rows per
owner inside the inserting transaction under an advisory lock.

### 7.5 Error and status model

For backend `SubmitCalculation`, the operator must be one of `+`, `-`, `*` or
`/`. Each signed decimal operand must contain 1–100 digits (excluding an
optional leading sign) and must not be zero. Invalid requests are rejected
before persistence or queue publication.

Error responses are JSON objects:

```json
{ "detail": "Operand must not be zero.", "code": "INVALID_OPERAND" }
```

| Code | HTTP | Meaning |
|------|------|---------|
| `INVALID_REQUEST` | 400 | Malformed body or missing field |
| `INVALID_OPERAND` | 400 | Non-integer, too many digits or zero |
| `INVALID_OPERATOR` | 400 | Operator not in `+ - * /` |
| `NOT_FOUND` | 404 | Unknown calculation ID |
| `FORBIDDEN` | 403 | Missing role (M10) |
| `UNAUTHENTICATED` | 401 | Missing session (M10) |
| `TIMEOUT` | 504 | No result within the waiting window |
| `OVERLOADED` | 503 | Backpressure limit reached |
| `INTERNAL_ERROR` | 500 | Unexpected failure |

A calculation logically moves from `accepted` to `queued` to `done`,
`error` or `timeout`. The persisted `status` column is introduced with the
M10 schema evolution; before that, the result field and the API timeout
represent the same states.

## 8. Constraints and assumptions

- **Technical constraints:** Go 1.27.5 with `go 1.27` in `go.mod`; module path
  `github.com/mc-chaos/Verteilter-Taschenrechner-Golang`; idiomatic Go layout
  with `go.mod` at the root, `cmd/<binary>/` and `internal/...`, no `src/`;
  GPL-3.0; project-local tools only.
- **Deployment constraints:** one host, rootless Podman and Compose, only the
  WebUI on loopback, pinned images, no secrets in the repository.
- **Assumptions:** login via the IdP is required (ADR-013, no anonymous
  owner); the IdP is the only
  account source; operator services may be simulated until M5; a single host
  is sufficient because availability is not a goal.

## 9. Acceptance criteria

- [ ] All functional and non-functional requirements are covered by tests or
  documented evidence.
- [ ] The acceptance catalog [abnahme.md](abnahme.md) passes for AB1–AB7.
- [ ] No unresolved findings remain in reviews or the backlog.
- [ ] The documentation set is complete and reachable from
  [docs/index.md](index.md).

## 10. Open questions

- [x] Q1–Q38 were answered by the human on 2026-12-20. New questions get a
  sequential `Q` ID and a backlog task assigned to the human.

## 11. References

- [docs/index.md](index.md) — documentation index
- [docs/PROJECT.md](PROJECT.md) — project overview
- [docs/architecture.md](architecture.md) — architecture
- [docs/abnahme.md](abnahme.md) — acceptance catalog
- [docs/pdr/PDR-001-integer-calculator.md](pdr/PDR-001-integer-calculator.md) — product decision
- [docs/pdr/README.md](pdr/README.md) — PDR process
- [docs/task-management.md](task-management.md) — backlog and milestones

## 12. Change history

| Date | Version | Change | Author |
|------|---------|--------|--------|
| 2026-12-20 | 0.1.0 | Initial specification from decisions Q1–Q38 | documenter |
