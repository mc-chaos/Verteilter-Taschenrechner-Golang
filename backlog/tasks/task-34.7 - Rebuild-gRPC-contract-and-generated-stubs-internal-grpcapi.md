---
id: TASK-34.7
title: Rebuild gRPC contract and generated stubs internal/grpcapi
status: Done
assignee:
  - smith
created_date: '2026-12-28T19:54:06Z'
updated_date: '2026-12-28T20:24:46Z'
field_updated_at:
  status: '2026-12-28T20:24:46.442Z'
  content: '2026-12-28T20:24:46.442Z'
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
  - at: '2026-12-28T19:56:31Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T20:24:46Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 7: recreate internal/grpcapi/calculator.proto and generated Go stubs for Calculator.SubmitCalculation per ADR-014 and SPECS 7.2. TDD: prover writes red contract tests first; smith adds proto and generated stubs using the project-local .tools/bin protoc toolchain.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/grpcapi/calculator.proto defines the unary Calculator.SubmitCalculation RPC with required operator left right and optional owner_sub owner_name plus an acceptance response carrying accepted and calculation_id only
- [x] #2 Generated Go stubs under internal/grpcapi match the proto and are reproducible with the project-local .tools/bin protoc and protoc-gen-go toolchain documented in docs/tools.md
- [x] #3 Unit tests verify protobuf round-trip field presence and the absence of any arithmetic result field; go test ./internal/grpcapi -race and go build ./... pass
- [x] #4 CHANGELOG and docs are updated; Test Judge Devil Review and Documentation gates are green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.7-grpcapi Branch M13/task-34.7-grpcapi from main. 2. prover: red contract tests. 3. smith: proto + generated stubs. 4. chronicler docs; gates Test -> Judge -> Devil -> Review -> Documentation; PR and merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T19:56:31Z

---

Start: Worktree worktrees/M13/task-34.7-grpcapi, Branch M13/task-34.7-grpcapi auf main b24bb42. TDD: prover schreibt rote Vertragstests; smith erstellt internal/grpcapi/calculator.proto und generierte Go-Stubs mit .tools/bin/protoc.

---

author: validator
created: 2026-12-28T20:11:11Z

---

Test-Gate (HEAD 0595613): PASS — Worktree clean; Commits 525eea5/47f6d33 (Tests) vor b3085b3 (Proto/Stubs), 0595613 (Docs); Diff nur 9 erwartete Dateien, diff --check 0. gofmt/vet/build/go test ./internal/grpcapi -race (4 Tests, 8 PASS inkl. Subtests)/go test ./... -race = 0. Protoc-Regeneration (libprotoc 37.1) diff gegen calculator.pb.go und calculator_grpc.pb.go = 0. check-docs --strict 0, doctor 0 Fehler, bats tests/unit 6/6 = 0. Protokoll: Calculator.SubmitCalculation unär; Request operator/left/right + owner_sub/owner_name; Response nur accepted/calculation_id.

---

author: warden
created: 2026-12-28T20:13:02Z

---

Devil (R1 @0595613): fail — F1 calculator.proto:15-16 owner_sub/owner_name are plain proto3 scalars (no 'optional' keyword); generated calculator.pb.go exposes no HasOwnerSub/HasOwnerName, so presence is not tracked, contradicting SPECS 7.2 (docs/SPECS.md:255-256) and ADR-014 which label them optional. Reproducibility unverified: .tools/bin/protoc absent and header cites protoc v7.37.1.

---

author: warden
created: 2026-12-28T20:13:02Z

---

Review (R1 @0595613): pass — go test ./... -race -count=1 exit 0; go vet ./internal/grpcapi clean (no copylocks); tests meaningful (round-trip + descriptor + proto text); diff only the 9 expected files; TDD order test→impl→docs; no secrets. Non-blocking: descriptor test checks names/kinds, not field numbers.

---

author: warden
created: 2026-12-28T20:13:02Z

---

Documentation (R1 @0595613): pass — docs/tools.md toolchain rows and regeneration block version-free and correct; CHANGELOG Added bullet present; README rebuild sentence consistent; SPECS 7.2/ADR-014 match the proto.

---

author: validator
created: 2026-12-28T20:17:45Z

---

Test-Gate final (HEAD eb21ea0, F1 optional owner fields): PASS — Worktree clean; nur 9 erwartete Dateien, diff --check 0. gofmt/vet/build 0; go test ./internal/grpcapi -race -count=1 0 (4 Testfunktionen, 8 PASS inkl. Subtests); go test ./... -race -count=1 0. Proto-Regeneration (libprotoc 37.1) RC 0; Diff calculator.pb.go und calculator_grpc.pb.go je 0. owner_sub/owner_name als optional string, Go *string mit Presence; HasPresence: Owner true, Operanden/Response false. TDD: eaeaccd Test vor eb21ea0 Impl; Docs 0595613 (CHANGELOG/README/docs/tools) vorhanden. check-docs --strict 0; doctor 0 (0 Fehler, 47 Warnungen); bats tests/unit 6/6 RC 0. Logs: /tmp/opencode/task-34.7-validator-final-2924745-1798488987

---

author: warden
created: 2026-12-28T20:18:56Z

---

