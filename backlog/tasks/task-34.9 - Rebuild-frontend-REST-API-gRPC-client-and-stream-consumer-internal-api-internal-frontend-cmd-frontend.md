---
id: TASK-34.9
title: >-
  Rebuild frontend REST API gRPC client and stream consumer internal/api
  internal/frontend cmd/frontend
status: Done
assignee:
  - smith
created_date: '2026-12-28T19:54:14Z'
updated_date: '2026-12-28T22:15:38Z'
field_updated_at:
  status: '2026-12-28T22:15:38.178Z'
  content: '2026-12-28T22:15:38.178Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.8
  - TASK-34.4
  - TASK-34.5
references:
  - docs/specs/rest.yaml
  - docs/SPECS.md#71-public-restjson-api
  - docs/SPECS.md#75-error-and-status-model
  - docs/architecture.md
  - docs/adr/ADR-014-grpc-between-frontend-and-backend.md
parent_task_id: TASK-34
type: feature
ordinal: 119000
workflow_history:
  - at: '2026-12-28T19:54:15Z'
    status: To Do
  - at: '2026-12-28T21:35:29Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T22:15:38Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 9: recreate the frontend REST/JSON API core (calculate and result endpoints result stream consumer XREAD BLOCK 5000 health aggregation read-only history query and session seam) per rest.yaml architecture and SPECS. TDD: prover writes red tests first; smith implements internal/api internal/frontend and cmd/frontend without real external services.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/api serves POST /api/calculate GET /api/results/{id} GET /api/history and GET /api/health per docs/specs/rest.yaml with the shared {detail code} error shape and stable codes from SPECS 7.5
- [x] #2 Frontend calls SubmitCalculation over gRPC/TLS using BACKEND_GRPC_ADDR BACKEND_GRPC_TLS_CA and BACKEND_GRPC_TLS_SERVER_NAME and maps invalid_argument to 400 INVALID_OPERAND resource_exhausted to 503 OVERLOADED and other status or connection errors to 503 UNAVAILABLE; valid requests return 202 with calculation_id and request bodies are bounded to 64 KiB
- [x] #3 GET /api/results/{id} consumes the result stream with XREAD BLOCK 5000 using FRONTEND_RESULT_STREAM with fallback RESULT_STREAM default results filters by calculation_id and status ignores job entries and returns 200 for done/error/timeout 404 NOT_FOUND or 504 TIMEOUT within the 5 s waiting window; GET /api/health aggregates frontend backend PostgreSQL and Redis with 200 or 503
- [x] #4 Protected /api/* endpoints except /api/health require an authenticated identity through an injected session seam returning 401 UNAUTHENTICATED when missing; GET /api/history reads the caller history newest first at most 10 entries through the read-only PostgreSQL role via store; tests cover all endpoints error mappings and health without external services; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.9-frontend Branch M13/task-34.9-frontend from main. 2. prover: red tests with fake backend gRPC stream store plain. 3. smith: internal/api internal/frontend cmd/frontend. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T21:35:29Z

---

Start: Worktree worktrees/M13/task-34.9-frontend, Branch M13/task-34.9-frontend von main c3ff4b8. Prover schreibt zuerst RED-Tests fuer internal/api, internal/frontend, cmd/frontend (REST endpoints, gRPC error mapping, result stream XREAD BLOCK 5000, health aggregation, session seam/history).

---

author: validator
created: 2026-12-28T22:00:09Z

---

Test-Gate (HEAD 397bce0): FAIL — gofmt/vet/build/docs/doctor/bats/Lint(0) grün; 107 fokussierte Tests grün; Stress go test ./internal/api ./internal/frontend -race -count=20 rot: TestWaitResultWindowExpires flaky (results_test.go:335 i/o timeout statt ErrResultTimeout). Logs: /tmp/opencode/task-34.9/

---

author: warden
created: 2026-12-28T22:04:45Z

---

