---
id: TASK-6.7
title: '[deploy] Compose topology for all services'
status: Done
assignee:
  - '@warden'
created_date: '2026-12-21 00:34'
updated_date: '2026-12-21 00:52'
labels: []
milestone: m-5
dependencies:
  - TASK-6.2
  - TASK-6.3
  - TASK-6.4
  - TASK-6.5
parent_task_id: TASK-6
type: chore
ordinal: 68000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Alle neuen Binaries/Container plus Operator in podman-compose.yml, Healthchecks, Abhängigkeiten.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 podman-compose config 0, Stack startbar
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @backlog
created: 2026-12-21 00:52
---
Done. PRs #56-#59 (Compose). Alle Binaries/Container in podman-compose.yml, Healthchecks, Abhängigkeiten.
---
<!-- COMMENTS:END -->
