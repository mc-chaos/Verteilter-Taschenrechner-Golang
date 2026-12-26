---
id: TASK-21
title: Fix editorconfig indentation violations flagged by MegaLinter
status: Done
assignee: []
created_date: '2026-12-26T01:42:51Z'
updated_date: '2026-12-26T01:46:06Z'
field_updated_at:
  status: '2026-12-26T01:46:06.111Z'
  content: '2026-12-26T01:46:06.111Z'
labels: []
dependencies: []
priority: high
type: bug
ordinal: 96000
workflow_history:
  - at: '2026-12-26T01:42:51Z'
    status: To Do
  - at: '2026-12-26T01:46:06Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
MegaLinter (whole codebase) flags 18 .editorconfig indentation errors in config/service.Containerfile, tests/acceptance/auth/oidc-pkce-login.sh, tests/acceptance/auth/solve_pow.mjs, webui/app.js and webui/styles.css (tabs/spaces vs .editorconfig indent_size=2). Fix indentation without behavior change; verify editorconfig-checker and the pre-commit hook pass.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-26T01:46:06Z

---

Fixed in PR #131 (warden f4dd408: config/service.Containerfile, webui/app.js, webui/styles.css; prover 1cb5f9b: tests/acceptance/auth/oidc-pkce-login.sh, solve_pow.mjs). editorconfig-checker, node --check, bash -n, shellcheck exit 0; pre-commit hook green.

---
<!-- COMMENTS:END -->
