---
id: TASK-34.3
title: Rebuild operator HTTP/JSON service cmd/operator and internal/operator
status: Done
assignee:
  - smith
created_date: '2026-12-28T15:09:11Z'
updated_date: '2026-12-28T15:35:26Z'
field_updated_at:
  status: '2026-12-28T15:35:26.201Z'
  content: '2026-12-28T15:35:26.201Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.2
references:
  - docs/architecture.md
  - docs/adr/ADR-011-operator-service-split.md
  - docs/SPECS.md#4-functional-requirements
parent_task_id: TASK-34
type: feature
ordinal: 113000
workflow_history:
  - at: '2026-12-28T15:09:12Z'
    status: To Do
  - at: '2026-12-28T15:11:54Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T15:35:26Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 2: recreate the operator service from docs/architecture.md section 4.1/4.2 and ADR-011. Prover writes red tests first; smith implements internal/operator and cmd/operator to green. Operator calls calc.Evaluate, maps sentinel errors to stable JSON codes and bounds request/response bodies to 64 KiB.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 cmd/operator serves POST /add /sub /mul /div and GET /health over OPERATOR_ADDR with 64 KiB request limit
- [x] #2 internal/operator implements the HTTP server and client using calc.Evaluate; results as {result} and errors as {code,detail} with DIVISION_BY_ZERO/INVALID_OPERAND/INVALID_REQUEST
- [x] #3 Table-driven HTTP tests cover all endpoints, error mapping, oversized body and health; go test ./... -race passes
- [x] #4 Docs/CHANGELOG updated and docs gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen 2. prover: rote Tests fuer Operator-HTTP-Server und Client 3. smith: internal/operator + cmd/operator implementieren 4. Doku/CHANGELOG, Validator, PR, Merge
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T15:11:54Z

---

Start: Worktree worktrees/M13/task-34.3-operator-service, Branch M13/task-34.3-operator-service auf main 5a01475. TDD: prover schreibt Tests vor Implementierung.

---

author: validator
created: 2026-12-28T15:20:17Z

---

Test-Gate: FAIL (F1). Checks gruen: git status leer; diff --check 0; gofmt -l leer; go vet ./... 0; go test ./internal/operator -race -count=1 0 (11 Tests, 46 PASS inkl. Subtests); go test ./... -race -count=1 0; go build 0; check-docs --strict 0; doctor 0 (46 ok, 46 Warnungen, 0 Fehler); bats tests/unit/ 6/6 0. TDD: c27bdbb (nur Tests) vor c83a57d (Impl), faf9959 CHANGELOG; Scope 6 Dateien; Spec-Refs docs/architecture.md, ADR-011, SPECS#4 vorhanden. F1: docs/architecture.md 4.2 und Task-Beschreibung verlangen 64-KiB-Limit auch fuer Response-Body; client.go:74 io.ReadAll(resp.Body) ist unbegrenzt, kein Test. golangci-lint nicht installiert. Logs: /tmp/opencode/validator-logs/t343-*.log

---

author: validator
created: 2026-12-28T15:22:28Z

---

Test-Gate Re-Validierung: PASS. F1 behoben und nachgewiesen: client.go begrenzt Response auf maxResponseBytes=64*1024 via io.LimitReader(resp.Body, maxResponseBytes+1), len(body)>maxResponseBytes liefert ErrUnavailable; neuer Test TestClientResponseBound (oversized_response_unavailable, exactly_64KiB_accepted) gruen. TDD: 76819f2 (nur Test) vor e0aaf92 (nur client.go). Checks alle Exit 0: git status leer, diff --check leer, Scope 6 Dateien, gofmt -l leer, go vet 0, go test ./internal/operator -race -count=1 0 (12 Tests, 49 PASS inkl. Subtests), go test ./... -race 0, go build 0, check-docs --strict 0, doctor 0 (46 ok/46 Warnungen/0 Fehler), bats tests/unit 6/6 0. Logs: /tmp/opencode/validator-logs/t343-r2-*.log

---

author: judge
created: 2026-12-28T15:23:45Z

---

Judge: pass. AC #1-#4 erfuellt: cmd/operator/main.go:20-23 OPERATOR_ADDR :8082, internal/operator/operator.go:17,102-113 64-KiB-Limit; operator.go:65 calc.Evaluate, :26-29 {code,detail}, :89-98 Codes; table-driven Tests operator_test.go/client_test.go; client.go:78-84 64-KiB-Response-Bound. Test-Gate PASS (validator #3), go test -race gruen. Spec refs architecture.md 4.1/4.2, ADR-011, SPECS.md FR-035/036 vorhanden. Scope nur TASK-34.3 (6 Dateien). Status In Progress plausibel, TDD-Reihenfolge belegt.

