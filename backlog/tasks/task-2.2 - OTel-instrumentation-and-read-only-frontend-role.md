---
id: TASK-2.2
title: OTel instrumentation and read-only frontend role
status: In Progress
assignee:
  - fast-generic
created_date: '2026-12-20 23:03'
labels: []
dependencies: []
parent_task_id: TASK-2
type: feature
ordinal: 19000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Telemetry-Tests grün
- [ ] #2 Frontend liest nur
- [ ] #3 calc_reader darf SELECT und kein INSERT
- [ ] #4 go test ./... grün
- [ ] #5 E2E-Robot-Suite grün
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Telemetry-Paket mit Tests 2. OTel in cmd-Binaries verdrahten 3. Read-only-Rolle calc_reader + Frontend-DSN 4. E2E-Abnahme 5. Doku
<!-- SECTION:PLAN:END -->
