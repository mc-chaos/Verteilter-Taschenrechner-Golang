---
id: TASK-7
title: '[epic] M4 Calculation core'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
updated_date: '2026-12-21 00:33'
labels: []
milestone: m-4
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/SPECS.md#4-functional-requirements
type: task
ordinal: 38000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Deliver the integer calculation core (math/big) with validation and exact arithmetic per SPECS.
Scope: internal/calc domain, parsing/validation (sign, 100-digit limit, no zero operand/divisor), operators + - * /, trunc-toward-zero division, typed errors. Ref: docs/SPECS.md FR-001..FR-008 NFR-001/002, docs/PROJECT.md#11-milestones.
Exit: core API stable; unit/property tests green; no HTTP/DB/queue concerns.
Waves: operator implementations and validation/error-mapping can be sliced independently behind the core contract.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Integer calculation core implements FR-001..FR-008 with property/unit tests and stable errors
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: backlog
created: 2026-12-21 00:33
---
M4 abgeschlossen: TASK-7.1..7.3 Done (PR #53/#54).
---
<!-- COMMENTS:END -->
