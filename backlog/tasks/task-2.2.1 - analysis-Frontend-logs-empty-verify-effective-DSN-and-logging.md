---
id: TASK-2.2.1
title: '[analysis] Frontend logs empty: verify effective DSN and logging'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:17'
updated_date: '2026-12-20 23:21'
labels: []
dependencies: []
parent_task_id: TASK-2.2
type: spike
ordinal: 20000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Beim E2E-Lauf für TASK-2.2 waren podman logs/compose logs des Frontend-Containers leer – es konnte nicht bestätigt werden ob das Frontend PG_DSN_READONLY nutzt oder auf PG_DSN zurückfällt. Untersuchen ob das Frontend überhaupt loggt (stdout/stderr Log-Level) ob die Logzeilen fehlen oder nur rotiert/verdeckt waren und ob die tatsächlich verwendete DSN verifizierbar ist (z. B. Abfrage der Verbindungsrolle per SQL oder Log-Zeile beim Start). Ergebnis: Befund + Fix-Task falls nötig.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Ursache des leeren Logs dokumentiert
- [ ] #2 Nachweis welche DSN/DB-Rolle das Frontend tatsächlich nutzt
- [ ] #3 Bei Bedarf Follow-up-Task mit konkretem Fix beschrieben
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 23:21
---
Finding: frontend connects as calc_reader (verified via pg_stat_activity). Logs were empty because there is no startup logging at all (only Fatalf on errors and a fallback hint). Fix requested in TASK-2.2.2.
---
<!-- COMMENTS:END -->
