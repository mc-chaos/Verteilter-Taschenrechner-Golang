---
id: TASK-19.6
title: '[decision] Q43: gRPC interface shape for the calculator'
status: To Do
assignee: []
created_date: '2026-12-24 19:04'
labels: []
dependencies: []
parent_task_id: TASK-19
type: task
ordinal: 92000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Frage: Welche gRPC-Schnittform ersetzt den SOAP-Aufruf zwischen Frontend und Backend?

- A) Unäres `Calculate(CalculateRequest) returns (CalculateResponse)` mit Job-ID; das Ergebnis kommt wie bisher asynchron über Redis-Stream bzw. Polling. Minimaler Eingriff, Verhalten bleibt gleich.
- B) Server-Streaming: `Calculate` liefert Status- und Ergebnis-Events als Stream; das Frontend liest den Stream statt zu pollen. Mehr Umbau, dafür einheitlicher Kanal.

Kontext: Frontend ist SOAP-Client, Backend SOAP-Handler; Owner-Felder (`ownerSub`, `ownerName`) und Fehlerabbildung (ungültige Operanden, Division durch null, Überlast, Timeout) müssen erhalten bleiben.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Council-Mehrheit zu Q43 ist dokumentiert und im Ticket festgehalten
<!-- AC:END -->
