---
id: TASK-8.2
title: '[queue] Redis consumer groups'
status: Done
assignee:
  - '@smith'
created_date: '2026-12-21 00:52'
updated_date: '2026-12-21 01:02'
labels: []
milestone: m-6
dependencies: []
parent_task_id: TASK-8
type: feature
ordinal: 70000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Result-Worker nutzt XGROUP/XREADGROUP/XACK statt einfachem XREAD. Tests mit Fake-Redis.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Result-Worker konsumiert über Consumer Group (XGROUP/XREADGROUP/XACK)
- [ ] #2 Kein einfacher XREAD-Pfad mehr im Worker
- [ ] #3 Tests mit Fake-Redis decken Group/ACK-Verhalten ab
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 01:02
---
PR #61: embedded migration runner on backend startup; RESP consumer groups (XGROUP/XREADGROUP/XACK) with tests.
---
<!-- COMMENTS:END -->
