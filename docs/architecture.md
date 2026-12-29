# Architecture — Verteilter Taschenrechner (Distributed Calculator)

[README](../README.md) → [docs/index.md](index.md) → **architecture.md**

## 1. Overview

The system is a small distributed application with a strict separation
between the browser edge, the UI/API frontend, the calculation backend,
the operator service and shared data stores. Requests are asynchronous: the
backend accepts work, persists it, and publishes it to a Redis Stream;
results flow back through a second stream path and are read by the UI.

All services are written in Go 1.27.5 and follow the idiomatic layout
`cmd/<binary>/` plus `internal/...`. PostgreSQL is the durable store, Redis
the transient queue and result channel, and an OTel Collector receives all
telemetry.

## 2. Context and goals

- **Domain context:** A visitor enters two integers and an operator and
  receives a result. From M10 a signed-in user gets a personal history and an
  administrator can inspect retained entries.
- **Technical goals:** explicit service boundaries, an asynchronous pipeline
  with durable state before queueing, a typed gRPC contract over TLS between
  frontend and backend, and observability from the start.
- **Quality attributes:** correctness, security of input parsing, durability
  of history, operability on a single host, maintainability through tests,
  and full English/German internationalization of the UI.

## 3. System context (C4 Level 1)

| Actor/System | Description | Relationship |
|--------------|-------------|--------------|
| Visitor / user | Person using the WebUI | Sends calculations, reads results and history |
| Administrator (M10) | User with role `admin` | Inspects retained history |
| Verteilter Taschenrechner | The calculator system | Provides calculation and history |
| Rauthy (M10) | External OIDC identity provider | Authenticates users, supplies roles and claims |
| OTel backend / `otel-tui` | Telemetry consumer | Receives traces, metrics and logs from the collector |
| Developer / operator | Maintains and runs the stack | Deploys, observes and tests |

```text
        ┌──────────────┐        ┌───────────────────────────┐
        │ Visitor/User │───────►│ Verteilter Taschenrechner │
        └──────────────┘        └───────────┬───────────────┘
                                            │ OTLP
                                            ▼
                                   ┌─────────────────┐
                                   │ OTel Collector  │──► otel-tui
                                   └─────────────────┘
        ┌──────────────┐   OIDC    ▲
        │    Rauthy    │───────────┘  (M10, frontend only)
        └──────────────┘
```

## 4. Containers/components (C4 Level 2/3)

| Container/Component | Responsibility | Technology |
|---------------------|----------------|------------|
| WebUI (nginx) | Serve static assets, terminate the browser edge, proxy `/api/*` | nginx, pinned image |
| Frontend | REST/JSON API, session handling (M10), gRPC client, stream consumer, history via read-only role | Go 1.27.5 |
| Backend | gRPC server, input validation, persistence as `pending`, queue producer; HTTP health endpoint on `:8081` | Go 1.27.5 |
| Operator service | HTTP/JSON arithmetic endpoints `/add`, `/sub`, `/mul`, `/div`, `/health`; pure calculation | Go 1.27.5, `math/big` |
| Result worker | Consumes the job stream in a consumer group, evaluates over the operator service, updates `done`/`error`, publishes results | Go 1.27.5 |
| History worker | Prunes stored history on an interval (`HISTORY_KEEP`, `HISTORY_INTERVAL`) | Go 1.27.5 |
| PostgreSQL | Durable calculations, owner metadata, retention | PostgreSQL 16 |
| Redis | Work stream and result stream, backpressure signals | Redis 7 |
| OTel Collector | Receive OTLP, export to the local backend | OTel Collector, pinned image |
| Rauthy | OIDC login, roles `admin`/`user` | Rauthy 0.38.4 (M10) |
| `otel-tui` | Developer trace viewer on the host | host tool |

The backend no longer calculates. It validates the request, stores the
calculation as `pending` and publishes the job; the result worker consumes
the job, calls the operator service over HTTP/JSON and publishes the result.

### 4.1 Service layout

Since M5 the runtime is split into separate services, each with its own
healthcheck and, where applicable, its own stream access. The decision and
its consequences are recorded in
[ADR-011](adr/ADR-011-operator-service-split.md).

