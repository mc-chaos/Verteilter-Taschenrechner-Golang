---
id: TASK-12.4
title: Rauthy compose integration and OIDC config
status: Done
assignee:
  - fast-generic
created_date: '2026-12-20 23:41'
updated_date: '2026-12-21 02:40'
labels: []
milestone: m-10
dependencies: []
references:
  - docs/SPECS.md#4-functional-requirements
parent_task_id: TASK-12
type: feature
ordinal: 50000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add Rauthy service to compose and document local OIDC client setup (PKCE S256). No secrets in repo; use placeholders. Ref: FR-030 NFR-006 NFR-011 docs/architecture.md.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Compose stack includes Rauthy 0.38.4 with pinned image and internal-only exposure
- [ ] #2 OIDC client config supports PKCE S256 and redirect URI for the WebUI
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-21 02:40
---
Rauthy compose/OIDC config merged (PR #72-#77 scope).
---
<!-- COMMENTS:END -->
