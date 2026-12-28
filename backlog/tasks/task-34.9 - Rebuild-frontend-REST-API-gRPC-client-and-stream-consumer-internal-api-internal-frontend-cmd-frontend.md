---
id: TASK-34.9
title: >-
  Rebuild frontend REST API gRPC client and stream consumer internal/api
  internal/frontend cmd/frontend
status: To Do
assignee:
  - smith
created_date: '2026-12-28T19:54:14Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 9: recreate the frontend REST/JSON API core (calculate and result endpoints result stream consumer XREAD BLOCK 5000 health aggregation read-only history query and session seam) per rest.yaml architecture and SPECS. TDD: prover writes red tests first; smith implements internal/api internal/frontend and cmd/frontend without real external services.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 internal/api serves POST /api/calculate GET /api/results/{id} GET /api/history and GET /api/health per docs/specs/rest.yaml with the shared {detail code} error shape and stable codes from SPECS 7.5
- [ ] #2 Frontend calls SubmitCalculation over gRPC/TLS using BACKEND_GRPC_ADDR BACKEND_GRPC_TLS_CA and BACKEND_GRPC_TLS_SERVER_NAME and maps invalid_argument to 400 INVALID_OPERAND resource_exhausted to 503 OVERLOADED and other status or connection errors to 503 UNAVAILABLE; valid requests return 202 with calculation_id and request bodies are bounded to 64 KiB
- [ ] #3 GET /api/results/{id} consumes the result stream with XREAD BLOCK 5000 using FRONTEND_RESULT_STREAM with fallback RESULT_STREAM default results filters by calculation_id and status ignores job entries and returns 200 for done/error/timeout 404 NOT_FOUND or 504 TIMEOUT within the 5 s waiting window; GET /api/health aggregates frontend backend PostgreSQL and Redis with 200 or 503
- [ ] #4 Protected /api/* endpoints except /api/health require an authenticated identity through an injected session seam returning 401 UNAUTHENTICATED when missing; GET /api/history reads the caller history newest first at most 10 entries through the read-only PostgreSQL role via store; tests cover all endpoints error mappings and health without external services; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.9-frontend Branch M13/task-34.9-frontend from main. 2. prover: red tests with fake backend gRPC stream store plain. 3. smith: internal/api internal/frontend cmd/frontend. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
