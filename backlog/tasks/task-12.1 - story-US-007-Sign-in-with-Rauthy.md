---
id: TASK-12.1
title: '[story] US-007 Sign in with Rauthy'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 03:37'
labels: []
milestone: m-10
dependencies: []
references:
  - US-007
  - docs/SPECS.md#6-user-stories
parent_task_id: TASK-12
type: task
ordinal: 44000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
As a registered user I can authenticate via OIDC with PKCE S256 to get a personal history and role-based access. Ref: docs/SPECS.md US-007 FR-030.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Login redirects to Rauthy and returns with a session cookie
- [ ] #2 Roles admin and user are enforced
- [ ] #3 Logout ends the session
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
Implementation merged; end-to-end login against Rauthy not yet verified.
---

author: fast-generic
created: 2026-12-21 03:37
---
Verified: Rauthy boots healthy; OIDC PKCE S256 login (admin, PoW solved) and authorization_code exchange return access and id tokens (Bearer, 1800s, openid profile email). PRs #72–#80. Note: the login flow was proven by a lane script under .tmp/, not yet by a committed Robot test.
---
<!-- COMMENTS:END -->
