---
id: TASK-27
title: Sync rule, local main commit guard hook and docs
status: Done
assignee: []
created_date: '2026-12-28T12:04:11Z'
updated_date: '2026-12-28T12:17:54Z'
field_updated_at:
  status: '2026-12-28T12:17:54.739Z'
  content: '2026-12-28T12:17:54.739Z'
labels: []
dependencies: []
priority: high
type: task
ordinal: 102000
workflow_history:
  - at: '2026-12-28T12:04:12Z'
    status: To Do
  - at: '2026-12-28T12:17:54Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
E2-2026-12-28-SYNC-REGEL: Lokalen main regelmaessig mit origin/main synchronisieren; Pflichtpruefung vor Beginn eines neuen Meilensteins (git fetch origin && git rev-list --left-right --count origin/main...main == 0 0); Push-Freigabe gestrichen (Push ist normaler Workflow, direkte Pushes auf main bleiben verboten). Neuen pre-commit-Hook gegen direkte Commits auf main anlegen; Merge-Commits aus git merge muessen erlaubt bleiben; mit bats-Test absichern; Doku/CHANGELOG nachziehen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 AGENTS.md Abschnitt 1 (Goldene Regel/Remote) enthaelt Sync-Regel und Push-Klarstellung
- [x] #2 docs/workflow.md enthaelt Sync-Regel, Pflichtpruefung und lokalen main-Schutz
- [x] #3 pre-commit-Hook blockt direkte Commits auf main und erlaubt Merge-Commits (MERGE_HEAD)
- [x] #4 bats-Test deckt main-ablehnen, feature-Branch-erlauben, Merge-erlauben ab
- [x] #5 docs/quality.md und CHANGELOG.md nachgezogen
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T12:17:54Z

---

Done in PR #142 (commits ba9dc27 warden hook, 7cfa837 prover bats, 5f61285 governance docs, 66e639f orchestrator AGENTS; merge d4c4693). AGENTS.md section 1 and docs/workflow.md document the sync rule (git fetch origin; git rev-list --left-right --count origin/main...main must be 0 0 before a new milestone) and that pushing is part of the normal workflow while direct pushes to main stay forbidden. Local pre-commit/090-main-commit-guard rejects direct commits on main and allows git merge commits via MERGE_HEAD; tests/unit/main-commit-guard.bats 4/4 green (bats, bash -n, shellcheck); docs/quality.md updated (16 hook scripts); CHANGELOG updated. PR checks all green (lint, test, hooks, Analyze (python), Dependency Review). Sync check before work 0 0; final local main = origin/main 4f06a78.

---
<!-- COMMENTS:END -->
