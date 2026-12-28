---
id: TASK-30
title: 'Abgleich _tpl_Project: Skripte, Hooks und GitHub-Dateien angleichen'
status: Done
assignee: []
created_date: '2026-12-28T12:22:03Z'
updated_date: '2026-12-28T13:00:34Z'
field_updated_at:
  status: '2026-12-28T13:00:34.392Z'
  content: '2026-12-28T13:00:34.392Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 105000
workflow_history:
  - at: '2026-12-28T12:22:03Z'
    status: To Do
  - at: '2026-12-28T12:43:37Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:00:31Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-28T13:00:34Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Abgleich mit _tpl_Project (Stand 2026-12-28). Fehlende Skripte: scripts/backlog-hygiene.sh, scripts/check-docs.sh, scripts/skills-review-check.sh. Abweichende Skripte: scripts/doctor.sh (advisory/check-docs fehlen), scripts/clean-tmp.sh, scripts/normalize-markdown.sh. Alle 16 Hooks sind jetzt vorhanden (inkl. pre-commit/090-main-commit-guard), Inhalte weichen aber ab bei commit-msg/010-conventional-commits, pre-commit/010-lint-and-format, pre-commit/050-markdown-links, pre-commit/060-role-write-scope, pre-commit/090-main-commit-guard, pre-push/010-prevent-main-push. Fehlende Dateien: .github/copilot-instructions.md, .github/PULL_REQUEST_TEMPLATE.md, .cursorrules.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Fehlende Skripte uebernommen oder projektspezifisch begruendet ausgelassen
- [x] #2 Abweichende Hooks und doctor.sh auf Template-Stand geprueft und angepasst
- [x] #3 GitHub-Dateien (.github/copilot-instructions.md, .github/PULL_REQUEST_TEMPLATE.md, .cursorrules) ergaenzt
- [x] #4 Doku (Hook-Tabelle, quality.md) und CHANGELOG aktualisiert, Gates gruen
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T12:43:37Z

---

Started: align scripts, hooks and GitHub repo files to _tpl_Project; worktree worktrees/M12/task-30-scripts-hooks-github. TASK-31 paused because the vendored-skill commit requires the template 050 markdown-link exclusion from this task.

---

author: validator
created: 2026-12-28T12:53:38Z

---

Test-Gate: PASS. bash -n 0; shellcheck -x 0; shfmt -d 0 (leer); bats tests/unit 6/6 ok; doctor 0 (46 ok, 44 Warnungen, 0 Fehler, 3 n/a); check-docs --strict 0; backlog-hygiene 0 (43 Warnungen); git diff --check 0. Stichproben Hooks: commit-msg ohne Task=1/mit Task=0; 060 smith foo_test.go=1, foo.go=0, warden .github=0, warden .cursorrules=0, governance .agents=0; 050 nur .agents=0 (Keine gestagten Markdown-Dateien); pre-push M99 bei 0 aktiven Meilensteinen=0 mit Warnung.

---

author: paladin
created: 2026-12-28T12:57:59Z

---

Votum: pass (Devil/Review TASK-30, Diff 14cb9c5..HEAD). Geprueft, keine blockierenden Befunde: commit-msg/010 Task-Trailer-Pflicht ab backlog/, Ausnahme Role: backlog, Kommentarzeilen korrekt entfernt; 050-markdown-links .agents/-Ausschluss auf Wurzel verankert, eigene Docs bleiben geprueft, Zitat docs/security.md Abschnitt 3 stimmt; 060-role-write-scope smith-Denylist inkl. *_test.go, warden .github/ + .cursorrules deckt docs/agents.md/quality.md, prover-Manifestregel wirksam, Quoting/set -f korrekt, keine Rechteausweitung; 090-main-commit-guard/pre-push/010 MERGE_HEAD worktree-sicher via --git-path, Block nur bei genau einem anderen aktiven Meilenstein, Branch-Muster konsistent; Skripte ohne destruktive Aktionen/Secrets, doctor bleibt bei Warnungen Exit 0. Nicht blockierend: 060-Kommentar/agents.md bezeichnen Denylist-Muster pauschal als prover-Allowlist, obwohl */spec/* u. a. dort nicht enthalten; scripts/skills-review-check.sh fehlt ohne Begruendung zu AC1.

---

author: orchestrator
created: 2026-12-28T13:00:34Z

---

Closed: PR #145 merged (merge commit 1dfc871, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Evidence: commits 149c0c8 (warden: scripts, hooks, .github files, .cursorrules) and 44a72a0 (governance: docs/quality.md, docs/agents.md, docs/workflow.md, docs/security.md, CHANGELOG.md). Gates: Validator Test-Gate PASS (bash -n, shellcheck -x, shfmt -d clean; bats 6/6; doctor exit 0 with 0 errors; check-docs --strict exit 0; backlog-hygiene exit 0; hook spot checks green), Paladin Devil/Review pass. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green. Note AC1: scripts/backlog-hygiene.sh and scripts/check-docs.sh added; scripts/skills-review-check.sh is intentionally delivered by TASK-31 (skills review register scope).

---
<!-- COMMENTS:END -->
