---
id: TASK-1.5
title: '[decision] Smith write scope for Go'
status: Done
assignee:
  - Mensch
created_date: '2026-12-20 19:49'
updated_date: '2026-12-20 20:28'
labels: []
milestone: m-0
dependencies: []
parent_task_id: TASK-1
type: task
ordinal: 8000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Q40: Smith writes cmd/**, internal/**, go.mod and go.sum; non-Go paths are removed from the role table. The human approved option (a) on 2026-12-20 and granted the permission change explicitly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Rollen-Tabelle docs/agents.md fuer smith auf Go-Pfade umgestellt
- [ ] #2 Hook 060-role-write-scope: smith nur cmd/ internal/ go.mod go.sum
- [ ] #3 Host-Berechtigung des smith in .opencode/oh-my-opencode-slim.json entsprechend angepasst
<!-- AC:END -->