Devil (R1 @397bce0): fail — F1 internal/frontend/results_test.go:335 / internal/stream/stream.go:294: XREAD BLOCK 5000 equals the 5s ctx window; when the read deadline fires before ctx.Err() is set, WaitResult returns raw i/o timeout and internal/api/router.go:207 answers 500 INTERNAL_ERROR instead of 504 TIMEOUT (AC#3). Reproduced: go test ./internal/frontend -race -count=20 -run TestWaitResultWindowExpires -> 2 FAILs.

---

author: warden
created: 2026-12-28T22:04:45Z

---

Review (R1 @397bce0): fail — one concrete defect: WaitResult (internal/frontend/results.go:52-56) only maps ctx.Err() to ErrResultTimeout; the boundary race with XREAD BLOCK 5000 and the 5s window (router.go:199) yields a raw read error, so router.go:207 emits 500 not 504. Fix: set resultWaitWindow > DefaultReadBlock or map deadline/timeout read errors to ErrResultTimeout. TLS, error mapping, body limit, session seam, health and history correct; tests substantive (TLS CA/ServerName tests present).

---

author: warden
created: 2026-12-28T22:04:45Z

---

Documentation (R1 @397bce0): pass — CHANGELOG/README/SPECS/architecture/rest.yaml consistent with code and AC; scripts/check-docs.sh --strict exit 0 (471 links/anchors valid); 413 body-limit doc added.

---

author: warden
created: 2026-12-28T22:10:26Z

---

Devil (R2 @ee631c6): pass — F1 behoben. isTimeout (results.go:79) mappt context.DeadlineExceeded, os.ErrDeadlineExceeded und net.Error.Timeout() auf ErrResultTimeout; Protocol-Fehler (-ERR reply) tragen keinen Timeout und bleiben roh (TestWaitResultReadError gruen). Keine neuen Findings.

---

author: warden
created: 2026-12-28T22:10:26Z

---

Review (R2 @ee631c6): pass — Semantik korrekt: einziger Read-Deadline im Stream-Client ist ctx.Deadline, daher ist jedes net.Timeout im WaitResult der Deadlines; Router-500-Fall fuer echte Fehler bleibt. Kein busy-loop/retry-Regression, Tests unveraendert (keine Schwächung). go test ./... -race -count=1=0; go test ./internal/frontend -race -count=30 -run TestWaitResultWindowExpires=0; go vet=0.

---

author: warden
created: 2026-12-28T22:10:26Z

---

Documentation (R2 @ee631c6): pass — CHANGELOG/README/SPECS/architecture/rest.yaml unveraendert und konsistent; check-docs.sh --strict=0 (471 Links/Anker).

---

author: validator
created: 2026-12-28T22:11:03Z

---

Test-Gate (HEAD ee631c6, F1 Timeout-Mapping): PASS — Diff 397bce0..HEAD nur internal/frontend/results.go (+16/-1), Tests unverändert; gofmt/vet/build 0; 107 fokussierte Tests, go test ./... ok (13 Pakete); Stress -race -count=20 ok; TestWaitResultWindowExpires -count=50 ok; Lint 0 Issues; check-docs/doctor/bats 6/6 ok; 504/TIMEOUT + 500/INTERNAL_ERROR + read error abgedeckt. Logs: /tmp/opencode/task-34.9-r2/

---

author: judge
created: 2026-12-28T22:15:06Z

---

Judge @ee631c6: pass — AC#1-#4 am HEAD belegt. AC#1: Routen /api/calculate|results/{id}|history|health (router.go:92-95), {detail,code} + stabile Codes (router.go:73-76, rest.yaml, SPECS 7.5). AC#2: gRPC/TLS BACKEND_GRPC_ADDR/CA/SERVER_NAME (grpc.go:59-84, main.go:50-56), Mapping 400 INVALID_OPERAND/503 OVERLOADED/503 UNAVAILABLE (grpc.go:119-124), 202+calculation_id (router.go:144), 64KiB/413 (router.go:80,318-329). AC#3: XREAD BLOCK 5000 (stream.go:26), FRONTEND_RESULT_STREAM→RESULT_STREAM→results (main.go:63-66), Filter + Job-Ignore (results.go:61,103), 200/404/504 im 5s-Fenster (router.go:84,199-208), Health 200/503 (router.go:260-291). AC#4: Session-Seam 401 außer /api/health (router.go:295-302), History newest-first max 10 (router.go:234-239, store.go:168-171). Tests ohne externe Dienste; go test ./... 13 Pakete ok. TDD-Reihenfolge (362365c→5609efb→397bce0→ee631c6) + Diff 13 Dateien bestätigt. Test-Gate/Warden R2 pass, F1 behoben. Merge/Sync/Cleanup/Done/Report = Nachbedingung.

---

author: orchestrator
created: 2026-12-28T22:15:38Z

---

Closed: PR #169 merged (merge commit be1b2daa87ffea7afc2f09625b2dec81be5801c3, 2026-12-28T22:15:25Z). Worktree worktrees/M13/task-34.9-frontend and branch M13/task-34.9-frontend removed (remote deleted); main synced origin/main...main 0 0. Commits: 362365c prover red tests, 5609efb smith implementation, 397bce0 governance docs (CHANGELOG/README/SPECS/architecture/rest.yaml), ee631c6 smith F1 timeout mapping fix. Gates final @ee631c6: Test-Gate R2 PASS (107 focused tests, go test ./... -race 0, stress api/frontend -race -count=20 0, TestWaitResultWindowExpires -count=50 0, golangci-lint 0 issues, check-docs strict 0/471 links, doctor 0 errors, bats 6/6), Warden R2 Devil/Review/Documentation PASS (R1 F1 timeout mapped to ErrResultTimeout resolved), Judge PASS. PR #169 required checks green (lint, test, hooks, Analyze go/python, Dependency Review; acceptance/CodeQL skipped).

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Implemented internal/api, internal/frontend and cmd/frontend for M13 Restart v2: REST endpoints POST /api/calculate, GET /api/results/{id}, GET /api/history, GET /api/health per docs/specs/rest.yaml with {detail,code} error shape and stable SPECS 7.5 codes, 64 KiB body limit (413); TLS gRPC SubmitCalculation client with BACKEND_GRPC_ADDR/BACKEND_GRPC_TLS_CA/BACKEND_GRPC_TLS_SERVER_NAME and 400/503/503 mapping, 202 with calculation_id; Redis result stream consumer XREAD BLOCK 5000 with FRONTEND_RESULT_STREAM fallback RESULT_STREAM default results, filter/ignore jobs, 200 done/error/timeout, 404 NOT_FOUND, 504 TIMEOUT; aggregated health 200/503; session seam 401 UNAUTHENTICATED except health; history newest-first max 10 via read-only store. Tests: 107 focused tests without external services; race/stress 20x and timeout window 50x stable; go test ./... -race passes. Gates: Test R2 PASS, Warden R2 Devil/Review/Documentation PASS, Judge PASS @ee631c6; PR #169 merged (be1b2da), sync 0 0, cleanup done. Risks/follow-ups: none; F1 timeout mapping resolved.
<!-- SECTION:FINAL_SUMMARY:END -->
