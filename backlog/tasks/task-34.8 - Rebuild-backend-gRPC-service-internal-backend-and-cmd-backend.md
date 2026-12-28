---
id: TASK-34.8
title: Rebuild backend gRPC service internal/backend and cmd/backend
status: Done
assignee:
  - smith
created_date: '2026-12-28T19:54:10Z'
updated_date: '2026-12-28T21:33:50Z'
field_updated_at:
  status: '2026-12-28T21:33:50.840Z'
  content: '2026-12-28T21:33:50.840Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.7
  - TASK-34.4
  - TASK-34.5
references:
  - docs/architecture.md
  - docs/SPECS.md#72-internal-grpc-interface
  - docs/SPECS.md#75-error-and-status-model
  - docs/adr/ADR-014-grpc-between-frontend-and-backend.md
  - docs/adr/ADR-012-async-calculation-split.md
parent_task_id: TASK-34
type: feature
ordinal: 118000
workflow_history:
  - at: '2026-12-28T19:54:10Z'
    status: To Do
  - at: '2026-12-28T20:36:27Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T21:33:50Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 8: recreate the backend service with TLS gRPC server 64 KiB limit input validation persistence before queueing queue producer backpressure and HTTP health endpoint per docs/architecture.md and SPECS FR-010/FR-011/FR-012/FR-018/FR-019/FR-021/FR-022. TDD: prover writes red tests first; smith implements internal/backend and cmd/backend.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 cmd/backend serves Calculator.SubmitCalculation over TLS on BACKEND_GRPC_ADDR default :8083 with runtime-generated certificates at BACKEND_GRPC_TLS_CERT KEY and CA paths under /run/grpc-tls and enforces MaxRecvMsgSize 64 KiB
- [x] #2 SubmitCalculation validates operator and operands (at most 100 digits and non-zero) before any side effect; invalid input returns invalid_argument with no row and no job; valid input inserts pending via store then publishes a job to CALCULATION_STREAM default calculations and returns accepted with calculation_id only
- [x] #3 Backpressure limits 16 concurrent and 128 waiting jobs via BACKEND_MAX_CONCURRENT and BACKEND_MAX_WAITING returns resource_exhausted; store or publish failures return internal; HTTP health endpoint on :8081 checks PostgreSQL and Redis; shutdown is graceful and env validation is documented
- [x] #4 Tests cover validation error mapping TLS size limit backpressure persistence-before-queue health and env parsing without external services; go test ./... -race passes; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.8-backend Branch M13/task-34.8-backend from main. 2. prover: red unit tests with fakes. 3. smith: internal/backend and cmd/backend. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T20:36:27Z

---

Start: Worktree worktrees/M13/task-34.8-backend, Branch M13/task-34.8-backend von main 4ada952. Prover schreibt zuerst RED-Tests fuer internal/backend und cmd/backend (Validierung, TLS/64KiB-Limit, Backpressure, Persistenz-vor-Queue, Health, Env-Parsing).

---

author: validator
created: 2026-12-28T21:18:54Z

---

Test-Gate (HEAD 72e262e): PASS. gofmt/vet/build/diff-check 0; focused backend+cmd -race 35 Tests PASS; go test ./... -race 0; stress internal/backend -race -count=20 0; check-docs --strict 0; doctor 0 (0 Fehler, backlog-CLI im PATH); bats 6/6; TDD-Reihenfolge f29822b->874afdd->2ff57df->72e262e belegt, keine Test-Schwaechungen; 16 Dateien, +1981/-3. Logs: /tmp/opencode/task-34.8-logs/

---

author: warden
created: 2026-12-28T21:23:23Z

---

Devil (R1 @72e262e): pass. Validierung vor jeder Nebenwirkung (service.go:53), persist-vor-queue (service.go:87,100), Backpressure korrekt mit Freigabe bei Fehler/Cancel (service.go:65 defer release; limiter.go:45-74), Fehlermapping invalid_argument/resource_exhausted/internal, graceful shutdown (server.go:36-46), kein Klartextfallback (nil-TLS nur im Test). Kein funktionaler Defekt.

---

author: warden
created: 2026-12-28T21:23:23Z

---

Review (R1 @72e262e): fail. F1: privater EC-Schluessel wird mit 0o644 geschrieben (tls.go:104 writePEM) - weltlesbar; Fix: Key mit 0o600. F2 (minor): LoadServerTLS setzt MinVersion nicht explizit, Go 1.27-Default TLS1.2 ist ok. F3 (minor): PG-Health-Ping ohne Deadline (health.go:18, main.go:143) kann haengen; Redis-Checker hat 2s-Timeout.

---

author: warden
created: 2026-12-28T21:23:23Z

---

Documentation (R1 @72e262e): pass. CHANGELOG/README/SPECS/architecture konsistent mit Code und AC #1-#4; Env-Validierung dokumentiert (SPECS 7.2, architecture 4.1); check-docs.sh --strict Exit 0. Note: architecture 5.1 zaehlt operator/operands als Felder, Code legt sie in payload-JSON ab (konsistent mit worker.ProcessJob).