---

author: validator
created: 2026-12-28T15:26:21Z

---

Test-Gate final: PASS. HEAD baf9463, Worktree sauber. Alle Checks Exit 0: git status leer, diff --check leer, Scope 6 Dateien (5 Go + CHANGELOG), gofmt -l leer, go vet 0, go test ./internal/operator -race -count=1 0 (12 Tests, 49 PASS inkl. Subtests), go test ./... -race 0, go build 0, check-docs --strict 0, doctor 0 (45 ok/47 Warnungen/0 Fehler), bats tests/unit 6/6 0. Lint-Fixes verifiziert: resp.Body.Close per deferred discard in client.go:77 und operator_test.go:36; NewClient(nil) setzt http.Client{Timeout: 30s}; 64-KiB-Response-Limit (LimitReader maxResponseBytes+1, >64 KiB -> ErrUnavailable) und TestClientResponseBound weiter gruen. TDD/Fixes: c27bdbb vor c83a57d; 76819f2 vor e0aaf92; f6be7ee vor baf9463. Logs: /tmp/opencode/validator-logs/t343-r3-*.log

---

author: judge
created: 2026-12-28T15:26:43Z

---

Judge (final): pass. AC #1-#4 weiterhin erfuellt; errcheck-Fix operator_test.go:36, client.go:46-49 30s-Timeout, :77 errcheck. Scope 6 Dateien, Spec-Refs architecture.md 4.1/4.2 + ADR-011 + SPECS FR-035/036 vorhanden, Status In Progress plausibel, keine fremden Aenderungen. Test-Gate PASS.

---

author: warden
created: 2026-12-28T15:31:09Z

---

Devil: pass. Tried to break the change: 64 KiB+1 body -> 413 INVALID_REQUEST; div-by-zero -> 400 DIVISION_BY_ZERO; zero/non-integer/101-digit operands -> INVALID_OPERAND; malformed/missing/numeric-typed JSON -> INVALID_REQUEST; wrong method -> 405; unknown path/trailing slash -> 404; POST+HEAD /health -> 405. Limits via LimitReader + ReadHeaderTimeout 5s/ReadTimeout 10s/WriteTimeout 10s/IdleTimeout 60s. No break found.

---

author: warden
created: 2026-12-28T15:31:09Z

---

Review: pass. Bug/Risk/Scale/Missing Test/Speed/Lean: no blocking findings. Bounds enforced (operator.go:16, client.go:19); stateless handler, go test -race green; table-driven httptest covers error paths. Non-blocking: errorCode default duplicates INVALID_OPERAND (operator.go:88, harmless); detail leaks 'calc:' prefix (operator.go:78).

---

author: validator
created: 2026-12-28T15:32:58Z

---

Test-Gate Nachpruefung Doku-Commit b5a72bb: PASS. HEAD b5a72bb, Worktree sauber; Scope 8 Dateien inkl. README.md und docs/architecture.md; diff --check leer (0); check-docs --strict 0 (469 Links ok); doctor 0 (45 ok, 47 Warnungen, 0 Fehler); bats tests/unit 6/6 0; go test ./... -race -count=1 0; go vet ./... 0; gofmt -l leer. Logs: /tmp/opencode/validator-logs/t343-r4-*.log

---

author: warden
created: 2026-12-28T15:33:26Z

---

Documentation: pass. CHANGELOG.md bullet under Unreleased/Added lists operator endpoints, 64 KiB body limit, all five error codes and Client/RemoteError/ErrUnavailable correctly. README.md M13 status is accurate (core + operator service recreated). docs/architecture.md 4.1 matches implementation (endpoints, codes incl. NOT_FOUND/METHOD_NOT_ALLOWED, 64 KiB request limit); 4.2 already documents 64 KiB response limit and ErrUnavailable. SECURITY.md unchanged: operator adds no secrets/auth surface; placeholders remain pending first release. No invented statements.

---

author: orchestrator
created: 2026-12-28T15:35:26Z

---

Closed: PR #155 merged (merge commit 9216890, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: c27bdbb prover tests, c83a57d smith implementation, faf9959 CHANGELOG, 76819f2 prover response-bound test, e0aaf92 F1 client response bound, f6be7ee prover errcheck fix, caf... baf9463 smith errcheck + 30s default timeout, b5a72bb governance README/architecture docs. Gates: Test PASS (validator, final b5a72bb), Judge PASS (final), Devil PASS, Review PASS (warden fallback), Documentation PASS (warden fallback; chronicler had no backlog write). Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green; acceptance/CodeQL skipped.

---
<!-- COMMENTS:END -->
