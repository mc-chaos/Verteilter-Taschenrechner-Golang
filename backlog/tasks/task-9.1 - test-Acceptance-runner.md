---
id: TASK-9.1
title: '[test] Acceptance runner'
status: In Progress
assignee:
  - '@warden'
created_date: '2026-12-21 01:27'
labels: []
milestone: m-7
dependencies: []
parent_task_id: TASK-9
type: task
ordinal: 76000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
scripts/acceptance.sh. Welle 1 (zuerst): Runner zuerst, die anderen danach.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Ein Kommando startet Stack, wartet auf Health, fährt Robot-Suiten (normal + optional --degraded mit passenden Env-Werten), stoppt Stack und gibt Exit-Code weiter; Logs unter .tmp/
<!-- AC:END -->
