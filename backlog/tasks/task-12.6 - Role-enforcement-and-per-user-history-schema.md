---
id: TASK-12.6
title: Role enforcement and per-user history schema
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-10
dependencies:
  - TASK-12.5
references:
  - US-008
  - US-009
  - docs/SPECS.md#4-functional-requirements
parent_task_id: TASK-12
type: feature
ordinal: 52000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Enforce Rauthy roles (admin/user), add M10 schema columns, per-user retention/history and admin view. Ref: US-008 US-009 FR-014/025/026/027/029/031. Depends on login/session.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Roles admin and user are enforced on /api/* endpoints
- [ ] #2 Schema adds owner_sub owner_name status with forward migration
- [ ] #3 History is per user and admin sees union of newest 10 per user max 30
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
Role enforcement and per-user schema merged (PRs #72-#77).
---
<!-- COMMENTS:END -->
