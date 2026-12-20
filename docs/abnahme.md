# Acceptance Catalog

[README](../README.md) → [docs/index.md](index.md) → **abnahme.md**

This catalog defines the acceptance criteria for the Verteilter
Taschenrechner project. Each criterion names what is checked and how the
evidence is produced. The [test concept](testing.md) governs test selection
and evidence, and the [threat model](threat-model.md) covers the security
view of every architecture component.

Project values used below:

| Parameter | Value |
|-----------|-------|
| Operations | Addition, subtraction, multiplication, division |
| Runs per operation | 4 |
| Input range | Signed integers from −100 to 100, excluding 0 |
| Entry point | WebUI root served by nginx on the loopback port |
| Component chain | Playwright → nginx → browser JS → frontend → backend → operator service → PostgreSQL/Redis |
| External systems | Rauthy (M10 acceptance only) |
| Web UI | WebUI |
| Trace carrier | `data-trace-id` attribute on the application root element |
| Health endpoints | `/api/health`, aggregating frontend, backend, PostgreSQL and Redis |
| Infrastructure | nginx, PostgreSQL, Redis, OTel Collector |
| Human acceptance scenario | Full stack via rootless Podman + Compose with several calculations, including a negative result and a truncating division |
| Human check | Trace ID and its connected spans in `otel-tui` |
| Project-specific documentation | PDR-001, SPECS.md decisions Q1–Q38 |

## AB1 – Functional end-to-end runs

- **AB1.1** For each operation of the domain there is a run through
  Playwright. Inputs are drawn randomly from the range above and the seed is
  documented.
- **AB1.2** Per run: open the WebUI entry point, trigger the operation, show
  the result, check the history.
- **AB1.3** The expected result is computed independently and compared with
  the actual result.
- **AB1.4** Evidence per run: inputs, expected/actual, TraceID.
- **Proof type:** automated Robot Framework + Browser Library test report
  under `tests/acceptance/`.

## AB2 – Trace and context propagation

- **AB2.1** Exactly one trace per complete run across the component chain,
  including external systems where involved (Rauthy in M10).
- **AB2.2** The TraceID is embedded in the HTML response as `data-trace-id`
  and adopted by the browser JS for all requests.
- **AB2.3** Every request of the WebUI runs under this TraceID.
- **AB2.4** A new business transaction starts a new TraceID per session or
  tab; afterwards no request carries the old ID.
- **AB2.5** The trace is complete: all spans are connected, with no orphans
  and no break between components.
- **Proof type:** exported trace plus a written comparison of span IDs.

## AB3 – Observability

- **AB3.1** Traces, metrics and logs are captured and transported via OTLP.
- **AB3.2** Business metrics: usage per operation and duration including
  p50/p95/p99.
- **AB3.3** Health metrics: the health endpoints of the services plus
  comparable endpoints of the database and message queue.
- **AB3.4** Performance metrics of the infrastructure components (nginx,
  PostgreSQL, Redis, OTel Collector).
- **AB3.5** Logs and metrics are correlated with the trace via the TraceID.
- **Proof type:** dashboard or `otel-tui` screenshots and metric queries.

## AB4 – Documentation complete

- **AB4.1** Each of the following positions exists, is current and is linked
  from [docs/index.md](index.md):
  - goal: [PROJECT.md](PROJECT.md)
  - plan: [task-management.md](task-management.md)
  - concept: [SPECS.md](SPECS.md)
  - ADR and PDR: [adr/README.md](adr/README.md), [pdr/README.md](pdr/README.md), [PDR-001](pdr/PDR-001-integer-calculator.md)
  - architecture including drawings: [architecture.md](architecture.md)
  - process description: [workflow.md](workflow.md)
  - component description: [architecture.md](architecture.md)
  - data flow diagram: [architecture.md](architecture.md)
  - security architecture: [security.md](security.md)
  - threat model for all architecture components: [threat-model.md](threat-model.md)
- **AB4.2** Each position names the project-specific additions: PDR-001 and
  the decisions Q1–Q38 in SPECS.md.
- **AB4.3** The threat model covers every component from
  [architecture.md](architecture.md).
- **Proof type:** documentation review with link check (lychee).

## AB5 – No open points

- **AB5.1** There are no open findings, check points or conditions in reviews
  and the backlog.
- **AB5.2** Delimitation:

  | Count | Cases |
  | --- | --- |
  | Counts as open | open finding (`F`) from a review; open condition (`A`) from a vote; unchecked acceptance criteria of a task; task `Blocked` or with an open question; `TODO`/`FIXME` in production code without a linked task; failed check (red tests, lint error) |
  | Does not count as open | non-blocking linter hint (warning/style) that is documented; deliberately accepted exception with reason and reference; idea/nice-to-have without finding status |

- **AB5.3** A point is closed when it is fixed or explicitly documented as
  accepted (who, why, reference). Silent exceptions do not count.
- **Proof type:** backlog query and review report.

## AB6 – Council evaluation and approval

- **AB6.1** Judge, Paladin, Skeptic and `governance` (documenter,
  chronicler) evaluate AB4; the approval is documented as a vote.
- **Proof type:** gate vote in the task.

## AB7 – Human acceptance test

- **AB7.1** A human performs the acceptance scenario personally: start the
  stack with rootless Podman and Compose and calculate examples including a
  negative result and `-7/2 = -3`.
- **AB7.2** The human checks the TraceID and its connected spans in
  `otel-tui`.
- **AB7.3** The result (passed / findings) is documented.
- **Proof type:** signed acceptance note in the milestone task.

## FR Matrix

Which acceptance step covers which requirement. `AB5` applies to the whole
result and is therefore not repeated per requirement.

| Acceptance | Functional requirements | Non-functional requirements | Proof type |
|------------|-------------------------|-----------------------------|------------|
| AB1 | FR-001–FR-016, FR-018, FR-019–FR-029, FR-031, FR-035, FR-036 | NFR-001–NFR-004, NFR-008–NFR-011 | Automated E2E + API/integration tests |
| AB2 | FR-009, FR-011, FR-017, FR-034 | NFR-005 | Trace export and span comparison |
| AB3 | FR-015, FR-034 | NFR-005 | Metrics, logs and `otel-tui` |
| AB4 | FR-020, FR-036 | NFR-008 | Documentation review and link check |
| AB5 | all | all | Backlog and review report |
| AB6 | AB4 scope | AB4 scope | Gate vote |
| AB7 | FR-001–FR-009, FR-013–FR-016, FR-026–FR-028, FR-030–FR-034 | NFR-001, NFR-003–NFR-007, NFR-009, NFR-010 | Human walkthrough |

Every requirement `FR-001` to `FR-036` appears in at least one acceptance
row.
