# Observability concept

[README](../README.md) → [docs/index.md](index.md) → **observability.md**

## 1. Purpose and scope

This document bindingly defines how a project makes runtime behavior
observable and uses telemetry for operations, debugging and tests. It
complements the [documentation index](index.md). The concrete selection of
signals, export path, backend and owners is recorded in the
[architecture documentation](architecture.md).

## 2. The three signals

### Traces

Traces answer which steps a flow went through, how they are connected and
where time or errors occurred. Traces are mandatory when a relevant flow
crosses several components or external interfaces and cannot be investigated
reliably without the flow context.

### Metrics

Metrics answer how quantities, rates and durations develop over time.
Examples are error frequency and response time. They are mandatory when a
project must assess availability, capacity or agreed service objectives, or
react promptly to relevant deviations.

### Logs

Logs answer which concrete event or error occurred and which permitted context
information is relevant for it. Structured logs are mandatory for components
with runtime behavior that operations or debugging must understand.

The project decision may add signals or restrict them with reasons. Mandatory
signals and responsibilities must be recorded traceably; the signal types do
not replace each other.

## 3. Instrumentation obligation

New components with an external interface are instrumented from project start.
Instrumentation must make the signals and error states relevant to the
respective flow recognizable without exposing confidential content.

No signal remains without a named responsible role or person. Responsibility
for generation, export, maintenance and reaction is recorded in the
architecture documentation or in operational documentation linked from it.

## 4. Standard and export path

OpenTelemetry is the standard for generating and exporting telemetry; OTLP is
the intended export path. A collector serves as a decoupling point between
instrumented components and downstream systems. It allows export targets and
processing to be configured independently of the application.

Backends are optional and decided per project. Examples are a trace search
system, a metrics platform or a log search service. **No specific backend is
mandatory.** Chosen signals, export path, backend and owners are entered in
`docs/architecture.md`.

## 5. Structured logs

Every structured log entry contains at least:

- timestamp,
- level,
- component,
- correlation ID.

Secrets and personal data must not be written to logs. Error context is
limited to the approved information required for diagnosis and operations. If
a value could be confidential, it is not logged.

## 6. Correlation

Trace ID and correlation ID connect events across components. Logs contain the
associated trace ID if a trace exists. Metrics are also made correlatable with
the flow, for example via a trace context or metric exemplars. Trace IDs should
not be used as a high-cardinality metric dimension for this.

Correlation must make it possible to assign an error in logs and metrics to a
flow without transmitting unnecessary or personal data.

## 7. Observability-driven testing

Observability-driven testing treats generated telemetry as a check quantity.
Such tests only make sense once the instrumentation to be checked and the
collector are set up.

### Metrics and logs as test output

A test executes a defined flow, reads the metrics and logs exported for it and
checks professionally relevant expectations. Example: a test triggers an
invalid request and checks that the expected error metric increased and that a
structured log entry with a matching component and correlation ID exists.

### Trace-based testing

A test executes a flow and checks the generated trace for expected spans,
status and connection. Example: a test runs a request through two components
and checks that the trace contains both spans, that they are assigned to the
same flow ID, and that an intentionally triggered error is visible as an error
status.

### End-to-end tests via OTel

An E2E test can additionally check the generated telemetry in addition to the
test output. The flow: a Playwright script is invoked via Bash, drives the
WebUI (nginx) and generates telemetry in the process, which is queried and
evaluated via the otel MCP. This makes the path from the call through
Playwright and the WebUI to the instrumentation traceable.

Useful tools:

