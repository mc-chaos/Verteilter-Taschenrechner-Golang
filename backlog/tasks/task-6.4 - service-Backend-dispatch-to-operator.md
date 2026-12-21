---
id: TASK-6.4
title: '[service] Backend dispatch to operator'
status: Done
assignee:
  - '@smith'
created_date: '2026-12-21 00:34'
updated_date: '2026-12-21 00:51'
labels: []
milestone: m-5
dependencies:
  - TASK-6.2
parent_task_id: TASK-6
type: feature
ordinal: 65000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Dispatch-Seam im Backend durch HTTP-Client zum Operator-Service ersetzen (URL per Env, Timeout), Fehlerabbildung (Operator nicht erreichbar → Server-Fault).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Bestehende Backend-Tests angepasst/grün, neue Tests für Dispatch-Fehler
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @backlog
created: 2026-12-21 00:51
---
Done. PRs #56-#59. Backend-Dispatch per HTTP-Client zum Operator-Service, Fehlerabbildung umgesetzt.
---
<!-- COMMENTS:END -->
