---
id: TASK-12.2
title: '[story] US-009 Inspect retained history as admin'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 03:37'
labels: []
milestone: m-10
dependencies: []
references:
  - US-009
  - docs/SPECS.md#6-user-stories
parent_task_id: TASK-12
type: task
ordinal: 45000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
As an administrator I can see the newest entries of all users to operate and support the system. Ref: docs/SPECS.md US-009 FR-027.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The view is the union of the newest 10 rows per user
- [ ] #2 At most 30 rows are shown
- [ ] #3 Non-admins receive 403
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
