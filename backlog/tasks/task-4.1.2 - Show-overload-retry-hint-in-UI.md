---
id: TASK-4.1.2
title: Show overload retry hint in UI
status: To Do
assignee:
  - warden
created_date: '2026-12-20 23:25'
labels: []
milestone: m-2
dependencies:
  - TASK-4.1.1
references:
  - US-005
parent_task_id: TASK-4.1
type: feature
ordinal: 30000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Show retry hint in WebUI when API returns 503 OVERLOADED. Write scope: webui/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 UI shows retry hint in English and German on 503 OVERLOADED
- [ ] #2 No calculation is shown as accepted when request was rejected as overloaded
<!-- AC:END -->
