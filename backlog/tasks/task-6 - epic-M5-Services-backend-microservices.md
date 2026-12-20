---
id: TASK-6
title: '[epic] M5 Services (backend microservices)'
status: To Do
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
labels: []
milestone: m-5
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/SPECS.md#4-functional-requirements
type: task
ordinal: 37000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Implement service boundaries (WebUI->Frontend REST/JSON, Frontend->Backend SOAP 1.1, Backend->Operator HTTP/JSON) per architecture.
Scope: REST handlers (FR-009..FR-018), SOAP SubmitCalculation (FR-019..FR-022), operator services/dispatch (FR-023), health/backpressure/timeout behavior. Ref: docs/SPECS.md, docs/architecture.md, docs/specs/rest.yaml, docs/specs/calculator.wsdl.
Exit: services run locally via compose; contract tests pass; invalid input produces no DB/queue side effects.
Waves: REST/UI-facing endpoints, SOAP contract, and operator services can proceed in parallel after shared contracts are fixed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Frontend/backend/operator services expose REST/SOAP/HTTP contracts per SPECS with dispatch seam replaced by operator services
<!-- AC:END -->
