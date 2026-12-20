---
id: TASK-4.3.2
title: Show timeout state in UI with EN/DE message
status: Done
assignee:
  - warden
created_date: '2026-12-20 23:24'
updated_date: '2026-12-20 23:50'
labels: []
milestone: m-2
dependencies:
  - TASK-4.3.1
references:
  - US-003
parent_task_id: TASK-4.3
type: feature
ordinal: 27000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Show a timeout state in the WebUI with EN/DE message; keep the result list visible after timeout. Write scope: webui/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 UI shows timeout message in English and German
- [ ] #2 Result list remains visible after timeout state
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 23:50
---
Delivered with the M1 WebUI: timeout state EN/DE, polling stops after 5 s (webui/app.js).
---
<!-- COMMENTS:END -->
