---
id: TASK-31
title: >-
  Abgleich _tpl_Project: Skills, Review-Register und Agenten-Konfiguration
  angleichen
status: Done
assignee: []
created_date: '2026-12-28T12:22:03Z'
updated_date: '2026-12-28T13:11:06Z'
field_updated_at:
  status: '2026-12-28T13:11:06.842Z'
  content: '2026-12-28T13:11:06.842Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 106000
workflow_history:
  - at: '2026-12-28T12:22:04Z'
    status: To Do
  - at: '2026-12-28T12:33:06Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T13:10:59Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-28T13:11:06Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In .agents/skills fehlen 27 der 74 Template-Skills: architecture-blueprint-generator, audit-integrity, bash-defensive-patterns, bash-linux, bash-scripting, breakdown-epic-pm, breakdown-feature-prd, breakdown-test, ci-cd-security, codeql, create-architectural-decision-record, create-implementation-plan, dependabot, editorconfig, fedora-linux-triage, github-actions-hardening, multi-stage-dockerfile, prd, repo-standardizer, secret-scanning, security-review, structured-autonomy-generate, structured-autonomy-implement, structured-autonomy-plan, test-gap-audit, threat-model-analyst, verification-planning. skills-lock.json hat 24667 Bytes (Template 27799). docs/skills-review.md und scripts/skills-review-check.sh fehlen (Review-Register). Native Agenten (7) und .opencode/plugins/bus-watcher entsprechen dem Template.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Fehlende Template-Skills geprueft und uebernommen oder projektspezifisch begruendet ausgelassen
- [x] #2 skills-lock.json aktualisiert; Hash-Werte stimmen
- [x] #3 docs/skills-review.md als Review-Register angelegt und mit scripts/skills-review-check.sh geprueft
- [x] #4 Skill-Zuordnung in docs/agents.md und CHANGELOG nachgezogen
<!-- AC:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T12:33:06Z

---

Started template alignment: add missing skills, lockfile entries, review register and checker (worktree worktrees/M12/task-31-skills-review).

---

author: validator
created: 2026-12-28T13:03:23Z

---

Test-Gate: FAIL. skills-review-check --strict exit 0 (86 Skills konsistent); bash -n 0; shellcheck -x 0; doctor 47 ok/44 Warn/0 Fehler/2 n/a (Skill-Review ok); check-docs --strict 0 (387 Links); backlog-hygiene 0 (43 Warn); bats 6/6; 27 Skills vorhanden und identisch zu tpl-src; skills-lock 86; Register 90 Zeilen (74 bestanden, 16 ausstehend, 0 abgelehnt); keine Konfliktmarker. Befunde: (F1) shfmt -d scripts/skills-review-check.sh (v3.15.0) Exit 1, Diff 1731 Bytes (Case-Einrueckung, <<'EOF', Leerzeichen um >). (F2) git diff --check 1dfc871..HEAD: 47 Trailing-Whitespace-Treffer in 7 importierten Skill-Dateien. Logs: /tmp/opencode/t31-*.log

---

author: validator
created: 2026-12-28T13:04:15Z

---

Test-Gate Recheck: PASS. F1 behoben in 5a7ded8 (bash -n, shellcheck -x, shfmt -d, skills-review-check --strict, check-docs --strict alle Exit 0). F2 akzeptiert: trailing whitespace nur in 7 vendorten .agents/-Skill-Dateien (1:1 Template, von Projekt-Lintern ausgenommen); git diff --check ausserhalb .agents/ Exit 0.

---

author: validator
created: 2026-12-28T13:08:49Z

---

Test-Gate Recheck 2: PASS (HEAD 2861377, nur docs/skills-review.md). skills-review-check --strict Exit 0 (86 konsistent), check-docs --strict Exit 0, git status sauber, Register 90 Zeilen (74 bestanden/16 ausstehend/0 abgelehnt), 20 Template-Review-Herkunftsvermerke vorhanden.

---

author: paladin
created: 2026-12-28T13:09:05Z

---

Devil/Review TASK-31: Votum 1 fail-mit-Auflagen (Diff 1dfc871..HEAD): F1 (mittel, Doku-Ehrlichkeit, docs/skills-review.md): Die 20 neu importierten Template-Skills uebernehmen bestanden und Pruefdatum 2026-12-24 aus dem Template-Register; im Repo existiert kein eigener Pruefnachweis. Kleinster Fix: Notes um Pruefung-aus-Template-Register-Hinweis ergaenzen oder Status auf ausstehend setzen. Optional R1: scripts/skills-review-check.sh prueft nur Lock->Register; verwaiste Registerzeilen ohne Lock-Eintrag bleiben unentdeckt. Votum 2 (Recheck Commit 2861377): pass. F1 behoben: die 20 github/awesome-copilot-Zeilen tragen in Notes review adopted from template register (bzw. als einzigen Text), Abschnitt 5 erklaert die Herkunft; Status, Datum, Hash-Prefixe und uebrige Zeilen unveraendert, 74/16/0 konsistent, keine Secrets, keine Konfliktmarker. R1 bleibt optional/nicht blockierend.

---

author: orchestrator
created: 2026-12-28T13:11:06Z

---

Closed: PR #146 merged (merge commit 4434196, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: 97f99d8 (warden: skills-lock.json 86 entries + scripts/skills-review-check.sh), 3a1bde0 (governance: 27 template skills, docs/skills-review.md, docs/agents.md skills mapping, docs/index.md, CHANGELOG.md), 5a7ded8 (warden: shfmt formatting), 2861377 (governance: 20 imported template reviews marked as adopted from template register). Gates: Validator Test-Gate PASS (skills-review-check --strict exit 0 with 86 consistent, bash -n/shellcheck/shfmt clean, doctor 0 errors with Skill-Review ok, check-docs --strict exit 0 with 387 links, bats 6/6, 27 skills identical to template; F2 trailing whitespace only in vendored .agents/ files accepted), Paladin Devil/Review pass (F1 fixed). Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green. Optional follow-up note (not blocking): skills-review-check.sh checks lock->register only and does not detect orphan register rows without a lock entry.

---
<!-- COMMENTS:END -->
