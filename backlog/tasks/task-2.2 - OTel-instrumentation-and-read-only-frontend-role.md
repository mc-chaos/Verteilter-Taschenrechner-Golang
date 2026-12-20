---
id: TASK-2.2
title: OTel instrumentation and read-only frontend role
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:03'
updated_date: '2026-12-20 23:08'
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

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 23:08
---
PR #34 merged (9dfd8ae). OTel setup with tests, binaries instrumented, frontend uses PG_DSN_READONLY, read-only role calc_reader. E2E: Robot 8/8 PASS; calc_reader SELECT ok, INSERT denied. Note: frontend logs were empty, the effective DSN was not logged.
---
<!-- COMMENTS:END -->
