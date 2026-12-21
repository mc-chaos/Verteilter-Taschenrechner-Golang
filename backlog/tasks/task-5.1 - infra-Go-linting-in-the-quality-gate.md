---
id: TASK-5.1
title: '[infra] Go linting in the quality gate'
status: Done
assignee:
  - warden
created_date: '2026-12-21 00:16'
updated_date: '2026-12-21 00:24'
labels: []
milestone: m-3
dependencies: []
parent_task_id: TASK-5
type: chore
ordinal: 57000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 golangci-lint is installed project-locally under .tools/bin and the version command works locally
- [x] #2 golangci-lint configuration is stored in the repository
- [x] #3 GO_GOLANGCI_LINT is listed in .megalinter.yaml under NATIVE_LINTERS
- [x] #4 Hook run is green with no golangci-lint errors in the current tree
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: backlog
created: 2026-12-21 00:24
---
PR #50/#51, golangci-lint v2.16.0 im Hook, doctor grün, Contributor-Checks dokumentiert.
---
<!-- COMMENTS:END -->
