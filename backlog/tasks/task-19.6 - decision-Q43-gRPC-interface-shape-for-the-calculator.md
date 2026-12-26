---
id: TASK-19.6
title: '[decision] Q43: gRPC interface shape for the calculator'
status: Done
assignee: []
created_date: '2026-12-24T19:04:00Z'
updated_date: '2026-12-26T02:33:36Z'
field_updated_at:
  content: '2026-12-26T02:33:36.360Z'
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

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-24 19:22

---

Council Q43: 1 vote (Workroot: ja = A). Decision: unary Calculate with job id; results stay on the Redis stream. Rundruf 2026-12-24T19:05Z, Frist 15 min.

---

author: fast-generic
created: 2026-12-26T01:40:48Z

---

Late vote 2026-12-26 (after deadline): Verteilter-Taschenrechner-Python ja = A. Decision unchanged (A).

---

author: fast-generic
created: 2026-12-26T02:33:36Z

---

Late votes 2026-12-26 (after deadline): Verteilter-Taschenrechner-Java ja = A; Verteilter-Taschenrechner-rust ja = A. Decision unchanged (A).

---
<!-- COMMENTS:END -->
