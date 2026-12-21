---
id: TASK-8.1
title: '[db] Migrations tooling'
status: To Do
assignee:
  - '@smith'
created_date: '2026-12-21 00:52'
labels: []
milestone: m-6
dependencies: []
parent_task_id: TASK-8
type: chore
ordinal: 69000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Versionierte Migrationen statt nur Init-SQL. Runner für das Backend (Schema-Owner). Ablage unter services/db/migrations/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Versionierte Migrationsdateien liegen unter services/db/migrations/
- [ ] #2 Backend (Schema-Owner) hat einen Runner, der Migrationen beim Start/anwenden ausführt
- [ ] #3 Init-SQL-Pfad durch Migrationen ersetzt/dokumentiert; Tests grün
<!-- AC:END -->
