---
id: TASK-8.5
title: '[test] Acceptance for the async path'
status: Done
assignee:
  - '@prover'
created_date: '2026-12-21 00:52'
updated_date: '2026-12-21 01:26'
labels: []
milestone: m-6
dependencies: []
parent_task_id: TASK-8
type: task
ordinal: 73000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Robot-Fall: 202, Polling bis done, Statusübergänge.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Robot-Akzeptanzfall prüft 202-Antwort und Polling bis done
- [ ] #2 Statusübergänge (pending->done) werden im Fall verifiziert
- [ ] #3 Fall ist in die Acceptance-Suite eingebunden
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-21 01:26
---
PRs #63, #65, #66; Abnahme Robot 7 PASS/2 SKIP, DB done|5, Redis-Streams; ADR-012
---
<!-- COMMENTS:END -->
