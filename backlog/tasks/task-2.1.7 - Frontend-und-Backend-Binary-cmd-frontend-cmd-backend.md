---
id: TASK-2.1.7
title: Frontend- und Backend-Binary cmd/frontend cmd/backend
status: Done
assignee: []
created_date: '2026-12-20 20:28'
updated_date: '2026-12-20 20:52'
labels: []
dependencies: []
parent_task_id: TASK-2.1
type: feature
ordinal: 15000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wire interfaces in cmd/frontend and cmd/backend binaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Frontend binary wires REST API to SOAP client and store/stream interfaces
- [ ] #2 Backend binary wires SOAP handler to calc and store/stream interfaces
- [ ] #3 Both binaries build successfully
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 20:52
---
PR #19 merged (104f22b): cmd/frontend and cmd/backend wired; pgx v5.13.0; go vet/build/test green.
---
<!-- COMMENTS:END -->
