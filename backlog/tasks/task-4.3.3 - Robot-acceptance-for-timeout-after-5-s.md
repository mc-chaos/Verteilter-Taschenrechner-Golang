---
id: TASK-4.3.3
title: Robot acceptance for timeout after 5 s
status: Done
assignee:
  - prover
created_date: '2026-12-20 23:24'
updated_date: '2026-12-21 00:12'
labels: []
milestone: m-2
dependencies:
  - TASK-4.3.1
  - TASK-4.3.2
references:
  - US-003
parent_task_id: TASK-4.3
type: feature
ordinal: 28000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Robot acceptance case for US-003: polling stops after 5 s and timeout is shown while result list remains visible. Write scope: tests/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Robot test covers timeout after 5 s with visible timeout message
- [ ] #2 Robot test confirms result list remains visible after timeout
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
Degraded timeout case PASS with RESULT_WAIT=0s and RESULT_STREAM=no-results; README documented (PRs #42, #47).
---
<!-- COMMENTS:END -->