```text
             HTTP                      REST API / gRPC client
Browser ──────────► nginx ──────────► frontend ──gRPC/TLS──► backend
                                        ▲                      │
                                        │ XREAD result stream │ SQL + XADD
                                        │                      ▼
                                        │               PostgreSQL / Redis
                                        │                │            │
                                        │         history-worker  result-worker
                                        │         (retention)     (stream consumer)
                                        │                              │ HTTP/JSON
                                        │                              ▼
                                                                   operator (calc)
```

- **operator** (`cmd/operator`, `internal/operator`): one HTTP/JSON service
  with `POST /add`, `/sub`, `/mul`, `/div` and `GET /health`, listening on
  `OPERATOR_ADDR` (default `:8082`). It evaluates through `calc.Evaluate`
  and answers `{"result": "…"}` or an error `{"code": …, "detail": …}`
  (`DIVISION_BY_ZERO`, `INVALID_OPERAND`, `INVALID_REQUEST`, `NOT_FOUND`,
  `METHOD_NOT_ALLOWED`); the request body is limited to 64 KiB.
- **result-worker** (`cmd/result-worker`, `internal/worker`): consumes the
  job stream (`JOB_STREAM`, default `calculations`) from `REDIS_ADDR` as a
  member of the consumer group (`CONSUMER_GROUP`, default `result-workers`,
  consumer `CONSUMER_NAME`, default `result-worker-1`). For each job it
  evaluates over the operator service (`OPERATOR_URL`, default
  `http://localhost:8082`), updates the stored row to `done` or `error` and
  publishes the outcome to the result stream (`RESULT_STREAM`, default
  `results`). `OPERATOR_URL` must be an HTTP(S) URL with a host. It requires
  `PG_DSN`.
- **history-worker** (`cmd/history-worker`): prunes history on an interval
  through `worker.RetentionLoop` and `store.Postgres.Prune`; it requires
  `PG_DSN` (section 4.3).

The backend (`cmd/backend`, `internal/backend`) reads this environment
configuration at startup:

| Variable | Default | Validation and use |
|----------|---------|--------------------|
| `BACKEND_GRPC_ADDR` | `:8083` | Must have a valid host-and-port form; the gRPC listener binds to it. |
| `CALCULATION_STREAM` | `calculations` | Redis Stream that receives accepted jobs. |
| `BACKEND_MAX_CONCURRENT` | `16` | Must be a positive integer; maximum concurrently processed submissions. |
| `BACKEND_MAX_WAITING` | `128` | Must be a positive integer; maximum queued submissions waiting for a slot. |
| `BACKEND_GRPC_TLS_CERT` | `/run/grpc-tls/backend.crt` | Nonblank certificate path; certificates are generated at startup. |
| `BACKEND_GRPC_TLS_KEY` | `/run/grpc-tls/backend.key` | Nonblank key-file path; certificates are generated at startup. |
| `BACKEND_GRPC_TLS_CA` | `/run/grpc-tls/ca.crt` | Nonblank CA certificate path; certificates are generated at startup. |
| `BACKEND_GRPC_TLS_SERVER_NAME` | `backend` | Must not be blank; used when generating the certificates. |
| `PG_DSN` | required | PostgreSQL connection string; startup fails if unset or PostgreSQL cannot be reached. |
| `REDIS_ADDR` | `localhost:6379` | Must have a valid host-and-port form; startup fails if Redis cannot be reached. |

Unset or empty values with defaults select the defaults shown above. A
configured non-positive or malformed concurrency limit, invalid listener or
Redis address, or blank TLS setting causes startup failure. TLS certificate
generation or loading also fails startup if the configured paths cannot be
used. The HTTP dependency-health listener is fixed at `:8081`; it checks
PostgreSQL and Redis and has no environment override. The gRPC server limits
each received message to 64 KiB.

The frontend (`cmd/frontend`, `internal/api`, `internal/frontend`) serves the
REST API and configures its backend client, result reader and health probes
from this environment:

