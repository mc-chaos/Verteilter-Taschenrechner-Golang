---
id: TASK-4.1.1
title: Enforce backend concurrency limits and return 503
status: To Do
assignee:
  - smith
created_date: '2026-12-20 23:25'
labels: []
milestone: m-2
dependencies: []
references:
  - US-005
parent_task_id: TASK-4.1
type: feature
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Apply backpressure in backend handler: 16 concurrent and 128 waiting calculations max; return 503 with standard error object (OVERLOADED). Write scope: internal/backend/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Handler allows at most 16 concurrent and 128 waiting calculations
- [ ] #2 Excess requests return 503 with standard error object and stable OVERLOADED code
<!-- AC:END -->
