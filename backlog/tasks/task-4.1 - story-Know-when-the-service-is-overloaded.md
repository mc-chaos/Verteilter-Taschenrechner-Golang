---
id: TASK-4.1
title: '[story] Know when the service is overloaded'
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:24'
labels: []
milestone: m-2
dependencies: []
references:
  - US-005
  - docs/SPECS.md#us-005-know-when-the-service-is-overloaded
parent_task_id: TASK-4
type: task
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
US-005: Beyond 16 concurrent and 128 waiting requests API returns 503 with standard error object; UI shows retry hint.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Beyond 16 concurrent and 128 waiting requests API returns 503 with stable OVERLOADED code
- [ ] #2 UI displays a retry hint in selected language
<!-- AC:END -->
