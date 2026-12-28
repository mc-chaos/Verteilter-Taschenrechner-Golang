---
id: TASK-28
title: Extend CodeQL workflow to Go
status: Done
assignee: []
created_date: '2026-12-28T12:04:11Z'
updated_date: '2026-12-28T12:17:54Z'
field_updated_at:
  status: '2026-12-28T12:17:54.707Z'
  content: '2026-12-28T12:17:54.707Z'
labels: []
dependencies: []
priority: high
type: task
ordinal: 103000
workflow_history:
  - at: '2026-12-28T12:04:12Z'
    status: To Do
  - at: '2026-12-28T12:17:54Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
E2-2026-12-28-SYNC-REGEL Zusatz E5: .github/workflows/codeql.yml erfasst bisher nur Python. Auf Sprachmatrix python + go erweitern (Autobuild/build-mode passend), per PR mergen und neue Check-Namen im Report nennen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 codeql.yml analysiert Python und Go per Matrix
- [x] #2 Workflow YAML gueltig und PR-Checks gruen
- [x] #3 neue Check-Namen dokumentiert/gemeldet
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T12:17:54Z

---

Done in PR #143 (commits 73f54ca warden codeql/.yamllint, 13bc996 governance CHANGELOG; merge 4f06a78). .github/workflows/codeql.yml now uses a language matrix [python, go] with fail-fast false, job name Analyze (matrix.language), actions/setup-go@v7.1.0 with go-version-file go.mod, and codeql-action/autobuild only for Go. Check names Analyze (python) and Analyze (go) both ran and passed on PR #143 alongside lint, test, hooks and Dependency Review. Added .yamllint (extends default, line-length max 100) for SHA-pinned workflow lines; CHANGELOG updated. Required status checks are to be extended with the Go check by the workroot.

---
<!-- COMMENTS:END -->
