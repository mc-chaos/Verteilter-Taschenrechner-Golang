---
id: TASK-11
title: '[epic] M9 GitHub CI'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-9
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/quality.md
type: task
ordinal: 42000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Provide green GitHub CI for linting and tests.
Scope: GitHub Actions workflow skeleton, Go lint/vet/format checks, Go test job, caching/project-local tool usage as needed. Ref: docs/quality.md, docs/testing.md, docs/PROJECT.md#11-milestones.
Exit: CI green on PR; required checks documented.
Waves: workflow skeleton, lint job, and test job are independent slices after workflow structure exists.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 GitHub Actions CI runs lint and tests green on PRs and main
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
M9 CI green (run 50715395237: lint/test/hooks).
---
<!-- COMMENTS:END -->
