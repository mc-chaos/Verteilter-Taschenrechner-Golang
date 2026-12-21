---
id: TASK-8.4
title: '[otel] Metrics and log export'
status: Done
assignee:
  - '@smith'
created_date: '2026-12-21 00:52'
updated_date: '2026-12-21 01:26'
labels: []
milestone: m-6
dependencies: []
parent_task_id: TASK-8
type: feature
ordinal: 72000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Zähler/Histogramme für Requests, Fehler, Wartezeit; Logs mit trace_id über LogAttrs; Collector-Exporter nutzen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Metriken (Zähler/Histogramme) für Requests, Fehler, Wartezeit exportiert
- [ ] #2 Logs tragen trace_id über LogAttrs
- [ ] #3 Collector-Exporter wird genutzt; Konfiguration dokumentiert/getestet
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-21 01:26
---
PRs #63, #65, #66; Abnahme Robot 7 PASS/2 SKIP, DB done|5, Redis-Streams; ADR-012
---
<!-- COMMENTS:END -->
