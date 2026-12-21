---
id: TASK-19.4
title: Move the WebUI stack to the 8100-8109 port block
status: Done
assignee: []
created_date: '2026-12-21 20:30'
updated_date: '2026-12-21 20:36'
labels: []
milestone: m-12
dependencies: []
parent_task_id: TASK-19
type: chore
ordinal: 90000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 WebUI is served on port 8100
- [ ] #2 All stack ports fall within 8100-8109 (compose/docs/config consistent)
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 20:36
---
PR #110 merged (e53651c). Port proof: stack moved to confirmed 8100-8109 block (WebUI 8100); / 200 login gate, /api/calculate 401 anonymous, 8080 free.
---
<!-- COMMENTS:END -->
