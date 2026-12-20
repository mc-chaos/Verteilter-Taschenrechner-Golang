---
id: TASK-8
title: '[epic] M6 Database, queue and OTel'
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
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
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 PostgreSQL persistence, Redis stream flow, retention and OTel collector wiring work end to end per SPECS
<!-- AC:END -->
