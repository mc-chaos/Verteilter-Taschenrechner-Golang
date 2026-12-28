---
id: TASK-34.16
title: Rebuild Robot acceptance suite for OIDC login roles and per-user admin history
status: To Do
assignee:
  - prover
created_date: '2026-12-28T19:54:41Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.15
references:
  - docs/SPECS.md#6-user-stories
  - docs/abnahme.md
  - docs/adr/ADR-013-login-required.md
  - docs/adr/ADR-007-anonymous-first-rauthy-m10.md
parent_task_id: TASK-34
type: feature
ordinal: 126000
workflow_history:
  - at: '2026-12-28T19:54:42Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 16: recreate Robot Framework acceptance coverage for Rauthy OIDC PKCE login logout session cookie calc_session role enforcement per-user history isolation admin history union limit and unauthenticated 401 responses (US-007 US-008 US-009 FR-014 FR-027 FR-030) including evidence.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 tests/acceptance includes OIDC PKCE S256 login through Rauthy returning calc_session and logout clearing the session; unauthenticated protected /api/* requests return 401 UNAUTHENTICATED while /api/health stays open
- [ ] #2 Role enforcement is covered: user sees own newest 10 history entries only and admin sees the union of newest 10 per owner capped at 30; non-admin admin access returns 403 FORBIDDEN
- [ ] #3 Tests run against the podman-compose stack via scripts/acceptance.sh or documented command and record inputs expected actual and trace IDs in reports without secrets
- [ ] #4 Test command exit codes and reports are documented; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.16-acceptance-auth Branch M13/task-34.16-acceptance-auth from main. 2. prover writes auth Robot suite and runs against stack. 3. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->
