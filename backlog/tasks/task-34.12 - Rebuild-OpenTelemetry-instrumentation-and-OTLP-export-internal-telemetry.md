---
id: TASK-34.12
title: Rebuild OpenTelemetry instrumentation and OTLP export internal/telemetry
status: To Do
assignee:
  - smith
created_date: '2026-12-28T19:54:26Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.8
  - TASK-34.9
references:
  - docs/observability.md
  - docs/SPECS.md#4-functional-requirements
  - docs/adr/ADR-008-opentelemetry-otel-tui.md
  - docs/architecture.md
parent_task_id: TASK-34
type: feature
ordinal: 122000
workflow_history:
  - at: '2026-12-28T19:54:26Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 12: recreate internal/telemetry and wire OpenTelemetry traces metrics and structured logs through all Go services per FR-034 NFR-005 ADR-008 and docs/observability.md. TDD: prover writes red telemetry tests first; smith implements telemetry library and service integration.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 internal/telemetry configures OTLP traces metrics and logs from OTEL_EXPORTER_OTLP_ENDPOINT for all Go services with an empty endpoint keeping telemetry in-process an invalid endpoint failing startup and graceful shutdown flushing
- [ ] #2 HTTP middleware and gRPC interceptors extract and inject W3C traceparent; frontend backend operator store stream worker and result-worker spans form one connected trace per calculation and structured logs carry trace_id span_id and component without secrets
- [ ] #3 Metrics record calculations.total by status and http.server.duration histograms for p50/p95/p99 and dependency health status; telemetry middleware passes responses and error codes through unchanged; correlation ID and trace ID are exposed via response headers for the WebUI data-trace-id
- [ ] #4 Tests cover setup validation root and child trace propagation gRPC metadata propagation metrics recording log attributes and shutdown without external collector; go test ./... -race passes; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.12-telemetry Branch M13/task-34.12-telemetry from main. 2. prover: red telemetry tests. 3. smith: internal/telemetry plus cmd/internal wiring. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
