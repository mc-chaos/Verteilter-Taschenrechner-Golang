---
id: TASK-23
title: Grant orchestrator backlog CLI access and align rules and hook
status: Done
assignee: []
created_date: '2026-12-26T02:30:37Z'
updated_date: '2026-12-26T02:33:33Z'
field_updated_at:
  status: '2026-12-26T02:33:33.937Z'
  content: '2026-12-26T02:33:33.938Z'
labels: []
dependencies: []
priority: high
type: task
ordinal: 98000
workflow_history:
  - at: '2026-12-26T02:30:38Z'
    status: To Do
  - at: '2026-12-26T02:33:33Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Human directive 2026-12-26: orchestrator may run `backlog`, `scripts/backlog.sh` and `git log`; write authority extends to backlog/** via the CLI. Update opencode.jsonc permissions (bash/shell allow patterns), AGENTS.md, docs/agents.md, and .githooks/hooks/pre-commit/060-role-write-scope (Role: orchestrator allows backlog/). Wrapper stays mandatory. Verify hooks and docs checks pass.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-26T02:33:33Z

---

Done in PR #135 (ed5fbb5 warden, 0f5c909 governance, 659b1a8 orchestrator): opencode.jsonc allows backlog *, *backlog.sh*, git log*; hook 060 allows backlog/ for Role: orchestrator; docs/agents.md and AGENTS.md aligned with human directive 2026-12-26.

---
<!-- COMMENTS:END -->
