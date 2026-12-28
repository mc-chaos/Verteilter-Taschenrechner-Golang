---
id: TASK-34.10
title: Rebuild frontend OIDC PKCE auth sessions roles and admin history
status: To Do
assignee:
  - smith
created_date: '2026-12-28T19:54:18Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.9
references:
  - docs/SPECS.md#4-functional-requirements
  - docs/adr/ADR-013-login-required.md
  - docs/adr/ADR-004-postgres-history.md
  - docs/architecture.md
parent_task_id: TASK-34
type: feature
ordinal: 120000
workflow_history:
  - at: '2026-12-28T19:54:19Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 10: add Rauthy OIDC authorization-code PKCE S256 login callback logout session cookie calc_session role enforcement and admin history view to the frontend per ADR-013 FR-014 FR-027 FR-030 and SPECS. TDD: prover writes red tests first; smith implements auth in internal/frontend and cmd/frontend using a fake IdP in tests.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Frontend implements OIDC authorization code flow with PKCE S256 and state nonce validation against RAUTHY_ISSUER_URL RAUTHY_CLIENT_ID RAUTHY_CLIENT_SECRET and RAUTHY_REDIRECT_URI with login callback and logout routes; logout ends the server-side session; the calc_session cookie protects /api/* and tokens are never logged
- [ ] #2 Only /api/health and auth discovery routes stay open; missing session returns 401 UNAUTHENTICATED; roles admin and user from IdP claims are enforced; non-admin access to admin history returns 403 FORBIDDEN
- [ ] #3 Authenticated SubmitCalculation passes owner_sub and owner_name; GET /api/history returns the caller own newest 10 entries via store.HistoryForOwner and an admin receives the union of newest 10 per owner capped at 30 via store.AdminHistory using the read-only role
- [ ] #4 Tests cover login state and PKCE callback session expiry logout role checks owner-scoped history and admin history without external IdP; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.10-auth Branch M13/task-34.10-auth from main. 2. prover: red auth tests with fake IdP. 3. smith: OIDC PKCE session roles admin history. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
