---
id: TASK-36
title: >-
  Update project-manager-backlog skill to Backlog CLI 2.0.4 from _tpl_Project
  ee06eb6
status: Done
assignee:
  - governance
created_date: '2026-12-28T20:13:42Z'
updated_date: '2026-12-28T20:34:27Z'
field_updated_at:
  status: '2026-12-28T20:34:27.895Z'
  content: '2026-12-28T20:34:27.895Z'
labels: []
milestone: m-13
dependencies: []
references:
  - .agents/skills/project-manager-backlog/SKILL.md
  - CHANGELOG.md
  - scripts/backlog.sh
  - docs/task-management.md
type: chore
ordinal: 127000
workflow_history:
  - at: '2026-12-28T20:13:42Z'
    status: To Do
  - at: '2026-12-28T20:13:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T20:34:27Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot TASK-5: update .agents/skills/project-manager-backlog/SKILL.md to the Backlog CLI 2.0.4 version from _tpl_Project main ee06eb6 (new info placement task/Q&A/doc/decision/draft; search/filter/paging/JSON/flow/statistics; task creation/execution/finalization; records lifecycle; corrected doc edit command; wrapper section scripts/backlog.sh preserved). No permission/grant changes; no reload gate needed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 .agents/skills/project-manager-backlog/SKILL.md matches _tpl_Project main ee06eb6 version including Backlog CLI 2.0.4 guidance while retaining the scripts/backlog.sh wrapper section and no project-specific additions are lost
- [x] #2 CHANGELOG.md entry added; markdown and doc checks pass; no permission or opencode configuration files changed
- [x] #3 PR merged main synced 0 0 worktree and branch removed task Done and Workroot TASK-5 evidence reported
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-36-backlog-skill Branch M13/task-36-backlog-skill from synced main. 2. governance compares and updates SKILL.md and CHANGELOG. 3. Validator/Review doc checks. 4. PR merge sync cleanup Done report to workroot.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T20:13:45Z

---

Workroot TASK-5 angenommen: Skill-Update auf Backlog CLI 2.0.4 (Quelle _tpl_Project main ee06eb6). Start nach Abschluss von TASK-34.7, um CHANGELOG-Konflikte zu vermeiden.

---

author: validator
created: 2026-12-28T20:29:02Z

---

Test-Gate (HEAD 66534d4): PASS - status clean, 2 Dateien (SKILL.md, CHANGELOG.md), diff --check 0, cmp Skill gegen _tpl_Project ee06eb6 byte-identisch, check-docs --strict 0 (469 Links), doctor 0 Fehler, bats 6/6.

---

author: warden
created: 2026-12-28T20:31:11Z

---

Devil (R1 @66534d4): pass — diff af21612..66534d4 berührt nur .agents/skills/project-manager-backlog/SKILL.md + CHANGELOG.md. SKILL.md byte-identisch zu _tpl_Project@ee06eb6 (Backlog-CLI 2.0.4, Commit 1613084). Wrapper scripts/backlog.sh erhalten (Z.14-28). --ac-Komma-Regel erhalten (Z.116 'Keine Kommas in --ac-Werten'), deckt alte Formulierung Z.42 ab. Keine Secrets, keine opencode/Permissions-Dateien.

---

author: warden
created: 2026-12-28T20:31:11Z

---

Review (R1 @66534d4): pass — docs-only; keine Bug/Risk/Scale/Test-Findings. cmp IDENTICAL gegen _tpl_Project HEAD ee06eb6 (working tree sauber). Nur 2 erwartete Dateien.

---

author: warden
created: 2026-12-28T20:31:11Z

---

Documentation (R1 @66534d4): pass — scripts/check-docs.sh --strict Exit 0 (469 Links/Anker ok). CHANGELOG-Eintrag Englisch, unter [Unreleased]→Added.

---

author: judge
created: 2026-12-28T20:33:51Z

---

Judge @66534d4: pass (mit Nachbedingung). AC#1: cmp SKILL.md vs _tpl_Project@ee06eb6 Exit 0 (byte-identisch); enthaelt Backlog-CLI-2.0.4 (doc edit Z.352, Records-Lifecycle Z.330, Task-Finalisierung), Wrapper scripts/backlog.sh Z.14-28, --ac-Komma-Regel Z.116. AC#2: CHANGELOG-Eintrag vorhanden; check-docs --strict Exit 0 (469 Links), doctor 0 Fehler, bats 6/6, diff --check 0, nur 2 Dateien (SKILL.md, CHANGELOG.md), keine Permissions/opencode-Aenderungen. AC#3: PR #165 Checks gruen (lint/test/hooks/Analyze go+python/Dependency Review SUCCESS, acceptance SKIPPED, CodeQL NEUTRAL); Warden Devil/Review/Documentation pass @66534d4; Worktree/Branch M13/task-36-backlog-skill vorhanden; Status In Progress; Commit Role: governance, Task: TASK-36; keine Secrets. Nachbedingung: Merge/Sync 0 0/Cleanup/Done/Workroot-Report sind nach Merge durch Orchestrator zu belegen.

---

author: orchestrator
created: 2026-12-28T20:34:27Z

---

Closed: PR #165 merged (merge commit 5165a7bc60f0ad769bf8bb1da068f4782d22cce6, 2026-12-28T20:34:07Z). Worktree worktrees/M13/task-36-backlog-skill and branch M13/task-36-backlog-skill removed (remote branch deleted); main synced origin/main...main 0 0. Commit 66534d4 governance: SKILL.md byte-identical to _tpl_Project ee06eb6 (cmp exit 0) + CHANGELOG entry. Gates: Test-Gate PASS @66534d4 (check-docs --strict 0/469 links, doctor 0 errors/47 warnings, bats 6/6, diff --check 0, only 2 files), Warden Devil/Review/Documentation PASS @66534d4 (no findings), Judge PASS @66534d4 (post-merge condition satisfied). PR #165 required checks green (hooks, lint, test, Analyze go/python, Dependency Review; acceptance/CodeQL skipped). No permission or opencode files changed.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Updated .agents/skills/project-manager-backlog/SKILL.md to the Backlog CLI 2.0.4 version from _tpl_Project main ee06eb6 (byte-identical), preserving the scripts/backlog.sh wrapper and the --ac comma rule; added CHANGELOG entry. Verification: cmp vs source exit 0; check-docs --strict 0 (469 links); doctor 0 errors; bats 6/6; Test-Gate PASS @66534d4; Warden Devil/Review/Documentation PASS; Judge PASS; PR #165 merged (5165a7b), main synced 0 0, worktree/branch removed. Risks/follow-ups: none; no permission/opencode files changed.
<!-- SECTION:FINAL_SUMMARY:END -->
