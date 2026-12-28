---
id: TASK-33
title: Backlog-Wrapper unter Hook-Umgebung (GIT_DIR) reparieren
status: Done
assignee: []
created_date: '2026-12-28T13:18:42Z'
updated_date: '2026-12-28T13:23:15Z'
field_updated_at:
  status: '2026-12-28T13:23:15.685Z'
  content: '2026-12-28T13:23:15.685Z'
labels: []
dependencies: []
priority: high
type: bug
ordinal: 108000
workflow_history:
  - at: '2026-12-28T13:18:42Z'
    status: To Do
  - at: '2026-12-28T13:18:49Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:23:12Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-28T13:23:15Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Beim Push aus einem Worktree exportiert Git GIT_DIR. scripts/backlog.sh ermittelt dann zwar den Haupt-Checkout, reicht aber die Git-Umgebung an backlog weiter; die Meilenstein-Abfrage liest dadurch den Worktree-Backlog und meldet faelschlich M11 als aktiv. pre-push/010 blockiert dadurch Worktree-Branches (z. B. M12/task-29-docs-templates) trotz 0 aktiver Meilensteine im Haupt-Checkout. Wrapper soll die Hook-Git-Umgebung fuer die backlog-CLI bereinigen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 scripts/backlog.sh liefert auch mit gesetztem GIT_DIR die Milestone-Ausgabe des Haupt-Checkouts (0 aktive Meilensteine)
- [x] #2 pre-push/010 blockiert Push von M12/task-* aus Worktree nicht mehr faelschlich wegen M11
- [x] #3 Shell-Checks und Validator-Stichprobe gruen, Doku/CHANGELOG nachgezogen, ueber PR gemergt
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T13:18:49Z

---

Started: fix scripts/backlog.sh under hook GIT_DIR; worktree worktrees/M12/task-33-backlog-wrapper-env. Blocks TASK-29 push.

---

author: validator
created: 2026-12-28T13:20:55Z

---

Test-Gate: PASS. Basis 4434196, HEAD 8b95030 (c51ff7d, 8b95030). Worktree sauber. Diff nur scripts/backlog.sh, CHANGELOG.md, docs/task-management.md (+14/-2); git diff --check leer. bash -n=0, shellcheck -x=0, shfmt -d=0 (v3.15.0, kein Diff). Stichprobe mit nvm-PATH: milestone list --plain ohne/mit GIT_DIR und mit GIT_WORK_TREE=/tmp => Active milestones (0): (none), keine M11-Ausgabe; task list --status 'To Do' findet TASK-32, Gesamtliste (108 Tasks, Haupt-Checkout) zeigt TASK-29/TASK-33 (In Progress). check-docs.sh --strict=0 (387 Links), doctor.sh=0 (47 ok, 45 Warnungen, 0 Fehler), bats tests/unit 6/6.

---

author: orchestrator
created: 2026-12-28T13:23:15Z

---

Closed: PR #147 merged (merge commit 989b260, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: c51ff7d (warden: scripts/backlog.sh unsets GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE/GIT_COMMON_DIR/GIT_OBJECT_DIRECTORY/GIT_ALTERNATE_OBJECT_DIRECTORIES/GIT_PREFIX from hook env before invoking backlog), 8b95030 (governance: docs/task-management.md section 8 + CHANGELOG Fixed bullet). Validator Test-Gate PASS: bash -n, shellcheck -x, shfmt -d clean; milestone list returns 0 active with and without GIT_DIR/GIT_WORK_TREE; task list sees main checkout; check-docs --strict 0; doctor 0 errors; bats 6/6. Verified in real worktree push: pre-push only warns (no M11 block). Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green.

---
<!-- COMMENTS:END -->
