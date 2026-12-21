---
id: TASK-6.2
title: '[service] Operator HTTP/JSON service'
status: Done
assignee:
  - '@smith'
created_date: '2026-12-21 00:33'
updated_date: '2026-12-21 00:51'
labels: []
milestone: m-5
dependencies: []
parent_task_id: TASK-6
type: feature
ordinal: 63000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
internal/operator + cmd/operator, Routen /add /sub /mul /div (POST JSON {left,right} → {result} oder Fehlerobjekt), nutzt internal/calc, eigener Health-Endpunkt.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Unit-Tests grün, Vertrag dokumentiert
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @backlog
created: 2026-12-21 00:51
---
Done. PRs #56-#59 (Operator-Service healthy). Unit-Tests grün, Vertrag dokumentiert.
---
<!-- COMMENTS:END -->