| Variable | Default | Validation and use |
|----------|---------|--------------------|
| `FRONTEND_ADDR` | `:8080` | Must have a valid host-and-port form; the HTTP API binds to it. |
| `BACKEND_GRPC_ADDR` | `backend:8083` | Must have a valid host-and-port form; the frontend dials the backend here. |
| `BACKEND_GRPC_TLS_CA` | `/run/grpc-tls/ca.crt` | Must not be blank; the file must contain a usable CA certificate. |
| `BACKEND_GRPC_TLS_SERVER_NAME` | `backend` | Must not be blank; used as the TLS server name. |
| `FRONTEND_RESULT_STREAM` | unset | If unset or empty, falls back to `RESULT_STREAM`; the final default is `results`. |
| `RESULT_STREAM` | `results` | Fallback result stream name when `FRONTEND_RESULT_STREAM` is unset or empty. |
| `PG_DSN` | required | Connection string for frontend history reads; startup fails if unset. |
| `REDIS_ADDR` | `localhost:6379` | Must have a valid host-and-port form; used for result reads and Redis health. |
| `BACKEND_HEALTH_URL` | `http://backend:8081/health` | Must be an HTTP(S) URL with a host; the frontend probes this URL. |
| `RAUTHY_ISSUER_URL` | required | Must not be blank and must be an HTTP(S) URL with a host; used to fetch OIDC discovery metadata. |
| `RAUTHY_CLIENT_ID` | required | Must not be blank; identifies the frontend to the OIDC provider. |
| `RAUTHY_CLIENT_SECRET` | unset | Optional; if set, sent during the authorization-code token exchange. |
| `RAUTHY_REDIRECT_URI` | required | Must not be blank and must be an HTTP(S) URL with a host; registered callback URI, normally ending in `/auth/callback`. |

Empty address values select their defaults before validation. Invalid address
shapes, blank TLS settings, an unreadable or invalid CA file, a missing
`PG_DSN`, or an invalid backend health URL prevents startup. The frontend
health route is `GET /api/health`; it aggregates frontend, backend,
PostgreSQL and Redis status, returning `200` when all are healthy and `503`
when any dependency is unavailable. Each dependency probe has a 2-second
timeout. The backend probe defaults to `http://backend:8081/health`; this is
separate from the browser-facing API route.

The three required `RAUTHY_*` settings have no defaults. Startup fails when
`RAUTHY_ISSUER_URL`, `RAUTHY_CLIENT_ID` or `RAUTHY_REDIRECT_URI` is blank; the
issuer and redirect values must also be HTTP(S) URLs with a host. The client
secret is optional, including for a public PKCE client.

### 4.2 Dispatch seam

The result worker, not the backend, calls the operator service. The backend
validates, stores `pending` and publishes the job; `worker.ProcessJob`
evaluates it through `internal/operator.Client`:

- `internal/operator.Client` posts `{"left": …, "right": …}` to the matching
  endpoint and reads `{"result": …}`. It bounds the response to 64 KiB.
- A 4xx answer becomes a `RemoteError` carrying `code` and `detail`; an
  unreachable service, a read error or a 5xx answer wraps
  `operator.ErrUnavailable`.
- On a calculation error the worker attempts to store the row as `error`
  (empty result) and publish `{"status": "error", "error": {"code":
  "CALCULATION_FAILED", "detail": …}}`; these writes are best effort, and the
  job is acknowledged even if either write fails. On success it stores `done`
  with the result and publishes `{"status": "done", "result": …}`.
- Transient failures—an unavailable operator (`operator.ErrUnavailable`),
  store errors or result-publish errors on the success path—leave the entry
  unacknowledged for retry and are not dead-lettered. Retries use exponential
  backoff.
- Malformed jobs return `worker.ErrPermanentJob`. When `calculation_id` is
  present, each attempt best-effort stores a terminal `error` status and
  publishes `CALCULATION_FAILED`. Permanent failures are acknowledged and
  dropped after three attempts per entry ID; transient failures do not count
  toward this limit.
- The consume loop reads pending entries (`XREADGROUP` ID `0`) before new
  entries and processes them first. It acknowledges each successfully handled
  entry immediately. Handler errors are reported; permanent failures remain
  pending until dead-lettered. Non-cancellation read, acknowledgement or claim
  errors stop the loop; context cancellation ends it cleanly.
