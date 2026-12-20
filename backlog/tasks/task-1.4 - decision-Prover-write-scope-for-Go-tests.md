---
id: TASK-1.4
title: '[decision] Prover write scope for Go tests'
status: Done
assignee:
  - Mensch
created_date: '2026-12-20 19:46'
updated_date: '2026-12-20 20:28'
labels: []
milestone: m-0
dependencies: []
parent_task_id: TASK-1
type: task
ordinal: 7000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Q39: Prover darf Go-Tests (*_test.go) neben dem Code unter internal/** und cmd/** schreiben; tests/acceptance/ bleibt Robot Framework. Der Mensch hat Option (a) am 2026-12-20 freigegeben und die Änderung der Schreibhoheit ausdrücklich genehmigt.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Rollen-Tabelle docs/agents.md erweitert
- [ ] #2 Hook 060-role-write-scope erlaubt prover internal/**/*_test.go und cmd/**/*_test.go
- [ ] #3 Host-Berechtigung des prover in .opencode/oh-my-opencode-slim.json erweitert
<!-- AC:END -->
