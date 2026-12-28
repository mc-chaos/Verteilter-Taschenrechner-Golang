---
id: TASK-34.14
title: >-
  Restore Robot Framework tooling configuration config/robot and acceptance
  script readiness
status: To Do
assignee:
  - warden
created_date: '2026-12-28T19:54:34Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.13
references:
  - docs/testing.md
  - docs/robotframework-atdd.md
  - scripts/acceptance.sh
  - docs/SPECS.md#8-constraints-and-assumptions
parent_task_id: TASK-34
type: chore
ordinal: 124000
workflow_history:
  - at: '2026-12-28T19:54:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 14: restore project-local Robot Framework and Browser Library tooling under config/robot (pyproject.toml uv.lock) and verify scripts/acceptance.sh starts the stack and runs Robot suites. No product code changes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 config/robot hosts a project-local uv environment definition with robotframework and robotframework-browser pinned and lock file committed; uv run --project config/robot robot --version succeeds
- [ ] #2 scripts/acceptance.sh and config/env.example are consistent with the rebuilt commands variables and log paths; bash -n shellcheck and scripts/acceptance.sh --help pass
- [ ] #3 Robot Browser Library installation or init instructions and check command are documented for the repository without global installs; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.14-robot-tooling Branch M13/task-34.14-robot-tooling from main. 2. warden restores config/robot tooling and verifies script interface. 3. Run local checks. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
