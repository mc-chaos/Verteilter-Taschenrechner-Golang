---
id: TASK-9
title: '[epic] M7 Acceptance tests'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-7
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/abnahme.md
type: task
ordinal: 40000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Provide end-to-end acceptance evidence for the running stack.
Scope: Robot Framework + Browser Library tests under tests/acceptance/ for calculate / history-api / health, validation errors, timeout, overload, i18n, observability smoke (per abnahme.md AB1-AB7). Ref: docs/abnahme.md, docs/testing.md, docs/SPECS.md.
Exit: acceptance suite green against compose stack; evidence linked from tasks.
Waves: UI happy path, error/limit, and observability smoke suites can be developed independently once test fixtures are agreed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Robot Framework acceptance suite covers AB1-AB7 happy error timeout overload and observability paths
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
M7-Plan: Welle 1 TASK-9.1 (Runner). Welle 2 TASK-9.2-9.5 nach Runner.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
M7 acceptance complete (PRs #68-#71, #74).
---
<!-- COMMENTS:END -->
