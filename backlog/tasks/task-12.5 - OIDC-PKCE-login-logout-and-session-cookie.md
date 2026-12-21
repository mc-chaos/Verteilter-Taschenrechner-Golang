---
id: TASK-12.5
title: OIDC PKCE login logout and session cookie
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-10
dependencies:
  - TASK-12.4
references:
  - US-007
  - docs/SPECS.md#4-functional-requirements
parent_task_id: TASK-12
type: feature
ordinal: 51000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement frontend auth flow: OIDC PKCE S256 redirect/callback, server-side session cookie, logout. Ref: US-007 FR-030. Depends on Rauthy compose/config.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Login redirects to Rauthy and returns a session cookie for /api/*
- [ ] #2 Logout ends the session and clears cookie
- [ ] #3 Unauthenticated /api/* requests return 401 per error model
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
OIDC PKCE login/logout/session merged (PRs #72-#77).
---
<!-- COMMENTS:END -->
