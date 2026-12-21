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
  with durable state before queueing, a hand-written SOAP contract between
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
| Frontend | REST/JSON API, session handling (M10), SOAP client, stream consumer, history via read-only role | Go 1.27.5 |
| Backend | SOAP server, input validation, persistence, queue producer, dispatch to operators | Go 1.27.5 |
| Operator service | HTTP/JSON arithmetic endpoints `/add`, `/sub`, `/mul`, `/div`, `/health`; pure calculation | Go 1.27.5, `math/big` |
| Result worker | Consumes the calculation stream; logs entries today (the async compute split is a later step) | Go 1.27.5 |
| History worker | Prunes stored history on an interval (`HISTORY_KEEP`, `HISTORY_INTERVAL`) | Go 1.27.5 |
| PostgreSQL | Durable calculations, owner metadata, retention | PostgreSQL 16 |
| Redis | Work stream and result stream, backpressure signals | Redis 7 |
| OTel Collector | Receive OTLP, export to the local backend | OTel Collector, pinned image |
| Rauthy | OIDC login, roles `admin`/`user` | Rauthy 0.38.4 (M10) |
| `otel-tui` | Developer trace viewer on the host | host tool |

The backend keeps a dispatch seam so that M1 can run without a separate
operator service; from M5 the seam calls the operator service over
HTTP/JSON.

### 4.1 M5 service layout

In M5 the runtime is split into separate services, each with its own
healthcheck and, where applicable, its own stream access. The decision and
its consequences are recorded in
[ADR-011](adr/ADR-011-operator-service-split.md).

```text
             HTTP                      REST API / SOAP client
Browser ──────────► nginx ──────────► frontend ──SOAP 1.1──► backend
                                                              │
                              ┌───────────────┬───────────────┘
                              │ HTTP/JSON     │ SQL + XADD
                              ▼               ▼
                           operator     PostgreSQL / Redis
                           (calc)         │           │
                                          │           │
                                history-worker    result-worker
                                (retention)       (stream consumer)
```

- **operator** (`cmd/operator`, `internal/operator`): one HTTP/JSON service
  with `POST /add`, `/sub`, `/mul`, `/div` and `GET /health`, listening on
  `OPERATOR_ADDR` (default `:8082`). It evaluates through `calc.Evaluate`
  and answers `{"result": "…"}` or an error `{"code": …, "detail": …}`
  (`DIVISION_BY_ZERO`, `INVALID_OPERAND`, `INVALID_REQUEST`); the request
  body is limited to 64 KiB.
- **result-worker** (`cmd/result-worker`, `internal/worker`): consumes the
  calculation stream (`CALCULATION_STREAM`, default `calculations`) from
  `REDIS_ADDR` and logs each entry with shortened fields.
- **history-worker** (`cmd/history-worker`): prunes history on an interval
  through `worker.RetentionLoop` and `store.Postgres.Prune`; it requires
  `PG_DSN` (section 4.3).

### 4.2 Dispatch seam

The backend calls the operator service through the `backend.Dispatcher`
interface (`Calculate(ctx, operator, left, right) (string, error)`), which
replaces the local `calc.Evaluate` when configured:

- `internal/operator.Client` posts `{"left": …, "right": …}` to the matching
  endpoint and reads `{"result": …}`. It bounds the response to 64 KiB.
- A 4xx answer becomes a `RemoteError` carrying `code` and `detail`; an
  unreachable service, a read error or a 5xx answer wraps
  `operator.ErrUnavailable`.
- `cmd/backend` wires an adapter that maps `operator.ErrUnavailable` to
  `backend.ErrOperatorUnavailable`. The handler answers that with the SOAP
  fault code `Server.UNAVAILABLE`; any other dispatcher error becomes a
  `Server` fault. Without a dispatcher the handler falls back to local
  `calc.Evaluate` and reports invalid input as a `Client` fault.
- The frontend maps a server fault to `503 UNAVAILABLE` (section 9).

### 4.3 Retention

Retention keeps the newest rows globally: `store.Postgres.Prune` deletes
every calculation except the newest `keep` rows ordered by `created_at`
descending. From M10 retention is applied per owner. The history worker is
configured through environment variables:

| Variable | Default | Meaning |
|----------|---------|---------|
| `PG_DSN` | required | PostgreSQL connection string |
| `HISTORY_KEEP` | `10` | Rows kept per prune |
| `HISTORY_INTERVAL` | `1m` | Pause between two prunes |

