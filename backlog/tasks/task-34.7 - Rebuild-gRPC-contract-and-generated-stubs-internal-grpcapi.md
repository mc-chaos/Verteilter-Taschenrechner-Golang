---
id: TASK-34.7
title: Rebuild gRPC contract and generated stubs internal/grpcapi
status: To Do
assignee:
  - smith
created_date: '2026-12-28T19:54:06Z'
labels: []
milestone: m-13
dependencies: []
references:
  - docs/SPECS.md#72-internal-grpc-interface
  - docs/adr/ADR-014-grpc-between-frontend-and-backend.md
  - docs/architecture.md
  - docs/tools.md
parent_task_id: TASK-34
type: feature
ordinal: 117000
workflow_history:
  - at: '2026-12-28T19:54:06Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 7: recreate internal/grpcapi/calculator.proto and generated Go stubs for Calculator.SubmitCalculation per ADR-014 and SPECS 7.2. TDD: prover writes red contract tests first; smith adds proto and generated stubs using the project-local .tools/bin protoc toolchain.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 internal/grpcapi/calculator.proto defines the unary Calculator.SubmitCalculation RPC with required operator left right and optional owner_sub owner_name plus an acceptance response carrying accepted and calculation_id only
- [ ] #2 Generated Go stubs under internal/grpcapi match the proto and are reproducible with the project-local .tools/bin protoc and protoc-gen-go toolchain documented in docs/tools.md
- [ ] #3 Unit tests verify protobuf round-trip field presence and the absence of any arithmetic result field; go test ./internal/grpcapi -race and go build ./... pass
- [ ] #4 CHANGELOG and docs are updated; Test Judge Devil Review and Documentation gates are green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.7-grpcapi Branch M13/task-34.7-grpcapi from main. 2. prover: red contract tests. 3. smith: proto + generated stubs. 4. chronicler docs; gates Test -> Judge -> Devil -> Review -> Documentation; PR and merge.
<!-- SECTION:PLAN:END -->
