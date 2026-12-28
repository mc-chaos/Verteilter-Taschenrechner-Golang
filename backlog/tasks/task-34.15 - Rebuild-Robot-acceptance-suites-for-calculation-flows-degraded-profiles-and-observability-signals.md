---
id: TASK-34.15
title: >-
  Rebuild Robot acceptance suites for calculation flows degraded profiles and
  observability signals
status: To Do
assignee:
  - prover
created_date: '2026-12-28T19:54:38Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.14
references:
  - docs/abnahme.md
  - docs/testing.md
  - docs/robotframework-atdd.md
  - docs/SPECS.md#9-acceptance-criteria
parent_task_id: TASK-34
type: feature
ordinal: 125000
workflow_history:
  - at: '2026-12-28T19:54:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 15: recreate Robot Framework and Browser Library acceptance suites under tests/acceptance for AB1 calculation flows all operators seeded random inputs AB2 trace propagation AB3 observability checks i18n history health timeout and overload degraded profiles. Prover writes suites and runs them against the podman-compose stack; evidence documented.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 tests/acceptance contains Robot suites covering AB1: login and open WebUI entry point submit seeded random calculations for + - * / including negative result and truncating division compare independent expected results check history and record inputs expected actual TraceID
- [ ] #2 Suites cover AB2 trace id adoption from data-trace-id across requests AB3 health and observability signals bilingual EN/DE toggle persistence validation errors and history ordering
- [ ] #3 Degraded profiles timeout (RESULT_WAIT=0s FRONTEND_RESULT_STREAM=no-results) and overload (BACKEND_MAX_CONCURRENT=0) pass via scripts/acceptance.sh --degraded; no open findings
- [ ] #4 Test run evidence commands exit codes and reports are recorded; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.15-acceptance-core Branch M13/task-34.15-acceptance-core from main. 2. prover writes Robot suites and runs against stack. 3. Fix evidence. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
