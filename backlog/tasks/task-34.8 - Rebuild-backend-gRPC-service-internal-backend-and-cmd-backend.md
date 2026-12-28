---
id: TASK-34.8
title: Rebuild backend gRPC service internal/backend and cmd/backend
status: To Do
assignee:
  - smith
created_date: '2026-12-28T19:54:10Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 8: recreate the backend service with TLS gRPC server 64 KiB limit input validation persistence before queueing queue producer backpressure and HTTP health endpoint per docs/architecture.md and SPECS FR-010/FR-011/FR-012/FR-018/FR-019/FR-021/FR-022. TDD: prover writes red tests first; smith implements internal/backend and cmd/backend.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 cmd/backend serves Calculator.SubmitCalculation over TLS on BACKEND_GRPC_ADDR default :8083 with runtime-generated certificates at BACKEND_GRPC_TLS_CERT KEY and CA paths under /run/grpc-tls and enforces MaxRecvMsgSize 64 KiB
- [ ] #2 SubmitCalculation validates operator and operands (at most 100 digits and non-zero) before any side effect; invalid input returns invalid_argument with no row and no job; valid input inserts pending via store then publishes a job to CALCULATION_STREAM default calculations and returns accepted with calculation_id only
- [ ] #3 Backpressure limits 16 concurrent and 128 waiting jobs via BACKEND_MAX_CONCURRENT and BACKEND_MAX_WAITING returns resource_exhausted; store or publish failures return internal; HTTP health endpoint on :8081 checks PostgreSQL and Redis; shutdown is graceful and env validation is documented
- [ ] #4 Tests cover validation error mapping TLS size limit backpressure persistence-before-queue health and env parsing without external services; go test ./... -race passes; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.8-backend Branch M13/task-34.8-backend from main. 2. prover: red unit tests with fakes. 3. smith: internal/backend and cmd/backend. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
