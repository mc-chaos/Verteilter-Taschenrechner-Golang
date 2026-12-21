---
id: TASK-19.5
title: Serve the WebUI over HTTPS/TLS
status: Done
assignee: []
created_date: '2026-12-21 20:30'
updated_date: '2026-12-21 20:49'
labels: []
milestone: m-12
dependencies: []
parent_task_id: TASK-19
type: feature
ordinal: 91000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 WebUI is reachable via HTTPS with TLS
- [ ] #2 HTTP access redirects to HTTPS or is disabled per config
- [ ] #3 Cert/keys handled without secrets in repo; docs updated
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 20:49
---
PR #112 gemergt (46eeabf). HTTPS-WebUI per nginx+Self-Signed-Cert; Verifikation: / 200 Login-Gate, health 200, calculate 401 anon, Login/Logout ok.
---
<!-- COMMENTS:END -->
