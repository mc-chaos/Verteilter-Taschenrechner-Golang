---
id: TASK-34.2
title: Rebuild calculation core internal/calc and module base
status: Done
assignee:
  - smith
created_date: '2026-12-28T14:58:55Z'
updated_date: '2026-12-28T15:11:45Z'
field_updated_at:
  status: '2026-12-28T15:11:45.207Z'
  content: '2026-12-28T15:11:45.207Z'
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
  - at: '2026-12-28T15:01:35Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T15:11:45Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 1: recreate the Go module base and the calculation core from docs/SPECS.md FR-001..FR-008 and ADR-001. Prover writes the red tests first; smith implements internal/calc and go.mod to green. Keep the implementation focused on the documented contract and testable without external services.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 go.mod exists with module github.com/mc-chaos/Verteilter-Taschenrechner-Golang and go 1.27
- [x] #2 internal/calc implements Evaluate for + - * / with math/big, max 100 digits per operand, zero operand rejection, truncation toward zero and stable error codes
- [x] #3 Table-driven unit, property and fuzz tests cover FR-001..FR-008 and pass with go test ./internal/calc -race -count=1
- [x] #4 go vet ./... and gofmt are clean; docs/CHANGELOG updated and docs gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen 2. smith: go.mod Modulbasis anlegen 3. prover: rote Tests fuer FR-001..FR-008 4. smith: internal/calc implementieren 5. Doku/CHANGELOG, Validator, PR, Merge
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T15:01:35Z

---

Start: Worktree worktrees/M13/task-34.2-calc-core, Branch M13/task-34.2-calc-core auf main 5bf5f19. TDD: prover schreibt Tests vor der Implementierung, smith implementiert internal/calc und go.mod.

---

author: validator
created: 2026-12-28T15:09:34Z

---

Test-Gate: PASS. Geprueft in Worktree M13/task-34.2-calc-core, HEAD e15fbc8, Basis 5bf5f19, Arbeitsbaum sauber. git status leer; diff 5bf5f19..HEAD nur go.mod, internal/calc/calc.go, calc_test.go, fuzz_test.go, CHANGELOG.md (5 Dateien, +502); diff --check leer (0). gofmt -l internal/calc leer (0); go vet ./... 0; go test ./internal/calc -race -count=1 0 (9 Test-Funktionen + FuzzEvaluate mit 28 Seeds, 142 Subtests/PASS, 0 FAIL); go test ./... -race -count=1 0. golangci-lint nicht installiert. calc.go: math/big, maxDigits=100, Sentinel-Fehler ErrInvalidOperand/ErrDivisionByZero/ErrUnsupportedOperator via errors.Is, Quo (Truncation), 0-Operanden abgelehnt, ungueltige Operatoren abgelehnt. Tests decken FR-001..FR-008 + Property/Fuzz. TDD: d91d389 (prover, 16:06:06) vor 254bcfa (smith, 16:08:17). Task-Referenzen: docs/SPECS.md#4-functional-requirements, ADR-001, architecture.md. check-docs.sh --strict 0; doctor.sh 0 (46 ok, 46 Warnungen, 0 Fehler); bats tests/unit 6/6 ok.

---

author: orchestrator
created: 2026-12-28T15:11:45Z

---

Closed: PR #154 merged (merge commit 5a01475, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: 62f82a0 (smith: go.mod), d91d389 (prover: red calc tests), 254bcfa (smith: internal/calc implementation), e15fbc8 (governance: CHANGELOG). Validator Test-Gate PASS: gofmt clean, go vet exit 0, go test ./internal/calc -race 142 assertions incl. fuzz, go test ./... -race exit 0, TDD order proven, check-docs --strict exit 0, doctor exit 0, bats 6/6. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green.

---
<!-- COMMENTS:END -->
