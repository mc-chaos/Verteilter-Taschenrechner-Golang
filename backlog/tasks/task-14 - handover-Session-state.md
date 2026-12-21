---
id: TASK-14
title: '[handover] Session state'
status: To Do
assignee:
  - '@fast-generic'
created_date: '2026-12-21 00:53'
labels: []
milestone: m-6
dependencies: []
type: task
ordinal: 75000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Session handover (2026-12-21).

Erledigt: M0–M5 abgeschlossen (M5 archiviert, TASK-6/6.1-6.7 Done, PRs #56-#59).
Laufend: keine laufenden Lanes.
Nächste Schritte: M6 (TASK-8) Welle 1 starten – TASK-8.1 [db] Migrations tooling (@smith) + TASK-8.2 [queue] Redis consumer groups (@smith) parallel; danach TASK-8.3 async; TASK-8.4 OTel parallel möglich; dann TASK-8.5 Acceptance, TASK-8.6 Docs/ADR.
Offene Entscheidungen: Q42 beantwortet (ADR-011); keine weiteren offenen Entscheidungen.
Bekannte Fallen: Sentinel blockt bestimmte Prompt-Muster; Branch-Muster nur zweistufige Task-IDs; Backlog-Branches exakt `backlog/YYYY-MM-DD`; Logs unter `.tmp/`.
Prüfkommandos: `go test ./...`; `scripts/doctor.sh`; `uv run --project config/robot robot tests/acceptance` (mit laufendem Stack).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Handover-Notiz enthält Stand, nächste Schritte, offene Entscheidungen, Fallen, Prüfkommandos
<!-- AC:END -->
