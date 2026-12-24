---
id: TASK-19.1
title: Replace the SOAP service with gRPC
status: In Progress
assignee: []
created_date: '2026-12-21 20:30'
updated_date: '2026-12-24 19:22'
labels: []
milestone: m-12
dependencies: []
parent_task_id: TASK-19
type: feature
ordinal: 87000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Frontend calls backend via gRPC (proto contract) instead of SOAP
- [ ] #2 Backend serves gRPC; SOAP handler/codec removed or superseded
- [ ] #3 SOAP ADRs superseded by gRPC ADR; docs updated
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-24 19:22
---
Council decisions Q43 (A) and Q44 (B) are binding; implementation started.
---
<!-- COMMENTS:END -->
