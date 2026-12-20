---
id: TASK-2.1.8
title: WebUI-Assets und Compose-Topologie
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 20:28'
updated_date: '2026-12-20 22:54'
labels: []
dependencies: []
parent_task_id: TASK-2.1
type: feature
ordinal: 16000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
WebUI assets and Docker Compose topology (nginx — PostgreSQL — Redis — OTel-Collector).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 WebUI serves addition form
- [ ] #2 Compose brings up nginx PostgreSQL Redis and OTel-Collector
- [ ] #3 Services are wired via configured endpoints
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Compose-Topologie (PostgreSQL, Redis, OTel-Collector) 2. DB-Schema/Migration 3. WebUI-Assets (wartet auf Q41)
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-20 22:54
---
PRs #22, #23, #25, #26, #27 merged; compose smoke test green (REST→SOAP→PostgreSQL→Redis, WebUI via nginx 200).
---
<!-- COMMENTS:END -->