- Every iteration uses `internal/stream.Client.AutoClaim` (`XAUTOCLAIM`) to
  reclaim stale pending entries in the consumer group, with a 30-second
  minimum idle time and a scan cursor. Claimed entries follow the same
  processing and acknowledgement rules.
- The frontend maps a server fault to `503 UNAVAILABLE` (section 9).

### 4.3 Retention

On each `Save`, the store enforces retention in the insert transaction:
under a per-owner `pg_advisory_xact_lock`, it keeps the newest 10 rows for
that owner and deletes older rows (FR-026, ADR-004). PostgreSQL sets
`created_at` with `DEFAULT now()` (FR-024). The history worker also runs
`store.Postgres.Prune` periodically; each prune keeps the newest `keep` rows
per owner. `AdminHistory` returns the union of the newest 10 rows per owner,
capped at 30 rows (FR-027). The history worker is configured through
environment variables:

| Variable | Default | Meaning |
|----------|---------|---------|
| `PG_DSN` | required | PostgreSQL connection string |
| `HISTORY_KEEP` | `10` | Rows kept per prune |
| `HISTORY_INTERVAL` | `1m` | Pause between two prunes |

A prune error is logged and does not stop the loop; a non-positive `keep` is
rejected.

### 4.4 Authentication and sessions

The frontend authenticates users through Rauthy using the OIDC authorization
code flow with PKCE S256 (ADR-013). It fetches provider metadata from
`<RAUTHY_ISSUER_URL>/.well-known/openid-configuration`; the authorization,
token and userinfo endpoints are required, while `end_session_endpoint` is
optional.

`GET /auth/login` creates a random state, nonce and PKCE verifier. State, nonce
and verifier remain in a server-side pending-login entry, expire after 10
minutes and can be consumed only once. Expired entries are purged during login
creation and callback consumption. The pending-login map is capped at 1,024
entries; when full, it evicts the entry expiring soonest to admit a new login.
The browser is redirected to the discovered authorization endpoint with the
code response type, client ID, redirect URI, state, nonce and S256 challenge
(not the verifier). On
`GET /auth/callback`, the frontend consumes the pending state, exchanges the
authorization code at the token endpoint, compares the ID token's nonce claim
with the pending nonce, and requests `sub`, `name` and `roles` from userinfo.
The ID-token signature is not verified by this implementation. A user with
`admin` in the returned roles receives role `admin`; all other users receive
role `user`.

The frontend stores the identity and ID token in its server-side session
store, keyed by a fresh opaque random ID. The current runtime uses an
in-memory store; sessions last 24 hours and are lost when the frontend
restarts. The `MemoryStore` deletes an expired entry when it is read and purges
expired entries before storing a new session. It holds at most 4,096 sessions;
at capacity it evicts the session expiring soonest. `NewMemoryStoreWithClock`
allows an injectable clock for expiry checks; `NewMemoryStore` uses the system
clock. The browser receives only the ID in the `calc_session` cookie:
`Path=/`, `HttpOnly`, `SameSite=Lax` and `Max-Age=86400`. The `Secure` flag is
not set by the current implementation.

The default private HTTP client for discovery, token and userinfo calls has a
10-second timeout. A client supplied through `AuthDeps` is used as provided.

`GET` and `POST /auth/logout` delete the local session and expire the cookie
regardless of whether provider logout is available. If discovery supplies an
`end_session_endpoint`, the frontend redirects there with `client_id`,
`post_logout_redirect_uri` (the request host's `/`, using
`X-Forwarded-Proto`, TLS state, or HTTP to determine the scheme) and
`id_token_hint` when a session ID token is available. Discovery failure or a
missing end-session endpoint falls back to `/`. `GET /auth/discovery` returns
the upstream discovery document.

The authorization code is received in the callback query and exchanged by the
frontend. The login redirect contains no token, client secret or PKCE verifier.
Tokens, the client secret and verifier are not logged or returned in API error
bodies; the ID token is kept server-side except when sent as the
OIDC-mandated `id_token_hint` on the provider logout redirect.

## 5. Data flow

### 5.1 Synchronous request path

