---
id: TASK-11.2
title: CI lint and format job
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-9
dependencies:
  - TASK-11.1
references:
  - docs/quality.md
parent_task_id: TASK-11
type: chore
ordinal: 48000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add lint/format job to GitHub Actions (gofmt check, go vet; shfmt if shell scripts present). Ref: docs/quality.md. Depends on workflow skeleton.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 CI runs gofmt check and go vet on the module
- [ ] #2 CI fails on formatting or vet violations
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
CI lint/format job green (run 50715395237).
---
<!-- COMMENTS:END -->
