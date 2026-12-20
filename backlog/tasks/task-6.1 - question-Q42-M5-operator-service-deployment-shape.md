---
id: TASK-6.1
title: '[question] Q42 M5 operator service deployment shape'
status: To Do
assignee:
  - Mensch
created_date: '2026-12-20 23:42'
labels: []
milestone: m-5
dependencies: []
references:
  - docs/SPECS.md#4-functional-requirements
parent_task_id: TASK-6
type: task
ordinal: 56000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Open question for M5: FR-023 requires operator services callable via HTTP/JSON per operator but does not fix deployment shape. Options: (a) four separate binaries/containers (add/sub/mul/div) like architecture diagram suggests; (b) one operator service exposing all four operations. Impacts compose topology, Dockerfiles and dispatch config. Ref: docs/SPECS.md FR-023, docs/PROJECT.md component table.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Human answers whether M5 operators run as four separate binaries/containers or one operator service with per-operator endpoints
- [ ] #2 Decision recorded in task and referenced by M5 implementation tasks
<!-- AC:END -->
