---
id: TASK-5
title: '[epic] M3 Repository infrastructure'
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:39'
labels: []
milestone: m-3
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
type: task
ordinal: 36000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Establish repository infrastructure for reproducible local/CI work (hooks, lint/format wiring, project-local tooling, repo conventions) as the base for M4+.
Scope: project-local toolchain setup, git hooks/quality gates wiring, basic CI-ready repo structure; no feature logic. Ref: docs/PROJECT.md#11-milestones, docs/task-management.md, docs/quality.md.
Exit: contributors can run the documented local checks; repo structure matches AGENTS layout.
Waves: tooling/hooks and documentation wiring can proceed independently once conventions are fixed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Repository infrastructure is ready: hooks/tooling/CI scaffolding basics and repo conventions are in place per PROJECT.md and AGENTS
<!-- AC:END -->
