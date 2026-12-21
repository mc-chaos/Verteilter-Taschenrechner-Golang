---
id: TASK-4.2.2
title: Document observability trace flow
status: Done
assignee:
  - governance
created_date: '2026-12-20 23:25'
updated_date: '2026-12-21 00:12'
labels: []
milestone: m-2
dependencies:
  - TASK-4.2.1
references:
  - US-010
parent_task_id: TASK-4.2
type: docs
ordinal: 33000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add observability documentation section describing trace flow nginx->frontend->backend->PostgreSQL/Redis and how to inspect in otel-tui. Write scope: docs/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Docs describe end-to-end trace flow and correlation IDs
- [ ] #2 Docs explain how to verify traces in otel-tui
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 00:12
---
otel-tui v0.7.6 project-local, compose profile, collector debug exporter (PR #46).
---
<!-- COMMENTS:END -->
