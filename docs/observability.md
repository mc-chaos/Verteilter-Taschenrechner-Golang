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

The current implementation is in `internal/telemetry`; service setup is in
`cmd/<service>/telemetry.go`. Architecture and service boundaries are described
in [architecture.md](architecture.md). The OpenTelemetry choice is recorded in
[ADR-008](adr/ADR-008-opentelemetry-otel-tui.md).

### 11.1 Setup and export

All five Go binaries (`frontend`, `backend`, `operator`, `result-worker` and
`history-worker`) read `OTEL_EXPORTER_OTLP_ENDPOINT` at startup and install
trace and metric providers with their own `service.name`. Setup also installs a
JSON `slog` logger with a `component` attribute. The endpoint behavior is:

| Value | Behavior |
| --- | --- |
| Empty | No exporters are installed; telemetry is not exported from the process. |
| `host:port` | Traces and metrics are exported over plaintext OTLP/HTTP. |
| Full `http://` or `https://` URL | The supplied URL is used for OTLP/HTTP export. |
| Any other value | Service startup fails with a telemetry configuration error. |

The endpoint is validated before exporter setup. The returned shutdown
functions flush pending traces and metrics and are idempotent. Applications
call them during process shutdown. With an empty endpoint, production setup
does not configure a metric reader or exporter; in-memory readers are test
seams, not a runtime metrics endpoint.

### 11.2 Trace propagation and instrumentation

The global propagator uses W3C Trace Context. HTTP middleware extracts an
incoming `traceparent`, starts a server span named `<method> <path>`, records
method, path, response status and request duration, and returns `X-Trace-Id`
and `traceparent` headers for a valid span. It preserves the handler's response
and error body. A status of 500 or higher marks the span as an error.

The frontend gRPC client creates a client span and injects `traceparent` into
gRPC metadata; the backend gRPC server extracts it and creates a server span.
The backend adds child spans for persistence (`store.save`) and queue
publication (`stream.publish`), then carries the trace context in the job
payload. The result worker extracts that context and adds a job span, with
child spans for result persistence and publication. The result worker's
operator HTTP client injects `traceparent`; the operator handler extracts that
context and creates a server span through `telemetry.Middleware`. The frontend
HTTP router, backend health handler and operator HTTP handler all use this
middleware. PostgreSQL and Redis clients have no independent instrumentation
spans; calls are represented by the enclosing backend or worker spans.

Browser-side trace ID adoption is described in the
[README](../README.md#login-and-roles) and implemented by the WebUI.

### 11.3 Logs and metrics

`telemetry.LogAttrs(ctx)` returns `trace_id` and `span_id` for a valid span and
no attributes otherwise. Middleware emits a structured `http request` log for
valid spans. Worker job outcome logs include trace and span IDs, calculation
ID, and terminal status. The logger adds the service `component` field. The
helper itself only adds trace and span identifiers; it does not attach request
or credential contents.

| Instrument | Type | Attributes | Recorded by |
| --- | --- | --- | --- |
| `calculations.total` | Counter | `status` (`done` or `error`) | Result worker for terminal calculation outcomes |
| `http.server.duration` | Histogram in seconds | `method`, `route` | HTTP middleware per request |
| `dependency.health.status` | Gauge (1 healthy, 0 unavailable) | `dependency` | Frontend and backend health probes |

The HTTP duration histogram uses explicit bucket bounds from 5 ms to 10 s,
which support bucket-based percentile estimates. Metric export requires a
non-empty endpoint. The in-memory manual reader is used by tests.

### 11.4 Verification boundary

Unit and wiring tests exercise setup validation, empty-endpoint behavior,
shutdown, HTTP and gRPC propagation, metric recording, and correlated log
attributes without requiring an external collector. The current source does
not define a collector deployment or an `otel-tui` viewing procedure in this
rebuild; those operational steps are not specified here.
