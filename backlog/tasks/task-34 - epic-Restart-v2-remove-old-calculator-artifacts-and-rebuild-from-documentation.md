---
id: TASK-34
title: >-
  [epic] Restart v2: remove old calculator artifacts and rebuild from
  documentation
status: To Do
assignee:
  - orchestrator
created_date: '2026-12-28T14:44:00Z'
labels: []
milestone: m-13
dependencies: []
references:
  - docs/SPECS.md
  - docs/architecture.md
type: task
ordinal: 109000
workflow_history:
  - at: '2026-12-28T14:44:01Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot TASK-2 (Restart v2): restart the Verteilter Taschenrechner development on the existing documentation and template. Remove all previous calculator software artifacts, keep documentation, ADRs, PDRs, README, AGENTS.md, workflow/pipeline rules and backlog base, then rebuild the calculator from docs/SPECS.md and docs/architecture.md following the project workflow.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Old calculator software artifacts are removed on a dedicated restart branch and merged to main with green CI
- [ ] #2 The distributed calculator is rebuilt from the existing documentation and passes its gates
- [ ] #3 The rebuild follows Backlog-first, worktrees, TDD, gates, PR/merge and documentation rules
<!-- AC:END -->