```text
Browser ──HTTP──► nginx ──HTTP──► Frontend
Frontend ──gRPC/TLS SubmitCalculation──► Backend
Backend ──validate──► PostgreSQL (INSERT) ──► Redis (XADD)
Backend ──accepted + calculation_id──► Frontend ──202──► Browser
```

1. The browser posts operands and operator to `POST /api/calculate`.
2. nginx forwards the request to the frontend.
3. The frontend calls the unary RPC `SubmitCalculation` over gRPC with TLS.
4. The backend validates the input. Invalid input ends here with `400` and
   creates neither a row nor a queue entry.
5. Valid input is inserted into `calculations`; the store enforces per-owner
   retention in the same transaction. Only then is the job appended to the
   Redis Stream; the history worker also prunes periodically (section 4.3).
6. The backend answers with `accepted` and the `calculation_id`; the frontend
   returns `202` to the browser.

### 5.2 Asynchronous result path

```text
Backend ──XADD job──► JOB_STREAM (Redis)
result-worker ──XREADGROUP──► JOB_STREAM
result-worker ──HTTP/JSON──► Operator service
result-worker ──UPDATE done|error + XADD──► PostgreSQL / RESULT_STREAM
Frontend ──XREAD──► RESULT_STREAM
Browser ──GET /api/results/{id} every 500 ms──► Frontend
```

1. The backend stores the calculation as `pending` and publishes the job
   (`calculation_id`, operator, operands and a JSON `payload`) to the job
   stream (`CALCULATION_STREAM` in the backend, `JOB_STREAM` in the worker;
   both default to `calculations`).
2. The result worker reads the job stream in the consumer group
   (`CONSUMER_GROUP`/`CONSUMER_NAME`) and computes the result over the
   operator service.
3. It updates the row to `done` or `error` and appends the outcome to the
   result stream (`RESULT_STREAM`, default `results`).
4. The frontend reads `RESULT_STREAM` and filters entries by
   `calculation_id` and `status`. A job entry carries no `status` and is not
   a result; the frontend keeps waiting for the matching result entry.
5. The UI polls `GET /api/results/{id}` every 500 ms for at most 5 s.
6. After 5 s the API returns `504` and the UI shows a timeout state.

The status of a calculation moves from `pending` to `done` or `error`; the
decision is recorded in
[ADR-012](adr/ADR-012-async-calculation-split.md). The result worker and the
frontend must read the same result stream: the worker defaults `RESULT_STREAM`
to `results`, the frontend reads `FRONTEND_RESULT_STREAM` first and falls back
to `RESULT_STREAM` (default `results`), so the deployment sets them
consistently.

Backpressure applies at 16 concurrently processed and 128 waiting jobs
(`BACKEND_MAX_CONCURRENT`, `BACKEND_MAX_WAITING`); further requests receive
gRPC `resource_exhausted`, which the frontend maps to HTTP `503`.

## 6. Data model

- **Entities:** `Calculation` with ID, operand A, operand B, operator,
  result, `created_at`, and from M10 `owner_sub`, `owner_name` and `status`.
- **Relationships:** From M10 each calculation belongs to exactly one owner
  identified by the IdP subject. There is no local user table.
- **Persistence:** PostgreSQL is the source of truth. Operands and results
  are stored as exact decimal text. `created_at` is the only timestamp
  source. Redis holds transient stream entries. The frontend reads history
  through a read-only role; the backend owns migrations and writes.

## 7. Interfaces

| Interface | Type | Description |
|-----------|------|-------------|
| WebUI ↔ browser | REST/JSON over HTTP | `/api/calculate`, `/api/results/{id}`, `/api/history`, `/api/session`, `/api/admin/history`, `/api/health` |
| Frontend → Backend | gRPC over TLS | unary `SubmitCalculation` (`internal/grpcapi/calculator.proto`), returns `calculation_id`; runtime-generated certificates in `/run/grpc-tls` (`BACKEND_GRPC_TLS_*`); 64 KiB `MaxRecvMsgSize` |
| Result-worker → operator service | HTTP/JSON | `POST /add`, `/sub`, `/mul`, `/div` since M5 |
| Backend/Frontend → PostgreSQL | SQL | Backend read/write, frontend read-only role |
| Backend/Frontend → Redis | Redis protocol | `XADD`, `XREAD` (with `COUNT`; the frontend uses `BLOCK`, default 5000 ms) |
| Result-worker → Redis | Redis protocol | `XREADGROUP`, `XACK`, `XADD` (result stream) |
| All services → Collector | OTLP | Traces, metrics, logs |
| Frontend → Rauthy (M10) | OIDC | Discovery, authorization code with PKCE S256, token exchange and userinfo; optional RP-initiated logout |

