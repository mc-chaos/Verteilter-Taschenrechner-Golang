# ADR-008: OpenTelemetry from the Start, Displayed with otel-tui

## Date and author

- **Date:** 2026-12-20
- **Author:** mc-chaos

## Task ID

`TASK-1.3`

## Status

`accepted`

## Context

The project is meant to be observable as a reference: every request should be
traceable end to end, and logs and metrics should correlate with traces. A
decision is needed on the telemetry standard, the collection point and how
developers inspect the data locally.

## Decision

Services emit OpenTelemetry traces, metrics and structured logs via OTLP from
the first milestone. An OTel Collector runs in a container and receives the
telemetry. Developers inspect it with `otel-tui` on the host. A correlation ID
ties a request's spans, logs and metrics together.

The rationale: OTel/OTLP is vendor-neutral and instrumentation can start early
without rework, while `otel-tui` gives a lightweight terminal viewer that suits a
single-host setup.

## Consequences

- Positive: one connected trace per request, correlated logs and metrics, and
  no lock-in to a specific backend.
- Negative: instrumentation and collector configuration add early effort, and
  span attributes must be kept free of secrets.
- Risks: sensitive data in telemetry. This is mitigated by never putting
  secrets in span or log attributes.

## Alternatives

- A Grafana stack (Prometheus, Loki, Tempo, Grafana) — rejected because its
  resource footprint is heavy for a single-host demonstration.
- Logs only — rejected because it cannot provide traces or correlation between
  the three signals.

## References

- [SPECS.md](../SPECS.md) — FR-034, NFR-005
- [observability.md](../observability.md) — telemetry details
- [architecture.md](../architecture.md) — cross-cutting concerns
