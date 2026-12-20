---
id: TASK-4.2.1
title: Propagate trace spans and trace ID in logs
status: Done
assignee:
  - smith
created_date: '2026-12-20 23:25'
updated_date: '2026-12-20 23:50'
labels: []
milestone: m-2
dependencies: []
references:
  - US-010
parent_task_id: TASK-4.2
type: feature
ordinal: 32000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Connect spans nginx -> frontend -> backend -> PostgreSQL/Redis and propagate trace ID into structured logs. Write scope: internal/telemetry/ and cmd/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One connected trace spans frontend backend PostgreSQL and Redis for a calculation
- [ ] #2 Structured logs include trace correlation ID for the request
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 23:50
---
PR #42 merged: trace middleware with W3C context propagation and log attrs; 5 tests green.
---
<!-- COMMENTS:END -->
