---
id: TASK-34.1
title: 'Restart v2: remove previous calculator software artifacts'
status: Done
assignee:
  - warden
created_date: '2026-12-28T14:44:05Z'
updated_date: '2026-12-28T14:58:55Z'
field_updated_at:
  status: '2026-12-28T14:58:55.671Z'
  content: '2026-12-28T14:58:55.671Z'
labels: []
milestone: m-13
dependencies: []
references:
  - docs/SPECS.md
  - docs/architecture.md
parent_task_id: TASK-34
type: chore
ordinal: 110000
workflow_history:
  - at: '2026-12-28T14:44:06Z'
    status: To Do
  - at: '2026-12-28T14:44:20Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T14:58:55Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot TASK-2 step 1-2: create the Restart v2 branch, remove the previous calculator implementation artifacts (Go product code and tests, WebUI assets, Robot acceptance tests, deployment/runtime configuration and build files, services scripts, examples) while keeping the project documentation, ADRs, PDRs, README, AGENTS.md, workflow/pipeline rules, hooks, scripts, CI workflows, backlog base and agent configuration intact. Then continue with rebuilding in follow-up tasks of TASK-34.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All previous calculator software artifacts are removed from the restart branch while documentation, ADRs, PDRs, README, AGENTS.md, hooks, scripts, CI workflows, backlog and agent configuration remain
- [x] #2 The clean-slate branch passes documentation, doctor, hook unit checks and required CI checks
- [x] #3 The clean-slate PR is merged to main, branch and worktree are removed, and main is synced 0 0
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen und Sync pruefen 2. Software-Artefakte in Rollen-Commits loeschen 3. Docs/CHANGELOG/PROJECT M13 nachziehen 4. Validator-Gate, PR, Merge, Cleanup
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T14:44:20Z

---

Start: Worktree worktrees/M13/task-34.1-restart-v2-clean-slate, Branch M13/task-34.1-restart-v2-clean-slate. Loescht alte Taschenrechner-Artefakte (Go-Code/Tests, WebUI, Robot-Akzeptanz, Deployment/Build, services, examples) und behaelt Doku, ADRs, PDRs, README, AGENTS.md, Hooks, Skripte, CI, Backlog, Agenten-Konfiguration.

---

author: validator
created: 2026-12-28T14:51:35Z

---

Test-Gate PASS: clean worktree 20eed9c; diff 190b231..HEAD nur Deletions der Softwareartefakte + CHANGELOG/PROJECT/README, Doku/ADRs/PDRs/AGENTS/hooks/scripts/CI/backlog/opencode.jsonc/tests/unit/config/golangci.yml erhalten; diff --check leer; check-docs --strict Exit 0 (469 Links); doctor Exit 0 (0 Fehler, 47 Warnungen); bats tests/unit 6/6 Exit 0.

---

author: validator
created: 2026-12-28T14:53:32Z

---

Test-Gate Recheck nach Rebase auf d699435 (HEAD 7e13b43): PASS. Worktree sauber; diff --check leer; 93 Software-Deletions, nur CHANGELOG.md/README.md/docs/PROJECT.md geaendert; check-docs --strict Exit 0 (469 Links); doctor Exit 0 (0 Fehler, 47 Warnungen); bats tests/unit 6/6 Exit 0; CHANGELOG enthaelt TASK-34.1- und TASK-4-Workroot-Permission-Bullet.

---

author: validator
created: 2026-12-28T14:57:58Z

---

Test-Gate Recheck nach CI-Guards (HEAD ec1f826): PASS. Worktree sauber; diff --check leer; 93 Software-Deletions, geaendert CHANGELOG.md, README.md, docs/PROJECT.md, docs/quality.md, .github/workflows/ci.yml und codeql.yml; check-docs --strict Exit 0 (469 Links); doctor Exit 0 (0 Fehler, 47 Warnungen); bats tests/unit 6/6 Exit 0; beide Workflows YAML-parsebar, hashFiles('go.mod')-Guards vorhanden.

---

author: orchestrator
created: 2026-12-28T14:58:55Z

---

Closed: PR #152 merged (merge commit 3e7e100, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: 82ca80c (prover: tests/acceptance and *_test.go removed), a3d3142 (smith: cmd/, internal/, go.mod, go.sum removed), a40cc42 (warden: webui, services, examples, config robot/container/deploy files, podman-compose removed), 7e13b43 (governance: CHANGELOG, PROJECT M13/M7-M12 table, README status), 652e080 (warden: CI/CodeQL Go steps skip when go.mod absent) + ec1f826 (governance: quality/CHANGELOG note). 93 software files deleted; docs, ADRs, PDRs, README, AGENTS.md, hooks, scripts, CI, backlog, agent config, tests/unit and config/golangci.yml kept. Validator Test-Gate PASS (initial, rebase, CI-guard recheck): check-docs --strict exit 0 (469 links), doctor exit 0 (0 errors), bats 6/6, git diff --check clean, YAML valid. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green after CI guards.

---
<!-- COMMENTS:END -->
