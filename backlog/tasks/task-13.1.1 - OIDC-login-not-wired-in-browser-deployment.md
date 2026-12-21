---
id: TASK-13.1.1
title: OIDC login not wired in browser deployment
status: Cancelled
assignee: []
created_date: '2026-12-21 17:00'
updated_date: '2026-12-21 17:40'
labels: []
milestone: m-11
dependencies: []
parent_task_id: TASK-13.1
type: bug
ordinal: 81000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The browser deployment cannot complete a Rauthy login: config/nginx.conf proxies /auth/ entirely to Rauthy, so /auth/login, /auth/callback and /auth/logout never reach the frontend (cmd/frontend/main.go:125-128). The frontend also receives no RAUTHY_* variables from podman-compose.yml, so OIDC stays disabled (main.go:139-149). Found during M11 acceptance preparation.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 nginx routes /auth/login, /auth/callback and /auth/logout (GET/POST, with query) to frontend_upstream; /auth/ stays on Rauthy
- [ ] #2 frontend service passes RAUTHY_ISSUER_URL, RAUTHY_CLIENT_ID, RAUTHY_CLIENT_SECRET and RAUTHY_REDIRECT_URI from the environment
- [ ] #3 config/env.example documents issuer, redirect URI http://localhost:8080/auth/callback, client id calc-webui and the public/PKCE S256 client setup
- [ ] #4 yamllint podman-compose.yml, podman-compose config and nginx -t are green
- [ ] #5 A real browser login through Rauthy is verified in the M11 acceptance
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Recreated as top-level task: the three-part ID TASK-13.1.1 does not match the pre-push branch pattern (M<major>/task-<n>[.<n>][-suffix]).
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 17:40
---
three-part task id does not match the branch pattern; superseded by TASK-15
---
<!-- COMMENTS:END -->
