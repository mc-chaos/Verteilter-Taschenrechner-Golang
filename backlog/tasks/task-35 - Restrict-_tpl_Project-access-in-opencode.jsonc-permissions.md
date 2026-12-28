---
id: TASK-35
title: Restrict _tpl_Project access in opencode.jsonc permissions
status: Done
assignee:
  - warden
created_date: '2026-12-28T14:45:23Z'
updated_date: '2026-12-28T14:52:05Z'
field_updated_at:
  status: '2026-12-28T14:52:05.049Z'
  content: '2026-12-28T14:52:05.049Z'
labels: []
milestone: m-13
dependencies: []
references:
  - opencode.jsonc
  - docs/agents.md
type: chore
ordinal: 111000
workflow_history:
  - at: '2026-12-28T14:45:24Z'
    status: To Do
  - at: '2026-12-28T14:45:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T14:52:05Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot TASK-4 (human-approved permission change): in opencode.jsonc only, append at the END of agents.<id>.permissions for every existing agent: allow external_directory ~/opencode/opencode-slim-test/_tpl_Project/*; deny edit, write and apply_patch on ~/opencode/opencode-slim-test/_tpl_Project/*. Read remains allowed; read/env rules and shell rules unchanged. _tpl_Project is not modified. Reload gate: changes take effect only after a confirmed host reload.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each existing agent in opencode.jsonc has the four _tpl_Project permission rules appended at the end of its permissions list
- [x] #2 opencode.jsonc remains valid JSONC and docs/doctor checks pass
- [x] #3 PR merged, branch and worktree removed, main synced 0 0; CHANGELOG updated
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen 2. warden ergaenzt opencode.jsonc je Agent um vier Regeln am Ende 3. chronicler CHANGELOG 4. Validator-Gate, PR, Merge, Cleanup
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T14:45:36Z

---

Start: Worktree worktrees/M13/task-35-tpl-project-access, Branch M13/task-35-tpl-project-access. Menschliche Freigabe fuer die vier Permission-Muster liegt vor (Workroot TASK-4); _tpl_Project bleibt unveraendert, Reload-Gate beachten.

---

author: validator
created: 2026-12-28T14:49:26Z

---

Test-Gate PASS: Worktree M13/task-35-tpl-project-access @ a266898, initial/final git status clean. git diff --check empty; opencode.jsonc parses via json.loads and python3 -m json.tool (exit 0); 7 agents x last 4 permission rules exact (external_directory allow, edit/write/apply_patch deny for _tpl_Project), diff only appends those rules, no read/env/shell changes. check-docs.sh --strict exit 0 (470 links); doctor.sh exit 0 (46 ok, 0 errors, 46 warnings: uv.lock missing, 45 backlog hygiene); bats tests/unit 6/6. CHANGELOG has TASK-4 Workroot permissions bullet.

---

author: orchestrator
created: 2026-12-28T14:52:05Z

---

Closed: PR #151 merged (merge commit d699435, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: a6a0d63 (warden: opencode.jsonc appends allow external_directory and deny edit/write/apply_patch for _tpl_Project at end of each of the 7 existing agent permissions lists; read/env and shell rules unchanged), a266898 (governance: CHANGELOG bullet). Validator Test-Gate PASS: JSONC parses via json.loads/json.tool; all 7 agents have the exact four rules last; no other permissions changed; check-docs --strict exit 0 (470 links); doctor exit 0 (0 errors); bats 6/6; git diff --check clean. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green. Note: permission changes take effect only after a confirmed host reload.

---
<!-- COMMENTS:END -->
