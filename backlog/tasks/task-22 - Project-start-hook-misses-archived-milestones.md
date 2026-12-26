---
id: TASK-22
title: Project-start hook misses archived milestones
status: Done
assignee: []
created_date: '2026-12-26T02:25:50Z'
updated_date: '2026-12-26T02:33:33Z'
field_updated_at:
  status: '2026-12-26T02:33:33.843Z'
  content: '2026-12-26T02:33:33.843Z'
labels: []
dependencies: []
priority: high
type: bug
ordinal: 97000
workflow_history:
  - at: '2026-12-26T02:25:51Z'
    status: To Do
  - at: '2026-12-26T02:33:33Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With all milestones archived (M0 moved to backlog/archive/milestones), 'backlog milestone list --plain --show-completed' lists none, so the project-start hook fails: FEHLT milestone-m1. Check archived milestones too ('--archived') or combine both lists; verify hook exits 0 and shellcheck/bash -n pass.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-26T02:33:33Z

---

Fixed in PR #134 (commit a4cbd31, merge d933a2d): project-start hook also queries backlog milestone list --plain --archived; hook test OK milestone-m1, bash -n/shellcheck exit 0.

---
<!-- COMMENTS:END -->
