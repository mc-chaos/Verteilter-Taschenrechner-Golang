---
id: TASK-36
title: >-
  Update project-manager-backlog skill to Backlog CLI 2.0.4 from _tpl_Project
  ee06eb6
status: In Progress
assignee:
  - governance
created_date: '2026-12-28T20:13:42Z'
updated_date: '2026-12-28T20:13:45Z'
field_updated_at:
  status: '2026-12-28T20:13:45.876Z'
  content: '2026-12-28T20:13:45.876Z'
labels: []
milestone: m-13
dependencies: []
references:
  - .agents/skills/project-manager-backlog/SKILL.md
  - CHANGELOG.md
  - scripts/backlog.sh
  - docs/task-management.md
type: chore
ordinal: 127000
workflow_history:
  - at: '2026-12-28T20:13:42Z'
    status: To Do
  - at: '2026-12-28T20:13:45Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot TASK-5: update .agents/skills/project-manager-backlog/SKILL.md to the Backlog CLI 2.0.4 version from _tpl_Project main ee06eb6 (new info placement task/Q&A/doc/decision/draft; search/filter/paging/JSON/flow/statistics; task creation/execution/finalization; records lifecycle; corrected doc edit command; wrapper section scripts/backlog.sh preserved). No permission/grant changes; no reload gate needed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 .agents/skills/project-manager-backlog/SKILL.md matches _tpl_Project main ee06eb6 version including Backlog CLI 2.0.4 guidance while retaining the scripts/backlog.sh wrapper section and no project-specific additions are lost
- [ ] #2 CHANGELOG.md entry added; markdown and doc checks pass; no permission or opencode configuration files changed
- [ ] #3 PR merged main synced 0 0 worktree and branch removed task Done and Workroot TASK-5 evidence reported
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-36-backlog-skill Branch M13/task-36-backlog-skill from synced main. 2. governance compares and updates SKILL.md and CHANGELOG. 3. Validator/Review doc checks. 4. PR merge sync cleanup Done report to workroot.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T20:13:45Z

---

Workroot TASK-5 angenommen: Skill-Update auf Backlog CLI 2.0.4 (Quelle _tpl_Project main ee06eb6). Start nach Abschluss von TASK-34.7, um CHANGELOG-Konflikte zu vermeiden.

---
<!-- COMMENTS:END -->
