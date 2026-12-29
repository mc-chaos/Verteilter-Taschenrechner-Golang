---
id: TASK-34.11
title: Rebuild bilingual WebUI static assets webui
status: Done
assignee:
  - warden
created_date: '2026-12-28T19:54:22Z'
updated_date: '2026-12-29T00:40:53Z'
field_updated_at:
  status: '2026-12-29T00:40:53.337Z'
  content: '2026-12-29T00:40:53.337Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.9
  - TASK-34.10
references:
  - docs/SPECS.md#4-functional-requirements
  - docs/architecture.md
  - docs/abnahme.md
  - docs/adr/ADR-005-static-webui-nginx.md
parent_task_id: TASK-34
type: feature
ordinal: 121000
workflow_history:
  - at: '2026-12-28T19:54:23Z'
    status: To Do
  - at: '2026-12-28T23:22:28Z'
    from: To Do
    status: In Progress
  - at: '2026-12-29T00:40:53Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 11: recreate the static bilingual WebUI under webui/ (index.html styles.css app.js) with login gate calculator form polling timeout overload error states history view EN/DE toggle and trace id adoption per SPECS FR-016 FR-032 ADR-005 and abnahme AB1/AB2. TDD: prover writes red UI logic tests first; warden implements assets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 webui/ serves the WebUI assets with English default German toggle persisted across reload and the project name in the header; every visible string is translated in both languages
- [x] #2 The calculator form submits to /api/calculate and polls /api/results/{id} every 500 ms for at most 5 s then shows a timeout state; done and error responses overloaded 503 retry hint and validation errors are displayed in the selected language and history stays visible
- [x] #3 The login gate calls /auth/login and checks /api/session hiding the calculator until a session exists; the history view loads /api/history including admin history; the page adopts the trace ID from data-trace-id or response headers and sends it with all API requests
- [x] #4 Tests verify translation table polling timeout overload error rendering trace header adoption and login gate logic; docs and CHANGELOG updated; gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.11-webui Branch M13/task-34.11-webui from main. 2. prover: red JS/interface tests under tests/unit against webui contract. 3. warden: webui assets. 4. chronicler docs; gates; PR and merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T23:22:28Z

---

Start: Worktree worktrees/M13/task-34.11-webui, Branch M13/task-34.11-webui von main 9195004. Prover schreibt zuerst RED-Tests unter tests/unit fuer WebUI-Logik (Uebersetzungen, Polling/Timeout 5000ms, Fehler-/Overload-Darstellung, Trace-ID, Login-Gate); warden implementiert webui/index.html, styles.css, app.js.

---

author: validator
created: 2026-12-29T00:25:45Z

---

