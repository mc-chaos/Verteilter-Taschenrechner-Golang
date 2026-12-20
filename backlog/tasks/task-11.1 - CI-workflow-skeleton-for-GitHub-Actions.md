---
id: TASK-11.1
title: CI workflow skeleton for GitHub Actions
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
labels: []
milestone: m-9
dependencies: []
references:
  - docs/quality.md
parent_task_id: TASK-11
type: chore
ordinal: 47000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Create .github/workflows/ci.yml skeleton with triggers and job structure. Ref: docs/quality.md docs/PROJECT.md M9. No app logic changes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A GitHub Actions workflow triggers on pull_request and push to main
- [ ] #2 Workflow defines separate jobs for lint and test with shared checkout/setup
<!-- AC:END -->
