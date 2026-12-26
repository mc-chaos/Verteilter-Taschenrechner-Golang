---
id: TASK-24
title: Sync orchestrator backlog and wrapper patterns into plugin config
status: Done
assignee: []
created_date: '2026-12-26T02:55:59Z'
updated_date: '2026-12-26T02:57:06Z'
field_updated_at:
  status: '2026-12-26T02:57:06.095Z'
  content: '2026-12-26T02:57:06.095Z'
labels: []
dependencies: []
priority: high
type: bug
ordinal: 99000
workflow_history:
  - at: '2026-12-26T02:56:00Z'
    status: To Do
  - at: '2026-12-26T02:57:06Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Following the 2026-12-26 human directive, opencode.jsonc grants the orchestrator 'backlog *', '*backlog.sh*' and 'git log*' for bash/shell. The project-local .opencode/oh-my-opencode-slim.json still only allows narrow backlog task list/view and milestone list patterns, so backlog task create and scripts/backlog.sh remain blocked. Add the three patterns to both bash and shell; keep '*' deny and edit/write/apply_patch for backlog/ blocked.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-26T02:57:06Z

---

Fixed in PR #137 (83bcbaf, Merge 895ca1a): .opencode/oh-my-opencode-slim.json orchestrator bash/shell allow backlog *, *backlog.sh*, git log*; JSON valid; '*' deny, edit/write/apply_patch unchanged.

---
<!-- COMMENTS:END -->
