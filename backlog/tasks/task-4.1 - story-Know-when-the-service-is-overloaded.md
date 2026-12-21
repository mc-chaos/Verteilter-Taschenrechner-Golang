---
id: TASK-4.1
title: '[story] Know when the service is overloaded'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:24'
updated_date: '2026-12-21 00:13'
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

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 00:13
---
All children done (4.1.1-4.1.3); overload handled end-to-end.
---
<!-- COMMENTS:END -->