A prune error is logged and does not stop the loop; a non-positive `keep` is
rejected.

## 5. Data flow

### 5.1 Synchronous request path

```text
Browser ──HTTP──► nginx ──HTTP──► Frontend
Frontend ──SOAP 1.1 SubmitCalculation──► Backend
Backend ──validate──► PostgreSQL (INSERT) ──► Redis (XADD)
Backend ──accepted + calculation_id──► Frontend ──202──► Browser
```

1. The browser posts operands and operator to `POST /api/calculate`.
2. nginx forwards the request to the frontend.
3. The frontend calls `SubmitCalculation` over SOAP 1.1.
4. The backend validates the input. Invalid input ends here with `400` and
   creates neither a row nor a queue entry.
5. Valid input is inserted into `calculations` and only then is the job
   appended to the Redis Stream. Retention is not part of the insert; the
   history worker prunes on its interval (section 4.3).
6. The backend answers with `accepted` and the `calculation_id`; the frontend
   returns `202` to the browser.

### 5.2 Asynchronous result path

```text
Operator service ──HTTP/JSON result──► Backend ──XADD result stream──► Redis
Frontend ──XREAD BLOCK 5000──► Redis
Browser ──GET /api/results/{id} every 500 ms──► Frontend
```

1. An operator service (or the dispatch seam before M5) consumes a job and
   computes the result.
2. The backend stores the result and appends it to the result stream.
3. The frontend reads the stream with `XREAD BLOCK 5000`.
4. The UI polls `GET /api/results/{id}` every 500 ms for at most 5 s.
5. After 5 s the API returns `504` and the UI shows a timeout state.

Backpressure applies at 16 concurrently processed and 128 waiting jobs;
further requests receive `503`.

**Note:** Today the backend calculates synchronously through the operator
service, persists the result and publishes it to the stream the frontend
reads. The asynchronous compute split — the backend queues a job instead of
calculating it — is a later milestone step; the result worker consumes the
calculation stream but only logs entries for now.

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
| WebUI ↔ browser | REST/JSON over HTTP | `/api/calculate`, `/api/results/{id}`, `/api/history`, `/api/health` |
| Frontend → Backend | SOAP 1.1 over HTTP | `SubmitCalculation`, namespace `urn:verteilter-taschenrechner:soap:v1`, WSDL contract, 64 KiB limit |
| Backend → operator service | HTTP/JSON | `POST /add`, `/sub`, `/mul`, `/div` from M5 |
| Backend/Frontend → PostgreSQL | SQL | Backend read/write, frontend read-only role |
| Backend/Frontend → Redis | Redis protocol | `XADD`, `XREAD BLOCK 5000` |
| All services → Collector | OTLP | Traces, metrics, logs |
| Frontend → Rauthy (M10) | OIDC | Authorization code with PKCE S256 |

The SOAP endpoint rejects DOCTYPE declarations and external entities, which
prevents XXE processing.

Machine-readable contracts: [specs/rest.yaml](specs/rest.yaml) for the WebUI
REST/JSON API and [specs/calculator.wsdl](specs/calculator.wsdl) for the SOAP
1.1 interface between frontend and backend.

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
| frontend → backend | SOAP contract; XML parser treats the payload as hostile |
| backend → PostgreSQL/Redis | Data boundary with service credentials |
| backend → operator service | Arithmetic boundary with validated operands only |
| frontend → Rauthy (M10) | Redirect boundary for OIDC; tokens are not logged |
| all services → collector | Telemetry boundary; no secrets in span or log attributes |

Each boundary and its threats are documented in
[threat-model.md](threat-model.md).

- **Error handling:** Stable JSON error codes, fail-closed XML parsing,
  explicit timeout states, and no partial state on invalid input.
- **Configuration:** No secrets in the repository; pinned dependencies;
  configuration is documented per service.

### Error mapping between SOAP and REST

The frontend translates backend answers into the REST error model
([SPECS.md](SPECS.md) §7.5):

| Backend answer | REST response |
|----------------|---------------|
| SOAP fault with a client fault code (`…Client`) | `400` `INVALID_OPERAND`, the fault message as `detail` |
| SOAP fault with a server fault code | `503` `UNAVAILABLE` |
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