---

author: validator
created: 2026-12-28T21:29:48Z

---

Test-Gate (HEAD 91921ce, F1-F3+Lint): PASS. Diff 72e262e..91921ce nur tls.go+main.go (2 Dateien, +32/-14); Status leer; diff-check 0; gofmt/vet/build 0; golangci-lint 0 Issues; focused -race 35 PASS/0 FAIL; go test ./... -race 0; Stress -count=20 0; check-docs --strict 0; doctor 0 (45 ok, 0 Fehler); bats 6/6. 0o600 fuer Key, TLS1.2 MinVersion, PG-Ping-Timeout (Default 2s) im Code; keine Testaenderungen nach f29822b ausser 874afdd. Logs: /tmp/opencode/task-34.8-logs2/

---

author: warden
created: 2026-12-28T21:31:06Z

---

Devil (R2 @91921ce): pass. Kein neuer funktionaler Defekt; Fixes korrekt und rueckwirkungsfrei.

---

author: warden
created: 2026-12-28T21:31:06Z

---

Review (R2 @91921ce): pass. F1 behoben (Key 0o600, Certs 0o644, writePEM mit Mode-Param); F2 behoben (MinVersion TLS1.2); F3 behoben (postgresChecker 2s-Timeout + defer cancel, kein Leak). serverKey.Bytes() liefert validen Schluessel - LoadX509KeyPair und TLS-Handshake gruen. Keine Test-Schwaechung (keine _test.go geaendert).

---

author: warden
created: 2026-12-28T21:31:06Z

---

Documentation (R2 @91921ce): pass. Docs unveraendert und weiter konsistent; check-docs.sh --strict Exit 0.

---

author: judge
created: 2026-12-28T21:33:24Z

---

Judge @91921ce: pass. AC #1-#4 belegt: TLS-gRPC :8083 + Runtime-Zertifikate /run/grpc-tls + 64KiB MaxRecvMsgSize (main.go:54-58, server.go:17/24, tls.go); Validierung vor Nebenwirkung, persist-vor-queue, CALCULATION_STREAM default calculations, accepted+calculation_id (service.go:53/87/100/107-110); Backpressure 16/128 + resource_exhausted + internal-Mapping + Health :8081 (PG+Redis) + graceful shutdown + Env-Validierung dokumentiert (architecture.md:121-127, SPECS.md:269-274); Tests ohne externe Dienste, go test ./... -race und Stress/Lint/check-docs/doctor/bats gruen; CHANGELOG/Docs aktualisiert. Gates final gruen, F1-F3 resolved, keine Test-Schwaechung, TDD-Reihenfolge bestaetigt. Offenheit (kein expliziter Test Key-Mode/MinVersion/PG-Timeout) nicht AC-relevant und akzeptabel; Post-Merge-Schritte sind Nachbedingung.

---

author: orchestrator
created: 2026-12-28T21:33:50Z

---

Closed: PR #167 merged (merge commit e0b39b0b2702a792318bc2c22a194c67b05f3f56, 2026-12-28T21:33:35Z). Worktree worktrees/M13/task-34.8-backend and branch M13/task-34.8-backend removed (remote deleted); main synced origin/main...main 0 0. Commits: f29822b prover red tests, 874afdd prover limiter test race fix, 2ff57df smith implementation, 72e262e governance docs (CHANGELOG/README/SPECS/architecture), 91921ce smith F1-F3 + lint fixes. Gates final @91921ce: Test-Gate R2 PASS (35 backend/cmd tests, golangci-lint 0 issues, go test ./... -race, stress -count=20, check-docs strict 0, doctor 0 errors, bats 6/6), Warden R2 Devil/Review/Documentation PASS (R1 F1 key 0600, F2 TLS min version, F3 PG ping timeout resolved), Judge PASS. PR #167 required checks green (hooks, lint, test, Analyze go/python, Dependency Review; acceptance/CodeQL skipped).

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Implemented internal/backend and cmd/backend for M13 Restart v2: TLS gRPC SubmitCalculation on BACKEND_GRPC_ADDR default :8083 with runtime-generated certs in /run/grpc-tls (0600 keys, TLS min 1.2) and 64 KiB MaxRecvMsgSize; validation (operator, <=100 digits, non-zero) before side effects; store pending before CALCULATION_STREAM publish (default calculations); accepted+calculation_id only; backpressure 16 concurrent/128 waiting via BACKEND_MAX_CONCURRENT/BACKEND_MAX_WAITING with resource_exhausted; internal on store/publish failures; HTTP health :8081 checks PostgreSQL and Redis with timeouts; graceful shutdown; env validation documented. Tests: 35 in internal/backend + cmd/backend without external services, race stress 20x, full go test ./... -race pass. Gates: Test R2 PASS, Devil/Review/Documentation R2 PASS, Judge PASS @91921ce; PR #167 merged (e0b39b0), sync 0 0, cleanup done. Risks/follow-ups: none; lint QF1008/SA1019 and F1-F3 resolved.
<!-- SECTION:FINAL_SUMMARY:END -->
