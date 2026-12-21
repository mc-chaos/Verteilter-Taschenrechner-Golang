---
id: TASK-15
title: OIDC login not wired in browser deployment
status: Done
assignee: []
created_date: '2026-12-21 17:00'
updated_date: '2026-12-21 17:39'
labels: []
milestone: m-11
dependencies: []
type: bug
ordinal: 82000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The browser deployment cannot complete a Rauthy login: config/nginx.conf proxies /auth/ entirely to Rauthy, so /auth/login, /auth/callback and /auth/logout never reach the frontend (cmd/frontend/main.go:125-128). The frontend also receives no RAUTHY_* variables from podman-compose.yml, so OIDC stays disabled (main.go:139-149). Found during M11 acceptance preparation.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 nginx routes /auth/login, /auth/callback and /auth/logout (GET/POST, with query) to frontend_upstream; /auth/ stays on Rauthy
- [x] #2 frontend service passes RAUTHY_ISSUER_URL, RAUTHY_CLIENT_ID, RAUTHY_CLIENT_SECRET and RAUTHY_REDIRECT_URI from the environment
- [x] #3 config/env.example documents issuer, redirect URI http://localhost:8080/auth/callback, client id calc-webui and the public/PKCE S256 client setup
- [x] #4 yamllint podman-compose.yml, podman-compose config and nginx -t are green
- [x] #5 A real browser login through Rauthy is verified in the M11 acceptance
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: warden
created: 2026-12-21 17:01
---
Warden: config changes committed on branch M11/task-15-oidc-wiring (4a8c28f), not pushed. nginx exact locations for /auth/login|callback|logout -> frontend_upstream; /auth/ stays Rauthy. Compose passes the four RAUTHY_* vars. env.example documents issuer, redirect, client id calc-webui and the public/PKCE S256 setup. Checks: yamllint=0, podman-compose config=0, nginx -t in nginx:1.27.0-alpine=0 (upstream hostnames replaced by 127.0.0.1, no local nginx binary). Open: README/docs update is outside the warden write scope (handoff to chronicler); real browser login is the remaining acceptance (AC5); branch/push/PR/merge must be done by the orchestrator (warden cannot push or merge). Open point: with RAUTHY_PUB_URL=localhost:8080/auth the recorded discovery issuer is https://localhost:8080/auth/auth/v1/ - verify RAUTHY_ISSUER_URL before acceptance.
---
author: fast-generic
created: 2026-12-21 17:39
---
Verified end to end: /auth/login 302 (state+PKCE), Rauthy login 202, callback 302 with calc_session, /api/session 200 (admin), 6*7 -> 42, per-user history. PRs #83-#85. Acceptance script tests/acceptance/auth green (.tmp/e2e3-acceptance.log).
---
<!-- COMMENTS:END -->