Test-Gate PASS: HEAD 89281c8 (Basis 9195004), Worktree sauber; Diff nur tests/unit/webui*, webui/* und CHANGELOG/README/docs/architecture/observability; git diff --check exit 0; Tests seit ace3327 unveraendert (Diff leer). node --check webui/app.js exit 0; keine externen URLs, Inline-Skripte oder Secrets. bats tests/unit 9/9 exit 0; node --test tests/unit/webui/*.mjs 49/49 pass exit 0; bats tests/unit/webui.bats 3/3 exit 0. go vet ./... exit 0; go test ./... -race -count=1 exit 0; scripts/check-docs.sh --strict exit 0; scripts/doctor.sh mit PATH node v24.23.0 exit 0 (46 ok, 47 Warnungen, 0 Fehler). Log: /tmp/opencode/task-34.11-test-gate.log

---

author: judge
created: 2026-12-29T00:28:10Z

---

Judge @89281c8: pass. AC#1: index.html/styles.css/app.js vorhanden, EN-Default (html lang=en), DE-Toggle persistiert via localStorage key webui-language, Projektname im Header, alle sichtbaren Strings beidsprachig ueber translations-Tabelle (assets-i18n.test.mjs). AC#2: POST /api/calculate JSON, Polling /api/results/{id} 500ms max 5s (10 Polls, exakter Timeout), done/error/503-Overload m. Retry-Hinweis/400-Validierung lokalisiert, Verlauf bleibt sichtbar (app.js, calculation.test.mjs, contract.mjs). AC#3: Login-Gate /api/session + /auth/login, Calculator verborgen ohne Session; /api/history + admin-Union /api/admin/history; Trace-ID aus data-trace-id bzw. X-Trace-Id/traceparent an alle Requests (session-trace.test.mjs). AC#4: Tests decken alles ab; CHANGELOG/README/docs aktualisiert; Test-Gate validator vorhanden. Integritaet: git diff ace3327..HEAD -- tests leer, keine Secrets, keine Test-Schwaechung, node --test 49/49, node --check ok, Worktree sauber. Nachbedingung: Devil/Review/Documentation-Gate + Merge/Sync/Cleanup offen.

---

author: validator
created: 2026-12-29T00:35:18Z

---

Test-Gate R2 PASS: HEAD b12118e (Basis 89281c8), Worktree sauber; git diff --check exit 0; Diff nur tests/unit/webui/calculation.test.mjs, tests/unit/webui/contract.mjs und webui/app.js; Tests nur in 9d3a32b, git diff b12118e..HEAD -- tests leer; keine Tests-Schwaechung (5 neue F1-Faelle fuer Netzwerk-/Non-JSON-Fehler bei POST/Poll, EN/DE). node --check webui/app.js exit 0; keine externen URLs, Inline-Skripte oder Secrets. node --test tests/unit/webui/*.mjs 54/54 pass exit 0, keine unhandled Rejection. bats tests/unit 9/9 exit 0. Log: /tmp/opencode/task-34.11-test-gate-r2.log

---

author: paladin
created: 2026-12-29T00:37:34Z

---

Devil (R2 @b12118e): pass — F1 sauber behoben: Submit-Handler fängt calculate-Fehler (try/catch, app.js 443-452) und mappt auf {state:'error', code:'INTERNAL_ERROR'} → lokalisierte calculationFailed-Meldung; #status bleibt nicht auf „pending“ hängen, kein unhandled rejection. Kein neuer Sicherheitsbefund: weiterhin nur textContent, keine externen Ressourcen/CDNs, keine Token im DOM/Storage/Console, Trace-ID nur als Header (nie gerendert), Login-Gate/Admin-History serverseitig autorisiert. Kein doppeltes/verschlucktes Promise — setOutcomeStatus läuft immer im try-Ende der Listener-Funktion.

---

author: paladin
created: 2026-12-29T00:37:34Z

---

Review (R2 @b12118e): pass — F1 behoben: Catch um POST und Polling (Netzwerk + Nicht-JSON) → sichtbarer, lokalisierter Fehlerzustand; Rechner/Verlauf bleiben sichtbar (app.js 453-457). F2 behoben: setOutcomeStatus setzt data-state konsistent zu styles.css; outcomeToDataState mappt done→success, Rest auf State (pending/error/validation/timeout/overloaded/unauthenticated) — keine toten Selektoren mehr. Tests nicht-vakant und strenger (assertVisibleErrorState prüft pending≠, calculationFailed EN/DE, calculator/gate/history-State, POST/Poll-Netzwerkfehler, Nicht-JSON 202/200); kein unhandled-rejection-Leak (node:test schlägt fehl). Kein neuer Befund.

---

author: judge
created: 2026-12-29T00:38:21Z

---

Judge final @b12118e: pass. AC#1-#4 unveraendert erfuellt (Belege aus @89281c8 weiter gueltig). R2-Fix verifiziert: F1 try/catch um calculate (app.js 443-452) faengt Netzwerk- und Nicht-JSON-Fehler bei POST wie Polling -> {state:'error', code:'INTERNAL_ERROR'} -> lokalisierte calculationFailed-Meldung EN/DE, Status bleibt nicht auf pending haengen, Rechner/Login(-gate) und Verlauf bleiben sichtbar, kein unhandled rejection; F2 outcomeToDataState setzt data-state (done->success). Tests: 5 neue F1-Faelle (9d3a32b, nur Hinzufuegungen, keine Test-Schwaechung), node --test 54/54, node --check ok, git diff --check sauber, keine Secrets. Gates gruen: Test R2 (#4), Devil R2 (#5), Review R2 (#6). Nachbedingung: nur noch Merge/Sync 0 0/Cleanup/Done/Workroot-Report.

---

author: chronicler
created: 2026-12-29T00:38:41Z

---

Documentation (R2 @b12118e): pass — Die vier Dokumentationsänderungen bleiben korrekt. Der F1-Fix zeigt Netzwerk- und Nicht-JSON-Fehler als lokalisierten generischen Fehler an und setzt `data-state`; das ändert die dokumentierten Abläufe oder Trace-ID-Weitergabe nicht. Keine Doku-Anpassung nötig.

---

author: orchestrator
created: 2026-12-29T00:40:53Z

---

Closed: PR #174 merged (merge commit a8c4406073cb55611fcd31fd1d2b3715d7583476, 2026-12-29T00:40:33Z). Worktree worktrees/M13/task-34.11-webui und Branch entfernt (remote geloescht); main synchronisiert origin/main...main 0 0 (main=origin/main=a8c4406). Commits: ace3327 prover RED-Tests, f1eddb9 warden WebUI-Assets, 89281c8 governance Doku, 9d3a32b prover R2 F1-Tests, b12118e warden F1/F2-Fix. Gates final @b12118e: Test-Gate R2 PASS (node --test 54/54, bats tests/unit 9/9, node --check, go vet, go test ./... -race, check-docs --strict 0/473, doctor 0 errors), Judge final PASS, Devil/Review R2 PASS (paladin; F1 calculate error handling + F2 data-state behoben), Documentation R2 PASS (chronicler). PR #174 required checks lint/test/hooks/Analyze go/python/Dependency Review gruen. WebUI bilingual, login gate, polling 500ms/5s timeout, lokalisierte Zustaende, Verlauf/Admin-Verlauf, Trace-Adoption; keine Secrets/externe Ressourcen. Alle ACs #1-#4 erfuellt.

---
<!-- COMMENTS:END -->
