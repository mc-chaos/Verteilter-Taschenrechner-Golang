---
id: TASK-11.3
title: CI Go test job
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
labels: []
milestone: m-9
dependencies:
  - TASK-11.1
references:
  - docs/testing.md
parent_task_id: TASK-11
type: chore
ordinal: 49000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add Go test job to GitHub Actions. Uses project Go version from go.mod. Ref: docs/testing.md docs/quality.md. Depends on workflow skeleton.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 CI runs go test ./... with race where supported
- [ ] #2 Test job reports failure on any failing package
<!-- AC:END -->
