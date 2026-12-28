---
id: TASK-34.11
title: Rebuild bilingual WebUI static assets webui
status: To Do
assignee:
  - warden
created_date: '2026-12-28T19:54:22Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.9
  - TASK-34.10
references:
  - docs/SPECS.md#4-functional-requirements
  - docs/architecture.md
  - docs/abnahme.md
  - docs/adr/ADR-005-static-webui-nginx.md
parent_task_id: TASK-34
type: feature
ordinal: 121000
workflow_history:
  - at: '2026-12-28T19:54:23Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 11: recreate the static bilingual WebUI under webui/ (index.html styles.css app.js) with login gate calculator form polling timeout overload error states history view EN/DE toggle and trace id adoption per SPECS FR-016 FR-032 ADR-005 and abnahme AB1/AB2. TDD: prover writes red UI logic tests first; warden implements assets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 webui/ serves the WebUI assets with English default German toggle persisted across reload and the project name in the header; every visible string is translated in both languages
- [ ] #2 The calculator form submits to /api/calculate and polls /api/results/{id} every 500 ms for at most 5 s then shows a timeout state; done and error responses overloaded 503 retry hint and validation errors are displayed in the selected language and history stays visible
- [ ] #3 The login gate calls /auth/login and checks /api/session hiding the calculator until a session exists; the history view loads /api/history including admin history; the page adopts the trace ID from data-trace-id or response headers and sends it with all API requests
- [ ] #4 Tests verify translation table polling timeout overload error rendering trace header adoption and login gate logic; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.11-webui Branch M13/task-34.11-webui from main. 2. prover: red JS/interface tests under tests/unit against webui contract. 3. warden: webui assets. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
