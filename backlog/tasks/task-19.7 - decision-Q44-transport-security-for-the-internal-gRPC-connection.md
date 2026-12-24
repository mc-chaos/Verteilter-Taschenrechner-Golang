---
id: TASK-19.7
title: '[decision] Q44: transport security for the internal gRPC connection'
status: To Do
assignee: []
created_date: '2026-12-24 19:04'
labels: []
dependencies: []
parent_task_id: TASK-19
type: task
ordinal: 93000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Frage: Wird die gRPC-Verbindung zwischen Frontend und Backend innerhalb des Compose-Netzwerks abgesichert?

- A) Klartext über das interne Netz (wie heute bei SOAP), TLS nur am WebUI-Rand (bereits umgesetzt).
- B) TLS für gRPC mit zur Laufzeit erzeugten Zertifikaten (wie beim WebUI), inklusive Healthcheck-Anpassung.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Council-Mehrheit zu Q44 ist dokumentiert und im Ticket festgehalten
<!-- AC:END -->
