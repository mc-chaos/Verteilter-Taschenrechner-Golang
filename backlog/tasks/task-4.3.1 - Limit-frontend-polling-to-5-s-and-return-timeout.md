---
id: TASK-4.3.1
title: Limit frontend polling to 5 s and return timeout
status: To Do
assignee:
  - smith
created_date: '2026-12-20 23:24'
labels: []
milestone: m-2
dependencies: []
references:
  - US-003
parent_task_id: TASK-4.3
type: feature
ordinal: 26000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Limit GET /api/results/{id} polling to 5 s in frontend and return timeout state (504/timeout code) so UI can stop waiting. Write scope: internal/frontend/ and internal/api/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Frontend stops polling after 5 s and returns timeout outcome
- [ ] #2 API/client contract exposes timeout with stable code for the UI
<!-- AC:END -->
