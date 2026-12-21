---
id: TASK-6.5
title: '[service] History worker with retention'
status: Done
assignee:
  - '@smith'
created_date: '2026-12-21 00:34'
updated_date: '2026-12-21 00:51'
labels: []
milestone: m-5
dependencies: []
parent_task_id: TASK-6
type: feature
ordinal: 66000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
cmd/history-worker setzt Retention durch (max 10 Eintraege pro Owner, Admin-Sicht max 30 als Vereinigung).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Tests für Retention-Grenzen; alte Einträge werden gelöscht
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @backlog
created: 2026-12-21 00:51
---
Done. PRs #56-#59 (Retention). Retention-Worker setzt Limits durch (max 10/Owner, Admin-Sicht 30).
---
<!-- COMMENTS:END -->
