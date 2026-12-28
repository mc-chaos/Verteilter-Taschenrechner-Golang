---
id: TASK-32
title: 'Abgleich _tpl_Project: AGENTS.md-Regeln und Regeltexte ergaenzen'
status: Done
assignee: []
created_date: '2026-12-28T12:22:04Z'
updated_date: '2026-12-28T13:37:43Z'
field_updated_at:
  status: '2026-12-28T13:37:43.630Z'
  content: '2026-12-28T13:37:43.630Z'
labels: []
dependencies: []
priority: high
type: docs
ordinal: 107000
workflow_history:
  - at: '2026-12-28T12:22:04Z'
    status: To Do
  - at: '2026-12-28T13:25:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:37:43Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Im Template vorhandene Regeln fehlen in Golang: Spec vor Code (AGENTS.md Abschnitt 5, docs/principles.md Abschnitt 6), Freigabe von Rollen- und Berechtigungserweiterungen vor der Umsetzung (docs/workflow.md Abschnitt 7), Klaerungspflicht vor dem Projektstart (docs/project-start.md), GitHub-Repo-Einrichtung (delete_branch_on_merge, Wiki aus, Beschreibung und Topics) sowie Skill-Review-Regel. Vorhanden sind Council, Agent-Bus, Mensch-Assignee, Backlog-CLI-Recht, X-Forwarded-For.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Fehlende Regeltexte ergaenzt oder abweichend begruendet dokumentiert
- [x] #2 AGENTS.md und betroffene docs/*-Dateien sind konsistent
- [x] #3 CHANGELOG aktualisiert; Doku-Gates gruen
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T13:25:36Z

---

Start: Worktree worktrees/M12/task-32-rules, Branch M12/task-32-rules auf main 2bd4e37. Orchestrator ergaenzt AGENTS.md (nur erlaubter Pfad); chronicler ergaenzt docs/principles.md, docs/workflow.md, docs/project-start.md, CHANGELOG.md; danach Validator-Gate/PR.

---

author: validator
created: 2026-12-28T13:29:54Z

---

Test-Gate: PASS. Worktree M12/task-32-rules @41a7557 (Basis 2bd4e37), status sauber. git diff --check Exit 0; check-docs --strict Exit 0 (468 Links/Anker OK); doctor.sh Exit 0 mit 0 Fehlern, 45 Warnungen (44 Backlog-Hygiene, 1 uv.lock fehlt; ohne Node-PATH 1 Fehler backlog-CLI fehlt); bats tests/unit 6/6 (Exit 0). Diff nur 5 vereinbarte Dateien. Inhaltsstichproben (a)-(c), principles 6, workflow 7, project-start Ergaenzungen/Pflichtsatz/GitHub-Settings, CHANGELOG TASK-32 vorhanden; keine deutschen Reste in englischen Docs; Linkziele existieren. Kein projektlokaler markdownlint; global 4 Treffer (MD013 project-start:156, MD010 workflow:126/171/174), alle ausserhalb der TASK-32-Hunks.

---

author: validator
created: 2026-12-28T13:34:18Z

---

Test-Gate Recheck (HEAD a751a7d): PASS. Worktree sauber; Diff nur 5 vereinbarte Dateien; diff --check Exit 0; check-docs --strict Exit 0 (470 Links/Anker OK); doctor.sh Exit 0, 0 Fehler, 45 Warnungen (44 Backlog-Hygiene, 1 uv.lock fehlt); bats tests/unit 6/6 (Exit 0). Stichprobe: AGENTS.md Sprache/Schreibhoheit/Skill-Hash, workflow 11, principles Orchestrator und 'recording it in the task', project-start Sprachfragen/Presets/Spec-vor-Code/Judge vorhanden.

---

author: paladin
created: 2026-12-28T13:35:08Z

---

Review (paladin): pass. Nachreview HEAD a751a7d: F1-F9 behoben und verifiziert; kleiner nicht blockierender Restpunkt (Sprach-Default-Verweis in docs/project-start.md) anschliessend in Commit-TASK-32 nachgezogen, Votum bleibt pass.

---

author: validator
created: 2026-12-28T13:35:29Z

---

Test-Gate finaler Recheck (HEAD 96167a2): PASS. Worktree sauber; Diff nur 5 Dateien; diff --check Exit 0; check-docs --strict Exit 0 (470 Links/Anker OK); doctor.sh Exit 0, 0 Fehler, 45 Warnungen (44 Backlog-Hygiene, 1 uv.lock fehlt); bats 6/6 (Exit 0). project-start Z. 41-49: Default ohne AGENTS.md-Verweis, Projektwahl Englisch/FR-036 und Chat Deutsch vorhanden.

---

author: orchestrator
created: 2026-12-28T13:37:43Z

---

Closed: PR #149 merged (merge commit e7e7952, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: 1f1e2aa + 387fa30 (orchestrator: AGENTS.md permission/role approval before implementation, skill review, spec before code, language rule per FR-036, orchestrator write authority), 41a7557 + a751a7d + 96167a2 (governance: docs/principles.md section 6/terms/gate wording, docs/workflow.md section 7 write authority, section 5 version source correction, new section 11 spec before code, docs/project-start.md clarification catalog/language questions/test paths/skill review/role assignment/GitHub repository settings/gates spec check, CHANGELOG.md TASK-32 bullet). Validator Test-Gate PASS (initial, recheck, final): check-docs --strict exit 0 (470 links/anchors), doctor exit 0 (0 errors), bats 6/6, git diff --check clean. Paladin review pass after F1-F9 fixes; minor language-default follow-up resolved in 96167a2. Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green.

---
<!-- COMMENTS:END -->
