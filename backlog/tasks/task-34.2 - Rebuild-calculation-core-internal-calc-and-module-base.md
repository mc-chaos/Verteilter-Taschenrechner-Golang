---
id: TASK-34.2
title: Rebuild calculation core internal/calc and module base
status: To Do
assignee:
  - smith
created_date: '2026-12-28T14:58:55Z'
labels: []
milestone: m-13
dependencies: []
references:
  - docs/SPECS.md#4-functional-requirements
  - docs/adr/ADR-001-integer-arithmetic.md
  - docs/architecture.md
parent_task_id: TASK-34
type: feature
ordinal: 112000
workflow_history:
  - at: '2026-12-28T14:58:56Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 1: recreate the Go module base and the calculation core from docs/SPECS.md FR-001..FR-008 and ADR-001. Prover writes the red tests first; smith implements internal/calc and go.mod to green. Keep the implementation focused on the documented contract and testable without external services.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 go.mod exists with module github.com/mc-chaos/Verteilter-Taschenrechner-Golang and go 1.27
- [ ] #2 internal/calc implements Evaluate for + - * / with math/big, max 100 digits per operand, zero operand rejection, truncation toward zero and stable error codes
- [ ] #3 Table-driven unit, property and fuzz tests cover FR-001..FR-008 and pass with go test ./internal/calc -race -count=1
- [ ] #4 go vet ./... and gofmt are clean; docs/CHANGELOG updated and docs gates green
<!-- AC:END -->
