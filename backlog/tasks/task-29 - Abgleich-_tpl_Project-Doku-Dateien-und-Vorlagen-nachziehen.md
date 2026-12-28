---
id: TASK-29
title: 'Abgleich _tpl_Project: Doku-Dateien und Vorlagen nachziehen'
status: Done
assignee: []
created_date: '2026-12-28T12:22:02Z'
updated_date: '2026-12-28T13:25:32Z'
field_updated_at:
  status: '2026-12-28T13:25:32.225Z'
  content: '2026-12-28T13:25:32.225Z'
labels: []
dependencies: []
priority: high
type: docs
ordinal: 104000
workflow_history:
  - at: '2026-12-28T12:22:03Z'
    status: To Do
  - at: '2026-12-28T13:11:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:25:32Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Abgleich mit _tpl_Project (Stand 2026-12-28). Fehlende Doku-Dateien: docs/best-practices-code-dokumentation.md, docs/skills-review.md. Fehlende Vorlagen unter docs/templates/: analyse.md, backlog-config.yml, decision.md, epic.md, frage.md, meilensteine.md, meilenstein.md, pdr.md, release.md, spike.md, story.md, task.md. Vorlagen uebernehmen und projektspezifisch (Go) anpassen, in docs/index.md verlinken.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Fehlende Doku-Dateien aus dem Template uebernommen oder begruendet ausgelassen
- [x] #2 docs/templates um die 12 fehlenden Vorlagen ergaenzt und an Go angepasst
- [x] #3 docs/index.md verlinkt alle neuen Dateien; relative Links und Anker gueltig
- [x] #4 Doku-Gates gruen, CHANGELOG nachgezogen, Aenderung ueber Branch und PR
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T13:11:12Z

---

Started: add missing docs/best-practices-code-dokumentation.md and 12 docs/templates files adapted to Go/English; worktree worktrees/M12/task-29-docs-templates.

---

author: validator
created: 2026-12-28T13:16:14Z

---

Test-Gate: PASS. Alle Checks gruen: git status leer (Rev 74fc0f1), Docs --strict Exit 0 (464 Links/Anker), doctor.sh Exit 0 (47 ok, 44 Warnungen, 0 Fehler), git diff --check Exit 0, 13 neue Dateien vorhanden, docs/index.md verlinkt Doku + 12 Vorlagen + Anchor-Chain, backlog-config.yml YAML gueltig (PyYAML), keine {{projekt-name}}-Altlasten, englische Ueberschriften, Go-Bezug vorhanden, CHANGELOG TASK-29-Bullet vorhanden, bestehende Vorlagen unveraendert, bats tests/unit/ 6/6 Exit 0.

---

author: validator
created: 2026-12-28T13:24:01Z

---

Test-Gate Recheck nach Rebase auf 989b260 (HEAD 757a418): PASS. check-docs --strict Exit 0, doctor Exit 0/0 Fehler, git diff --check leer, status sauber, 13 neue Dateien vorhanden.

---

author: orchestrator
created: 2026-12-28T13:25:32Z

---

Closed: PR #148 merged (merge commit 2bd4e37, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commit: 757a418 (docs: +docs/best-practices-code-dokumentation.md, +12 templates under docs/templates/, docs/index.md, CHANGELOG.md). Validator Test-Gate PASS (pre-rebase and after rebase onto 989b260): check-docs --strict exit 0 (464 links/anchors), doctor exit 0 (0 errors), git diff --check clean, YAML valid, bats 6/6. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green.

---
<!-- COMMENTS:END -->
