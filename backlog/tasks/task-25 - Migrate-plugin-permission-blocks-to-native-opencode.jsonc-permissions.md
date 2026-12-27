---
id: TASK-25
title: Migrate plugin permission blocks to native opencode.jsonc permissions
status: Done
assignee: []
created_date: '2026-12-27T11:25:15Z'
updated_date: '2026-12-27T11:49:38Z'
field_updated_at:
  status: '2026-12-27T11:49:38.815Z'
  content: '2026-12-27T11:49:38.815Z'
labels: []
dependencies: []
priority: high
type: task
ordinal: 100000
workflow_history:
  - at: '2026-12-27T11:25:15Z'
    status: To Do
  - at: '2026-12-27T11:49:38Z'
    from: To Do
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Workroot-Aufgabe 2026-12-27 (Freigabe Mensch): oh-my-opencode-slim 3.0.11 lehnt pro-Agent permission-Bloecke in .opencode/oh-my-opencode-slim.json ab. 1:1-Migration: Baseline der effektiven permissions-Arrays ueber 'opencode debug agents' sichern, dann agents.<id>.permissions in opencode.jsonc exakt eintragen, altes agent.orchestrator.permission entfernen, in der Plugin-Config nur die permission-Schluessel entfernen. Regeln/Doku/Hooks/Tests anpassen. Nachher Gleichheitspruefung mit Baseline, Gates gruen.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: fast-generic
created: 2026-12-27T11:49:38Z

---

Done in PR #139 (commits 11cbe75 warden, 2fb7386 governance, 0bb1a01 orchestrator; merge 471ffb6). Migrated 1:1 permissions for judge, orchestrator, smith, prover, warden, documenter, chronicler from .opencode/oh-my-opencode-slim.json to native opencode.jsonc agents.<id>.permissions; removed old agent.orchestrator.permission; doctor.sh/docs/AGENTS/CHANGELOG updated. Static exact (JSON/JSONC valid, bash/shellcheck/doctor exit 0). Main dynamic check: 7 migrated OK (Block=True, decision diffs=0); 14 other agents OK. Isolated single-layer run: 7 migrated OK; 14 others differ only due to plugins directory not copied in the ad-hoc recipe, not relevant to migrated agents. No merged/cleanup issues.

---
<!-- COMMENTS:END -->
