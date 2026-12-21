---
id: TASK-8.3
title: '[async] Queue the calculation'
status: To Do
assignee:
  - '@smith'
created_date: '2026-12-21 00:52'
labels: []
milestone: m-6
dependencies: []
parent_task_id: TASK-8
type: feature
ordinal: 71000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Backend speichert pending und publiziert den Job; result-worker berechnet per Operator, aktualisiert done/error und publiziert das Ergebnis. Tests für die Statusübergänge.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Backend speichert Berechnung als pending und publiziert Job in den Stream
- [ ] #2 Result-Worker berechnet per Operator, aktualisiert Status done/error und publiziert Ergebnis
- [ ] #3 Tests decken Statusübergänge pending->done und pending->error ab
<!-- AC:END -->