The frontend also exposes these browser-facing routes:

| Method and path | Access and behavior |
|-----------------|---------------------|
| `POST /api/calculate` | Requires a session; ownership is taken from the authenticated identity. |
| `GET /api/results/{id}` | Requires a session. Non-admins can read only results whose `owner_sub` equals their session `sub`; a foreign or empty owner returns `404 NOT_FOUND` before result waiting. Admins can read any result. |
| `GET /api/history` | Requires a session; returns at most the caller's newest 10 rows, including for admins. |
| `GET /api/health` | Open; reports dependency health. |
| `GET /auth/login` | Open; starts OIDC login and redirects to the provider. |
| `GET /auth/callback` | Open; validates the pending login, completes the code exchange and establishes a session. |
| `GET`, `POST /auth/logout` | Open; invalidates the local session and cookie, then redirects to provider logout when available or `/`. |
| `GET /auth/discovery` | Open; returns the provider's discovery document. |
| `GET /api/session` | Requires a session; returns `sub`, `name` and `role`. |
| `GET /api/admin/history` | Requires role `admin`; returns the union of each owner's newest 10 rows, capped at 30, including owner fields (ADR-004). |
| Other registered `/api/*` routes | Require a valid session; missing or invalid sessions return `401 UNAUTHENTICATED`. |

`POST /api/calculate` forwards `owner_sub` and `owner_name` to backend
`SubmitCalculation` from the authenticated session; these ownership fields are
not supplied by the browser request body. `/api/history` remains owner-scoped
for administrators; only `/api/admin/history` returns the cross-owner union.

### Browser WebUI behavior

The static browser assets are `webui/index.html`, `webui/styles.css` and
`webui/app.js`; nginx serves them separately from the Go frontend. The UI
defaults to English and provides a German toggle. It stores the selected
language under the `webui-language` browser-storage key and restores it on
initialization.

On initialization, the UI requests `GET /api/session`. Without a session it
shows the login gate and hides the calculator. With a session it shows the
calculator and personal history from `GET /api/history`; an `admin` session
also loads `GET /api/admin/history`. The sign-in and sign-out links target
`/auth/login` and `/auth/logout`. A calculation submits the operator and
operands to `POST /api/calculate`, then polls `GET /api/results/{id}` every
500 ms, for at most 5 seconds. The browser stops on a result or terminal
response and displays localized validation, error, overload or timeout
feedback.

For browser request correlation, a non-empty `#app[data-trace-id]` takes
precedence and is sent as `X-Trace-Id` on every API request. The checked-in
`webui/index.html` leaves this attribute empty. Without an attribute value,
the UI adopts `X-Trace-Id` from its first API response; if absent, it extracts
the trace ID from that response's W3C `traceparent` header, or generates a new
ID if neither carrier is usable. Subsequent API requests send the adopted ID
as `X-Trace-Id`.

The gRPC server listens on `:8083` (`BACKEND_GRPC_ADDR`) and enforces the
64 KiB request limit through `MaxRecvMsgSize`. Its certificates are generated
at runtime and shared through the `/run/grpc-tls` volume; the frontend dials
`backend:8083` and trusts them via `BACKEND_GRPC_TLS_CA` and
`BACKEND_GRPC_TLS_SERVER_NAME`. The backend health endpoint remains HTTP on
`:8081`, separate from the gRPC listener.

Machine-readable contracts: [specs/rest.yaml](specs/rest.yaml) for the WebUI
REST/JSON API and `internal/grpcapi/calculator.proto` for the gRPC interface
between frontend and backend. The former
[specs/calculator.wsdl](specs/calculator.wsdl) is superseded by ADR-014 and
kept for history.

