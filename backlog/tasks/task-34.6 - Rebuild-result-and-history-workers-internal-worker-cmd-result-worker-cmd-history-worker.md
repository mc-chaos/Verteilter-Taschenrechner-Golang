---
id: TASK-34.6
title: >-
  Rebuild result and history workers internal/worker cmd/result-worker
  cmd/history-worker
status: To Do
assignee:
  - smith
created_date: '2026-12-28T16:13:17Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.3
  - TASK-34.4
  - TASK-34.5
references:
  - docs/architecture.md
  - docs/SPECS.md
  - docs/adr/ADR-002-async-jobs-redis-streams.md
  - docs/adr/ADR-012-async-calculation-split.md
parent_task_id: TASK-34
type: feature
ordinal: 116000
workflow_history:
  - at: '2026-12-28T16:13:17Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 5: recreate the result-worker and history-worker from docs/architecture.md, SPECS FR-023/FR-026, ADR-002 and ADR-012. Prover writes red tests first; smith implements internal/worker and the two commands to green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 internal/worker implements RetentionLoop, ProcessJob, and stream consumption loop with defined interfaces for pruner, dispatcher, result store and publisher
- [ ] #2 ProcessJob decodes payload, evaluates via dispatcher, stores done/error via UpdateResult, publishes done/error JSON (CALCULATION_FAILED) to result stream; malformed payload or store error returns error
- [ ] #3 cmd/result-worker and cmd/history-worker build with documented env vars (JOB_STREAM, RESULT_STREAM, REDIS_ADDR, CONSUMER_GROUP, CONSUMER_NAME, OPERATOR_URL, PG_DSN, HISTORY_KEEP, HISTORY_INTERVAL), consume group with ack, graceful shutdown and env validation
- [ ] #4 Tests cover loops, job processing, error paths and env parsing without external services; go test ./... -race passes; docs/CHANGELOG and gates green
<!-- AC:END -->