Devil (R2 @eb21ea0): pass — F1 resolved: calculator.proto:15-16 now 'optional string owner_sub/owner_name'; calculator.pb.go uses *string with separate synthetic oneofs _owner_sub/_owner_name (H0/H1), GetOwner* nil-safe, no pointer/oneof pitfalls. HasPresence()=true for owner fields. Test strengthened (requires 'optional', proto.String presence, nil-invention check, descriptor presence), not weakened. R1 nebeneffort closed: .tools/bin present in project root; protoc 37.1, protoc-gen-go v1.36.12, protoc-gen-go-grpc 1.6.2 match headers; regeneration with '-I internal/grpcapi calculator.proto' is byte-identical.

---

author: warden
created: 2026-12-28T20:18:56Z

---

Review (R2 @eb21ea0): pass — go test ./... -race -count=1 exit 0; go vet ./internal/grpcapi clean (no copylocks); diff only the 3 expected files; TDD order test(eaeaccd)->impl(eb21ea0); tests meaningful; no secrets.

---

author: warden
created: 2026-12-28T20:18:56Z

---

Documentation (R2 @eb21ea0): fail — F2 docs/tools.md:60-68 regeneration command is not reproducible: running it from repo root with 'internal/grpcapi/calculator.proto' (no -I) emits source 'internal/grpcapi/calculator.proto' and symbols File_internal_grpcapi_calculator_proto, differing from committed stubs (source 'calculator.proto'). Reproduced: repo-root invocation -> non-zero diff; '-I internal/grpcapi' + 'calculator.proto' -> byte-identical. Docs must match the actual invocation. CHANGELOG/README unchanged and still accurate.

---

author: validator
created: 2026-12-28T20:22:14Z

---

Test-Gate final (HEAD 1d55a67, F2 docs command): PASS — Worktree clean; Diff nur 9 erwartete Dateien; diff --check 0. Doku-Kommando aus docs/tools.md in Temp-Root (/tmp/opencode/task-34.7-validator-doc) exakt reproduziert: RC 0, Diffs calculator.pb.go und calculator_grpc.pb.go je 0. gofmt/vet/build 0; go test ./internal/grpcapi -race -count=1 0 (4 Testfunktionen, 8 PASS inkl. Subtests); go test ./... -race -count=1 0. check-docs --strict 0; doctor 0 (0 Fehler, 47 Warnungen); bats tests/unit 6/6 RC 0. Logs: /tmp/opencode/task-34.7-validator-doc-logs-3004036-1798489297

---

author: warden
created: 2026-12-28T20:23:15Z

---

Devil (R3 @1d55a67): pass — F1/F2 unverändert behoben; kein neues Finding. Gesamtstand aus R2 konsistent (optional Presence via *string, separate Synthetic-Oneofs, Toolchain .tools/bin).

---

author: warden
created: 2026-12-28T20:23:15Z

---

Review (R3 @1d55a67): pass — go test ./... -race -count=1 exit 0; go vet ./internal/grpcapi clean; Diff nur docs/tools.md (erwartet); keine Secrets; keine neuen Bugs.

---

author: warden
created: 2026-12-28T20:23:15Z

---

Documentation (R3 @1d55a67): pass — F2 behoben. Dokumentierter Befehl (docs/tools.md:63-69: -I internal/grpcapi, --go_out=internal/grpcapi, --go-grpc_out=internal/grpcapi, source_relative, calculator.proto) reproduziert byte-identisch (PB MATCH, GRPC MATCH, PROTOC exit 0); CHANGELOG/README unverändert und weiter konsistent.

---

author: judge
created: 2026-12-28T20:24:19Z

---

Judge final @1d55a67: pass — AC#1 proto Calculator.SubmitCalculation unär, operator/left/right required, owner_sub/owner_name optional (optional string, Presence *string), Response nur accepted/calculation_id (calculator.proto:7-22). AC#2 Stubs match proto, Reproduktion .tools/bin (protoc 37.1/protoc-gen-go 1.36.12/go-grpc 1.6.2) diff 0. AC#3 contract_test.go 4 Tests/8 PASS, go test ./internal/grpcapi -race + go build ./... grün. AC#4 CHANGELOG/README/docs/tools aktualisiert; Test-Gate final PASS, Devil/Review/Doc R3 pass, F1/F2 behoben, PR #163 Checks grün. Diff nur 9 erwartete Dateien, Status In Progress, TDD-Reihenfolge korrekt.

---

author: orchestrator
created: 2026-12-28T20:24:46Z

---

Closed: PR #163 merged (merge commit 027ad23, 2026-12-28T20:24:32Z). Worktree/branch removed, main synced (origin/main...main 0 0). Commits: 525eea5 prover contract tests, 47f6d33 prover test fix, b3085b3 smith proto+generated stubs (.tools/bin toolchain, grpc v1.86.0/protobuf v1.36.12), 0595613 governance docs (CHANGELOG, README, docs/tools), eaeaccd prover optional-owner tests (F1), eb21ea0 smith optional owner fields with presence, 1d55a67 governance docs regeneration command (F2). Gates: Test-Gate final PASS @1d55a67 (4 tests/8 PASS, go test ./... -race, proto regeneration diff 0), Judge final PASS, Devil/Review/Documentation R3 PASS @1d55a67. Required PR checks green (Analyze go/python, Dependency Review, hooks, lint, test); acceptance/CodeQL skipped.

---
<!-- COMMENTS:END -->