## 8. Deployment and operations

- **Environments:** local development and a single-host demonstration
  deployment.
- **Deployment:** rootless Podman with Compose. Only the WebUI is published,
  and only on the loopback interface. All other services communicate over
  internal container networks. Images are pinned (PostgreSQL 16, Redis 7,
  OTel Collector, Rauthy 0.38.4, nginx, Go-built service images).
- **WebUI assets:** the static WebUI assets live under `webui/`; nginx serves
  them as a mounted volume (decision Q41).
- **Configuration:** environment variables and local, Git-ignored secret
  files. Documentation shows placeholders such as `<DB_PASSWORD>` and
  `<SESSION_KEY>`, never real values.
- **Observability:** OTLP to the collector, then `otel-tui` for development.
  Traces, metrics and logs share a correlation ID. Details in
  [observability.md](observability.md).

```text
Host (Linux, rootless Podman + Compose)
└── compose project
    ├── webui (nginx)          published on loopback only
    ├── frontend (Go)
    ├── backend (Go)
    ├── operator (Go)          [M5]
    ├── result-worker (Go)     [M5]
    ├── history-worker (Go)    [M5]
    ├── postgres (PostgreSQL 16)
    ├── redis (Redis 7)
    ├── otel-collector
    └── rauthy (Rauthy 0.38.4)  [M10]

otel-tui runs on the host for development.
```

## 9. Cross-cutting concerns

### Security boundaries

| Boundary | Trust transition |
|----------|-------------------|
| Browser → nginx | Untrusted client input enters the system |
| nginx → frontend | Edge to application; session checks begin here (M10) |
| frontend → backend | gRPC over TLS with runtime-generated certificates; the protobuf request is untrusted input bounded to 64 KiB |
| backend → PostgreSQL/Redis | Data boundary with service credentials |
| result-worker → operator service | Arithmetic boundary with validated operands only |
| frontend → Rauthy (M10) | OIDC redirect and token-exchange boundary; tokens and secrets are not logged or exposed in error bodies |
| all services → collector | Telemetry boundary; no secrets in span or log attributes |

Each boundary and its threats are documented in
[threat-model.md](threat-model.md).

- **Error handling:** Stable JSON error codes, strict protobuf decoding and
  bounded messages, explicit timeout states, and no partial state on invalid
  input.
- **Configuration:** No secrets in the repository; pinned dependencies;
  configuration is documented per service.

### Error mapping between gRPC and REST

The frontend translates backend gRPC status codes into the REST error model
([SPECS.md](SPECS.md) §7.5):

| Backend status | REST response |
|----------------|---------------|
| `invalid_argument` (invalid operands, division by zero, malformed request) | `400` `INVALID_OPERAND`, the status message as `detail` |
| `resource_exhausted` (overload) | `503` `OVERLOADED`, the status message as `detail` |
| `internal` or another status | `503` `UNAVAILABLE` |
| Connection error or undecodable answer | `503` `UNAVAILABLE` |

### Database driver

Both services connect with `pgx/v5` through its `database/sql` adapter
(`github.com/jackc/pgx/v5/stdlib`, driver name `pgx`), so the `store` package
depends only on the standard `database/sql` interfaces.

## 10. Architecture decisions

Architecture decisions are recorded as ADRs:
[docs/adr/README.md](adr/README.md). Product decisions live in
[docs/pdr/README.md](pdr/README.md).

## 11. Open questions

- [x] Q1–Q38 were answered by the human on 2026-12-20. New questions receive
  a sequential `Q` ID and a backlog task assigned to the human.

## 12. References

- [docs/index.md](index.md) — documentation index
- [docs/PROJECT.md](PROJECT.md) — project overview
- [docs/SPECS.md](SPECS.md) — specification
- [docs/abnahme.md](abnahme.md) — acceptance catalog
- [docs/threat-model.md](threat-model.md) — threat model
- [docs/observability.md](observability.md) — observability
- [docs/adr/README.md](adr/README.md) — architecture decision records
- [docs/pdr/README.md](pdr/README.md) — product decision records