- [playwright-opentelemetry](https://github.com/endformdev/playwright-opentelemetry)
- [opentelemetry-shell](https://github.com/krzko/opentelemetry-shell)

Both examples are tool-neutral. A project defines how test runs isolate,
retrieve and clean up telemetry after the test.

## 8. Local debug and test stack

For local debugging or telemetry tests, a project can run a local collector
and optionally a backend. The collector receives telemetry via the intended
export path and forwards it to a local backend or a controlled test receiver.
The backend remains optional.

The project documents starting, configuring, accessing and stopping this stack
with its chosen tools. Podman or Docker can serve as the runtime but are not a
prerequisite. The guide uses placeholders such as `{{collector-start}}` and
`{{backend-start-optional}}` until the project defines concrete commands.

## 9. SLOs and alerts

A project should define service objectives (SLOs) as soon as availability,
latency or reliability must be assessed bindingly for users or operations. An
SLO names the measured quantity, target, observation period and
responsibility.

Every alert names a responsible reaction and the next action step. An alert
without a named reaction is worthless and should not count as operational
safeguarding.

## 10. Evidence in the gates

Before a merge, it is evidenced that:

- new components with an external interface are instrumented according to
  Section 3,
- logs contain no secrets or personal data,
- telemetry is evaluated in tests if the task requires it,
- the checks required for the task were successful.

The evidence contains the commands executed, exit codes and relevant output or
a permanent reference to the result. The general gate evidence is in
[Project start](project-start.md#6-task-completion-and-evidence); test
conventions and test evidence are described in the
[test concept](testing.md).

## 11. Project application: Verteilter Taschenrechner

This section applies the concept to this project. Architecture and deployment
context: [architecture.md](architecture.md). Decisions: ADR-006 (deployment),
ADR-008 (OpenTelemetry with `otel-tui`).

### 11.1 Trace chain of a calculation

The intended chain is nginx → frontend → backend → PostgreSQL/Redis. The
following is the state that the source files prove today.

| Hop | Span source | State |
| --- | --- | --- |
| Browser → nginx | none | nginx is a proxy only and carries no OpenTelemetry instrumentation |
| nginx → frontend (`/api/`) | `telemetry.Middleware` in `cmd/frontend` | span per HTTP request |
| frontend → backend (gRPC) | none | the gRPC server has no interceptor and creates no span |
| frontend → backend (health HTTP) | `telemetry.Middleware` in `cmd/backend` | span per HTTP request on the remaining HTTP paths |
| backend → PostgreSQL | none | the database client is not instrumented |
| backend → Redis | none | the queue client is not instrumented |
| frontend → Redis | none | the queue client is not instrumented |
| result-worker → operator | none | the HTTP client is not instrumented |

Each middleware span is a server span named `<method> <path>`, for example
`POST /api/calculate` or `GET /api/health`. It records
`http.request.method`, `url.path` and `http.response.status_code`; a response
status of 500 or higher sets the span status to error. The handler response,
including error codes, is passed through unchanged.

### 11.2 W3C `traceparent` propagation

`telemetry.Middleware` extracts an incoming W3C trace context from the request
headers through the global text map propagator and starts the server span as a
child of it. Without an incoming `traceparent` header the span starts a new
root trace. Unit tests in `internal/telemetry/middleware_test.go` prove both
cases with `propagation.TraceContext{}` installed.

Two gaps remain in the running services:

- No span is created for the nginx hop, and the PostgreSQL and Redis clients
  are not instrumented.
- The frontend injects `traceparent` into the outgoing gRPC metadata, but the
  backend gRPC server has no interceptor that extracts it, so the gRPC
  `SubmitCalculation` call is not connected to the frontend span.

`telemetry.Setup` installs `propagation.TraceContext{}` as the global
propagator, and `internal/frontend` injects `traceparent` into the outgoing
gRPC request; extraction on the backend side still has to be added.

### 11.3 Log correlation with `LogAttrs`

`telemetry.LogAttrs(ctx)` returns the slog attributes `trace_id` and `span_id`
for the span in the context, and `nil` when no valid span exists. A service log
line written with `logger.InfoContext(ctx, "…", telemetry.LogAttrs(ctx)...)`
can therefore be matched to its trace. The helper is unit-tested, but no
service calls it yet, so current logs carry no trace ID.

### 11.4 OTLP endpoint

`OTEL_EXPORTER_OTLP_ENDPOINT` is read at startup by frontend and backend and
passed to `telemetry.Setup` and `telemetry.SetupMetrics`:

- **Empty:** no exporter is installed. Spans are still recorded in-process by
  the SDK and are discarded at shutdown; nothing leaves the process.
- **`host:port`:** the OTLP/HTTP exporter uses this address in plaintext, for
  example `otel-collector:4318`.
- **Full URL:** the URL is used as given, for example
  `http://otel-collector:4318`.

An invalid value stops startup with a configuration error instead of silently
falling back to no export. In `podman-compose.yml` all Go services receive
`http://otel-collector:4318`; frontend and backend read the variable at
startup.

### 11.5 Collector pipeline

`services/otel/collector.yaml` defines:

- an OTLP receiver with gRPC on 4317 and HTTP on 4318,
- the `batch` processor,
- the `debug` exporter with `verbosity: detailed` for the traces, metrics and
  logs pipelines.

The collector ports are not published on the host in `podman-compose.yml`.
Start the collector with the stack (`podman-compose up -d`) or alone
(`podman-compose up -d otel-collector`).

### 11.6 Viewing traces in otel-tui

`otel-tui` runs on the host and listens for OTLP on gRPC 4317 and HTTP 4318.
Install it as described in its README and start it in a terminal:

```bash
otel-tui
```

To feed it, the collector must export OTLP to the host instead of (or in
addition to) the debug exporter. The collector configuration contains the
intended exporter as a comment:

```yaml
exporters:
  otlphttp:
    endpoint: http://host.containers.internal:4318
```

With the committed configuration only the debug exporter is active, so traces
appear in the collector log and not yet in `otel-tui`.

### 11.7 Finding a trace ID and correlating it with a calculation

The debug exporter prints one block per span with a trace ID. Find the
collector container and search its log:

```bash
podman ps --format '{{.Names}}' | grep otel
podman logs <collector-container> 2>&1 | grep -i 'trace id'
```

To correlate a trace with one calculation, perform a single calculation, then
filter by the request span name and its timestamp:

```bash
podman logs <collector-container> 2>&1 | grep -i -E 'trace id|POST /api/calculate'
```

The WebUI reads a non-empty `data-trace-id` attribute on `#app` as its initial
trace ID. The checked-in `webui/index.html` has this attribute empty. If it is
empty, the browser adopts `X-Trace-Id` from the first API response, falling
back to the trace ID parsed from that response's W3C `traceparent` header; if
neither is usable, it generates a new ID. It sends the adopted ID as
`X-Trace-Id` on subsequent API requests. With a populated `data-trace-id`, the
ID is sent on all API requests, including the initial session request.

This browser-side adoption and header sending correlate requests only when
the receiving services use the supplied trace context. The current trace-chain
gaps described in section 11.2 still apply; browser adoption does not itself
create missing spans or connect the gRPC hop.

### 11.8 Acceptance checklist for US-010

US-010 in [SPECS.md](SPECS.md) has three acceptance criteria.

| Criterion | Check | State |
| --- | --- | --- |
| One trace with connected spans from nginx to database and queue | manual, trace inspection | partial: frontend and backend spans are connected via `traceparent`; nginx, PostgreSQL and Redis are not instrumented |
| Logs and metrics reference the trace ID | automated unit test for `LogAttrs`, manual check of service logs and metrics | partial: metrics exist (11.9), the `LogAttrs` helper is tested but not called in services |
| The trace is visible in `otel-tui` | manual, see 11.6 | open: the collector exports to the debug exporter only |

### 11.9 Metrics

`telemetry.SetupMetrics` installs a meter provider in frontend and backend and
defines two instruments (`internal/telemetry/metrics.go`):

| Instrument | Type | Attributes | Recorded by |
| --- | --- | --- | --- |
| `calculations.total` | counter | `status` (`done`, `error`) | result-worker after each job |
| `http.server.duration` | histogram (seconds) | `method`, `route` | `telemetry.Middleware` per HTTP request |

An empty `OTEL_EXPORTER_OTLP_ENDPOINT` keeps the metrics in-process with a
manual reader; a non-empty endpoint exports them over OTLP/HTTP to the
collector. The result-worker calls `telemetry.RecordCalculation`, but does not
call `SetupMetrics` itself, so the call is a no-op until a meter provider is
configured in that process.

Automated checks available today (run in the repository root):

```bash
go test ./internal/telemetry/...
```

They cover in-process recording with an empty endpoint, idempotent shutdown,
the `service.name` resource attribute, rejection of an invalid endpoint,
`traceparent` continuation and root-trace fallback, `LogAttrs`, and status
pass-through of the middleware. End-to-end visibility in `otel-tui` remains a
manual check.
