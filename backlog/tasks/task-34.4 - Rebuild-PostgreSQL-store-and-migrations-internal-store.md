---
id: TASK-34.4
title: Rebuild PostgreSQL store and migrations internal/store
status: To Do
assignee:
  - smith
created_date: '2026-12-28T15:19:54Z'
updated_date: '2026-12-28T15:20:01Z'
field_updated_at:
  content: '2026-12-28T15:20:01.544Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.2
references:
  - docs/architecture.md
  - docs/SPECS.md
  - docs/adr/ADR-004-postgres-history.md
parent_task_id: TASK-34
type: feature
ordinal: 114000
workflow_history:
  - at: '2026-12-28T15:19:54Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 3: recreate the PostgreSQL store and migration runner from docs/SPECS.md section 7.4, docs/architecture.md sections 4 and 6, and the persistence ADR. Prover writes red tests first; smith implements internal/store to green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 internal/store provides Postgres with New, Save, Result, UpdateResult, History, HistoryForOwner, AdminHistory, Prune and ErrNotFound plus Calculation struct
- [ ] #2 Embedded migrations under internal/store/migrations create the documented calculations schema including owner columns and status; Migrate applies new versions transactionally and is idempotent
- [ ] #3 Tests with a hand-written database/sql driver cover all store methods, retention per owner, migration ordering and error propagation; go test ./... -race passes
- [ ] #4 Docs/CHANGELOG updated and docs gates green
<!-- AC:END -->
