---
id: TASK-2.2.2
title: '[fix] Frontend startup logging and dsn source'
status: In Progress
assignee:
  - fast-generic
created_date: '2026-12-20 23:21'
labels: []
dependencies: []
parent_task_id: TASK-2.2
type: bug
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Startup-Info-Zeile in cmd/frontend/main.go (Adresse, effektive DB-Rollen-Quelle ohne Secret, Stream-Name, Backend-Ziel) und analog eine Startzeile in cmd/backend/main.go; Fehler-Logging bei Request-Fehlern nur, wenn es ohne Umbau geht (sonst weglassen).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Mindestens eine Info-Zeile beim erfolgreichen Start
- [ ] #2 Keine Secrets im Log
- [ ] #3 go vet ./... und go test ./... grün
<!-- AC:END -->
