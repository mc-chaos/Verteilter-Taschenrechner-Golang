---
id: TASK-34
title: >-
  [epic] Restart v2: remove old calculator artifacts and rebuild from
  documentation
status: In Progress
assignee:
  - orchestrator
created_date: '2026-12-28T14:44:00Z'
updated_date: '2026-12-28T19:54:50Z'
field_updated_at:
  status: '2026-12-28T19:54:50.378Z'
  content: '2026-12-28T19:54:50.378Z'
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
  - at: '2026-12-28T19:54:50Z'
    from: To Do
    status: In Progress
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

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T19:54:50Z

---

Next rebuild scope confirmed by workroot (msg-20261228T195137.876Z-ecb1): sliced tasks TASK-34.7 through TASK-34.16 under M13/TASK-34 in dependency order (grpcapi/backend/frontend/auth/webui/telemetry/deploy/robot tooling/acceptance suites).

---
<!-- COMMENTS:END -->
