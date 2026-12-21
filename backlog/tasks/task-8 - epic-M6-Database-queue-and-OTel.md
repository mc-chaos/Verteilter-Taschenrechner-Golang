---
id: TASK-8
title: '[epic] M6 Database, queue and OTel'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
updated_date: '2026-12-21 01:26'
labels: []
milestone: m-6
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/SPECS.md#7-interfaces-and-data
type: task
ordinal: 39000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Make persistence, queueing and observability production-shaped for the single-host stack.
Scope: PostgreSQL schema/migrations (FR-024/026/028/031), Redis Streams XADD/XREAD (FR-011/017), persist-before-enqueue, retention per owner, OTel collector/OTLP export (FR-034 NFR-005). Ref: docs/SPECS.md#7, docs/architecture.md, docs/observability.md.
Exit: integration tests prove persist-before-queue and restart durability; traces/metrics/logs visible in collector/otel-tui.
Waves: DB/schema, Redis stream/consumer, and OTel wiring are independent after message/ID contracts are fixed.

M6 wave plan (TASK-8.1..8.6):
- Wave 1 (parallel): TASK-8.1 [db] Migrations tooling + TASK-8.2 [queue] Redis consumer groups.
- Wave 2 (after Wave 1): TASK-8.3 [async] Queue the calculation.
- Parallel möglich: TASK-8.4 [otel] Metrics and log export (nach Verträgen/IDs fix).
- Nach Async-Pfad: TASK-8.5 [test] Acceptance for the async path.
- Begleitend/nach Umsetzung: TASK-8.6 [docs] Async split ADR and docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 PostgreSQL persistence, Redis stream flow, retention and OTel collector wiring work end to end per SPECS
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-21 01:26
---
Alle Kinder Done (8.1-8.6). M6 abgeschlossen.
---
<!-- COMMENTS:END -->
