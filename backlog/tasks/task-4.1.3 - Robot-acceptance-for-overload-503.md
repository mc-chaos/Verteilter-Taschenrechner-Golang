---
id: TASK-4.1.3
title: Robot acceptance for overload 503
status: Done
assignee:
  - prover
created_date: '2026-12-20 23:25'
updated_date: '2026-12-21 00:12'
labels: []
milestone: m-2
dependencies:
  - TASK-4.1.1
  - TASK-4.1.2
references:
  - US-005
parent_task_id: TASK-4.1
type: feature
ordinal: 31000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Robot acceptance case for US-005: overload returns 503 and UI shows retry hint. Write scope: tests/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Robot test covers 503 OVERLOADED response with standard error object
- [ ] #2 Robot test confirms UI shows retry hint on overload
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 23:50
---
Degraded acceptance runs with RESULT_WAIT=0 / BACKEND_MAX_CONCURRENT=0 in progress.
---

author: fast-generic
created: 2026-12-21 00:12
---
Limiter env wiring; OVERLOADED fault mapped to 503 OVERLOADED; degraded overload case PASS (PRs #40, #42, #43, #46).
---
<!-- COMMENTS:END -->
