---
id: TASK-19.1
title: Replace the SOAP service with gRPC
status: Done
assignee: []
created_date: '2026-12-21 20:30'
updated_date: '2026-12-24 20:43'
labels: []
milestone: m-12
dependencies: []
parent_task_id: TASK-19
type: feature
ordinal: 87000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Frontend calls backend via gRPC (proto contract) instead of SOAP
- [x] #2 Backend serves gRPC; SOAP handler/codec removed or superseded
- [x] #3 SOAP ADRs superseded by gRPC ADR; docs updated
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-24 19:22
---
Council decisions Q43 (A) and Q44 (B) are binding; implementation started.
---

author: fast-generic
created: 2026-12-24 20:43
---
Abgeschlossen: Council Q43=A (unäres SubmitCalculation mit Job-ID, Ergebnis über Redis-Stream), Q44=B (TLS intern, Laufzeit-Zertifikate). PRs: #118 Vertrag, #120 gRPC-Code/Tests, #121 Compose, #122 TLS-Code, #123 TLS-Compose, #124 SOAP-Infra/Doku/Tests entfernt, #125 SOAP-Go-Code entfernt, #119 ADR-014 (löst ADR-003 ab). Abnahme: go test ./... 0, go vet 0, gofmt leer, Robot-Auth-Suite 5/5 PASS, anonym /api/calculate 401, eingeloggt 9*9 = 81, /api/history 200, /ws/calculator nur SPA-Fallback (kein SOAP-Handler).
---
<!-- COMMENTS:END -->
