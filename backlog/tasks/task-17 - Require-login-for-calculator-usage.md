---
id: TASK-17
title: Require login for calculator usage
status: Done
assignee: []
created_date: '2026-12-21 17:55'
updated_date: '2026-12-21 19:10'
labels: []
dependencies: []
type: feature
ordinal: 84000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Human decision: the calculator is only usable with a Rauthy login. This supersedes ADR-007 (Anonymous First).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 POST /api/calculate without session cookie answers 401
- [ ] #2 POST /api/calculate with a valid session answers 202
- [ ] #3 GET /api/history without session cookie answers 401
- [ ] #4 GET /api/health stays open without session (200)
- [ ] #5 GET /api/session without session stays 401
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 18:00
---
PR #89 merged (https://github.com/mc-chaos/Verteilter-Taschenrechner-Golang/pull/89). Commits: f1ca929 (smith, api+auth), 7a7ab0e (prover, test). E2E-Abnahme fehlt, daher nicht Done.
---

author: fast-generic
created: 2026-12-21 18:07
---
PR #91 (M11/task-17-webui-gate) gemerged: WebUI-Login-Gate + Robot-Akzeptanz + ADR-013. Status bleibt In Review (E2E-Abnahme fehlt).
---

author: fast-generic
created: 2026-12-21 18:19
---
E2E accepted: anonymous / = login gate, /api/calculate 401, health 200; after OIDC login calc_session set, /api/session 200, 7*8 -> 56; webui healthy. PRs #89-#93.
---

author: fast-generic
created: 2026-12-21 18:28
---
Ursache 403: Bind-Mounts von webui/ und config/default.conf führten nach Dateiänderungen zu SELinux-MCS-Mismatch (403). Fix: WebUI und nginx-Konfig per config/webui.Containerfile ins Image gebacken, Bind-Mounts aus podman-compose.yml entfernt. Verifiziert: / 200 (Login-Gate), /api/health 200, /api/calculate 401 ohne Cookie. PR #95, Merge-Commit 2ba8494.
---

author: fast-generic
created: 2026-12-21 18:33
---
Stale cache hid the login gate; nginx now sends no-cache for static assets (PR #97). Headless browser check: gate visible, calculator hidden.
---

author: fast-generic
created: 2026-12-21 18:39
---
Ursache: Logout löschte nur serverseitig, setzte Cookie ohne SameSite/MaxAge-Attribute des Logins und leitete nur auf / um (kein SSO-Ende). Fix: Cookie mit SameSite=Lax+MaxAge=-1 abgelaufen, End-Session-Endpoint aus Discovery (auf Public-Issuer gepinnt) mit post_logout_redirect_uri=<request-base>/, Fallback /. PR #99 (merge ff a065b35, commits 149a52a/f80df79).
---

author: fast-generic
created: 2026-12-21 18:56
---
PR #101 merged (e762d3a, adf6ea7). End-session sends id_token_hint+client_id; tests green.
---

author: fast-generic
created: 2026-12-21 19:10
---
Fix: config/nginx.conf ^~ /auth/ (kein Shadowing durch Asset-Regex) + Host  (Port erhalten) fuer gueltiges post_logout_redirect_uri. Verifiziert: /auth/* 200, Logout-Redirect valid, / 200 Login-Gate. PR #103 gemergt (c994fcc).
---
<!-- COMMENTS:END -->
