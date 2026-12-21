---
id: TASK-12.3
title: '[story] US-008 Keep a per-user history'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 03:37'
labels: []
milestone: m-10
dependencies: []
references:
  - US-008
  - docs/SPECS.md#6-user-stories
parent_task_id: TASK-12
type: task
ordinal: 46000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
As a signed-in user I see only my own calculations for privacy between users. Ref: docs/SPECS.md US-008 FR-014/025/026/029.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each row carries owner_sub and owner_name
- [ ] #2 A user sees only their own history
- [ ] #3 Retention applies per owner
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
