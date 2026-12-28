---
id: TASK-34.10
title: Rebuild frontend OIDC PKCE auth sessions roles and admin history
status: Done
assignee:
  - smith
created_date: '2026-12-28T19:54:18Z'
updated_date: '2026-12-28T23:19:30Z'
field_updated_at:
  status: '2026-12-28T23:19:30.144Z'
  content: '2026-12-28T23:19:30.144Z'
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
  - at: '2026-12-28T23:19:30Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 10: add Rauthy OIDC authorization-code PKCE S256 login callback logout session cookie calc_session role enforcement and admin history view to the frontend per ADR-013 FR-014 FR-027 FR-030 and SPECS. TDD: prover writes red tests first; smith implements auth in internal/frontend and cmd/frontend using a fake IdP in tests.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Frontend implements OIDC authorization code flow with PKCE S256 and state nonce validation against RAUTHY_ISSUER_URL RAUTHY_CLIENT_ID RAUTHY_CLIENT_SECRET and RAUTHY_REDIRECT_URI with login callback and logout routes; logout ends the server-side session; the calc_session cookie protects /api/* and tokens are never logged
- [x] #2 Only /api/health and auth discovery routes stay open; missing session returns 401 UNAUTHENTICATED; roles admin and user from IdP claims are enforced; non-admin access to admin history returns 403 FORBIDDEN
- [x] #3 Authenticated SubmitCalculation passes owner_sub and owner_name; GET /api/history returns the caller own newest 10 entries via store.HistoryForOwner and an admin receives the union of newest 10 per owner capped at 30 via store.AdminHistory using the read-only role
- [x] #4 Tests cover login state and PKCE callback session expiry logout role checks owner-scoped history and admin history without external IdP; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.10-auth Branch M13/task-34.10-auth from main. 2. prover: red auth tests with fake IdP. 3. smith: OIDC PKCE session roles admin history. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T23:19:30Z

---

Closed: PR #171 merged (merge commit 402d432e7417a42dfca9dadf827d6228e4874162, 2026-12-28T23:18:30Z). Worktree worktrees/M13/task-34.10-auth und Branch M13/task-34.10-auth entfernt (remote geloescht); main synchronisiert origin/main...main 0 0. Commits: 3317933 prover RED-Tests, fa5084a prover Test-Fixes, 45d3816 smith Implementierung, 688f014 governance Doku, 7496eda prover R2 Tests, 029495b smith F1/F2/F4-Fixes, 429f1db governance Doku R2. Gates final @429f1db: Test-Gate R2 PASS (206 fokussierte Tests, go test ./... -race 0, Stress -race -count=10 0, golangci-lint 0 Issues, check-docs --strict 0/473, bats tests/unit 6/6), Warden R2 Devil/Review/Dokumentation PASS (F1 Pending-/MemoryStore-Limits, F2 Ergebnis-Owner-Scope, F4 IdP-Client-Timeout behoben; F3 GET-Logout-CSRF als dokumentiertes Restrisiko in docs/security.md Abschnitt 8), Judge PASS. CodeQL-Thread zur nicht gesetzten Secure-Cookie-Flagge als dokumentierter Trade-off fuer die lokale HTTP-Bereitstellung (Port 8080) aufgeloest; PR-Checks lint/test/hooks/Analyze/Dependency Review gruen.

---
<!-- COMMENTS:END -->
