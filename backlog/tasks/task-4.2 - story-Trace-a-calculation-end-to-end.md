---
id: TASK-4.2
title: '[story] Trace a calculation end to end'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:24'
updated_date: '2026-12-21 00:12'
labels: []
milestone: m-2
dependencies: []
references:
  - US-010
  - docs/SPECS.md#us-010-trace-a-calculation-end-to-end
parent_task_id: TASK-4
type: task
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
US-010: One trace connects spans from nginx to database and queue; logs and metrics reference trace ID; visible in otel-tui.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One connected trace contains spans from nginx to frontend to backend to PostgreSQL/Redis
- [ ] #2 Logs and metrics reference trace ID and trace is visible in otel-tui
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 00:12
---
All children done (4.2.1-4.2.3).
---
<!-- COMMENTS:END -->
