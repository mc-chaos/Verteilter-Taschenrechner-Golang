---
id: TASK-12
title: '[epic] M10 Authentication (Rauthy)'
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:40'
updated_date: '2026-12-21 03:37'
labels: []
milestone: m-10
dependencies: []
references:
  - docs/PROJECT.md#11-milestones
  - docs/SPECS.md#6-user-stories
type: task
ordinal: 43000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Goal: Add authentication/authorization via Rauthy (OIDC PKCE S256) and per-user history.
Scope: Rauthy compose integration, OIDC login/logout/session cookie for /api/*, roles admin/user, schema evolution (owner_sub owner_name status), per-user retention/history and admin union view. Ref: docs/SPECS.md FR-014/025/027/029/030, US-007/008/009, docs/architecture.md.
Exit: US-007/008/009 acceptance criteria pass; no own user table; only IdP subject/display name stored.
Waves: Rauthy compose/IdP wiring, app auth middleware/roles, and DB/history migration can proceed in parallel after claim/role contract is fixed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Rauthy OIDC auth with admin/user roles and per-user history is implemented and acceptance-tested (US-007/008/009)
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
M10 implementation merged; auth end-to-end still unverified.
---

author: fast-generic
created: 2026-12-21 03:37
---
All children (TASK-12.1..12.6) Done; OIDC login verified against Rauthy (PRs #72–#80).
---
<!-- COMMENTS:END -->
