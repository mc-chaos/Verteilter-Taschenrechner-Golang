---
id: TASK-19.2
title: Complete the Robot auth suite
status: Done
assignee: []
created_date: '2026-12-21 20:30'
updated_date: '2026-12-24 19:04'
labels: []
milestone: m-12
dependencies: []
parent_task_id: TASK-19
type: task
ordinal: 88000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Robot test: successful login via Rauthy
- [ ] #2 Robot test: calculator access blocked without login
- [ ] #3 Robot test: logout ends session
- [ ] #4 Robot test: user switch after logout works
- [ ] #5 Robot test: history is separated per user
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 20:30
---
Stand: Punkt 2 teilweise umgesetzt (Login-Pflicht, History pro User, TASK-17/18 erledigt). Offen: Robot-Tests für Login, Sperre ohne Login, Logout, Userwechsel nach Logout, getrennte History pro User.
---

author: fast-generic
created: 2026-12-24 19:04
---
Suite tests/acceptance/auth/auth.robot: 5/5 PASS against https://localhost:8100 (login, Sperre ohne Login, Logout, Userwechsel, getrennte History). PR #114.
---
<!-- COMMENTS:END -->
