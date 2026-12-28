---
id: TASK-34.6
title: >-
  Rebuild result and history workers internal/worker cmd/result-worker
  cmd/history-worker
status: Done
assignee:
  - smith
created_date: '2026-12-28T16:13:17Z'
updated_date: '2026-12-28T18:10:59Z'
field_updated_at:
  status: '2026-12-28T18:10:59.272Z'
  content: '2026-12-28T18:10:59.272Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.3
  - TASK-34.4
  - TASK-34.5
references:
  - docs/architecture.md
  - docs/SPECS.md
  - docs/adr/ADR-002-async-jobs-redis-streams.md
  - docs/adr/ADR-012-async-calculation-split.md
parent_task_id: TASK-34
type: feature
ordinal: 116000
workflow_history:
  - at: '2026-12-28T16:13:17Z'
    status: To Do
  - at: '2026-12-28T16:59:34Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T18:10:59Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 5: recreate the result-worker and history-worker from docs/architecture.md, SPECS FR-023/FR-026, ADR-002 and ADR-012. Prover writes red tests first; smith implements internal/worker and the two commands to green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/worker implements RetentionLoop, ProcessJob, and stream consumption loop with defined interfaces for pruner, dispatcher, result store and publisher
- [x] #2 ProcessJob decodes payload, evaluates via dispatcher, stores done/error via UpdateResult, publishes done/error JSON (CALCULATION_FAILED) to result stream; malformed payload or store error returns error
- [x] #3 cmd/result-worker and cmd/history-worker build with documented env vars (JOB_STREAM, RESULT_STREAM, REDIS_ADDR, CONSUMER_GROUP, CONSUMER_NAME, OPERATOR_URL, PG_DSN, HISTORY_KEEP, HISTORY_INTERVAL), consume group with ack, graceful shutdown and env validation
- [x] #4 Tests cover loops, job processing, error paths and env parsing without external services; go test ./... -race passes; docs/CHANGELOG and gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree worktrees/M13/task-34.6-workers, Branch M13/task-34.6-workers von main 47439e6. 2. prover: rote Unit-Tests fuer internal/worker (RetentionLoop, ConsumeLoop/Group-Loop, ProcessJob, Env-Konfiguration) und cmd/result-worker + cmd/history-worker ohne externe Dienste. 3. smith: Implementierung internal/worker, cmd/result-worker, cmd/history-worker. 4. CHANGELOG/Doku, Gates (Test/Judge/Devil/Review/Documentation), PR, Merge.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T16:59:34Z

---

Start: Worktree worktrees/M13/task-34.6-workers, Branch M13/task-34.6-workers auf main 47439e6. TDD: prover schreibt zuerst rote Tests; smith implementiert internal/worker und die beiden Kommandos.

---

author: validator
created: 2026-12-28T17:21:17Z

---

Test-Gate: PASS. Worktree M13/task-34.6-workers @ b7b40dc, status clean. git diff --check 0; gofmt -l leer; go vet ./... 0; go test ./internal/worker ./cmd/result-worker ./cmd/history-worker -race -count=1 0 (28 PASS/0 FAIL, 51 RUN, kein DATA RACE); go test ./... -race -count=1 0; go build ./... 0; scripts/check-docs.sh --strict 0; scripts/doctor.sh 0 (46 ok, 46 Warnungen/45 Backlog-Hygiene, 0 Fehler); bats tests/unit/ 6/6 0. Inhalt: RetentionLoop/ConsumeLoop/ProcessJob und beide cmd-Configs entsprechen architecture.md 4.1-4.3/5.2 (CALCULATION_FAILED best effort dokumentiert), TDD-Reihenfolge 8e929b7 vor bfe49b2, Task-Refs vorhanden, keine externen Dienste.

---

author: judge
created: 2026-12-28T17:23:24Z

---

Judge: pass. AC#1 internal/worker RetentionLoop/ConsumeLoop/ProcessJob + Interfaces Pruner/GroupReader/Handler/JobDispatcher/ResultStore/ResultPublisher (worker.go:24-55,69,104,147). AC#2 decode/evaluate/store done+error/publish CALCULATION_FAILED, malformed+store/publish error return err (worker.go:162-183,187-201; processjob_test.go:93-249). AC#3 beide cmd bauen, Env-Defaults/Validierung/PG_DSN pflicht, Graceful Shutdown via signal.NotifyContext, pgx stdlib, ConsumeGroup+Ack (cmd/result-worker/main.go:51-99,127-177; cmd/history-worker/main.go:33-86). AC#4 28 Tests ohne externe Dienste, go test ./... -race gruen (selbst ausgefuehrt), CHANGELOG aktualisiert. Specs referenziert+vorhanden (architecture 4.1-4.3/5.2, SPECS FR-023/FR-026, ADR-002/012). Diff nur TASK-34.6; go.mod nur pgx/v5+indirekt. TDD 8e929b7 vor bfe49b2; Test-Gate-Vote validator PASS. Status In Progress, kein Done vor Merge.

---

author: warden
created: 2026-12-28T17:26:44Z

---

Devil: fail. Die Aenderung ist brechbar. F1 internal/worker/worker.go:128 (Handle-Fehler) laeuft bis cmd/result-worker/main.go:167 log.Fatalf consume: ein einziger Job mit kaputtem JSON, eine Store-/Publish-Stoerung oder ein abgelaufener ctx beendet den ganzen Worker (os.Exit(1)); ein Crash pro Poison-Eintrag. F2 worker.go:168-177 behandelt operator.ErrUnavailable (unreachable, 5xx, read-error) wie einen Rechenfehler, speichert Status error, publiziert CALCULATION_FAILED und ackt: eine kurzzeitige Operator-Stoerung wird dauerhaft als Fehler verbucht statt retried. F3 worker.go:125-133 Ack ist all-or-nothing pro Batch; scheitert Eintrag N nach Erfolg von 1..N-1, wird nichts geackt (Duplikate bei Redelivery). F4 (Scale): ungeackte Eintraege werden nie neu zugestellt (ReadGroup liest nur >, kein XAUTOCLAIM), PEL waechst, ADR-012-Mitigation nicht implementiert. Tests gruen (go test ./internal/worker/... ./cmd/...).

---

author: warden
created: 2026-12-28T17:26:44Z

---

Review: fail. Konkret belegte offene Defekte. Bug F1 cmd/result-worker/main.go:167: log.Fatalf bei jedem Handler-Fehler, ein fehlerhafter oder transienter Eintrag legt den ganzen Worker lahm; Fix: nicht fatal, loggen und weiter, Poison-Eintraege acken bzw. dead-letter. Bug F2 internal/worker/worker.go:168-177: errors.Is(err, operator.ErrUnavailable) wird nicht unterschieden, transienter Operator-Ausfall wird als permanenter CALCULATION_FAILED verbucht und geackt; Fix: bei ErrUnavailable Fehler zurueckgeben, nicht acken. Risk F3 worker.go:128+132: Batch-Ack all-or-nothing, bei Teilfehler Wiederholung bereits publizierter Ergebnisse (Duplikate); Fix: je ID sofort acken. Scale F4 worker.go:104 + stream.ReadGroup: keine Redelivery von Pending, ADR-012-Mitigation fehlt, PEL waechst unbegrenzt. Minor F5 main.go:82-90 validateOperatorURL akzeptiert file:// trotz http(s)-Kommentar; F6 Shutdown mid-job: log.Fatalf statt Cleanup.

---

author: warden
created: 2026-12-28T17:26:44Z

---

Documentation: pass. CHANGELOG-Bullet (TASK-34.6) vorhanden und korrekt. docs/architecture.md 4.2 (Best-Effort-Formulierung) ist konsistent mit Code (worker.go:174-177, _ = und return nil) und Tests (processjob_test.go). README.md nennt beide Worker bereits; SECURITY.md-Placeholder (version/contact) ist vorbestehend, kein TASK-34.6-Bedarf. Hinweis, nicht blockierend: die Best-Effort-Ack-Entscheidung steht nur in architecture.md, nicht in ADR-012; ADR-012 sollte sie nachziehen.

---

author: validator
created: 2026-12-28T17:37:11Z

---

Test-Gate final (HEAD d6797a1, Review-Fixes 7d0e304): PASS. Worktree clean; diff umfasst nur erwartete 14 Dateien; git diff --check/gofmt/vet/build/check-docs/doctor/bats alle Exit 0 (doctor 0 Fehler, 47 Warnungen; bats 6/6); go test focused -race 0 (82 PASS/0 FAIL, 147 RUN, kein DATA RACE), go test ./... -race 0. Inhalt: ReadGroupPending XREADGROUP ID 0, ConsumeLoop Pending zuerst/Per-Entry-Ack/onError nil-safe/ctx-Cancel nil, ProcessJob ErrUnavailable ohne Update/Publish, validateOperatorURL nur http/https; Tests decken F1-F6; TDD 9b2f1bb vor 7d0e304.

---

author: warden
created: 2026-12-28T17:39:35Z

---

Devil (R2 @d6797a1): fail. F1-F6 sind behoben, aber neu brechbar. F7 internal/worker/worker.go:131+160-169: ein dauerhaft fehlschlagender Pending-Eintrag (kaputtes JSON oder Operator laenger down via ErrUnavailable) bleibt ungeackt und wird jede Iteration neu gelesen, gehandled und geloggt; die Pause greift nur bei len(pending)==0 && len(fresh)==0 (worker.go:131), also kein Backoff, keine Dead-Letter, kein Retry-Limit -> Hot Loop plus unbeschraenktes Log-Wachstum; bei pending>count (10) blockieren die ersten 10 alle weiteren (Head-of-Line). F8 worker.go:115 ReadGroupPending liest nur die eigene Consumer-PEL; pending eines gecrashten anderen Consumers wird nie reclaimt (kein XAUTOCLAIM). go test ./... -race -count=1 = 0.

---

author: warden
created: 2026-12-28T17:39:35Z

---

Review (R2 @d6797a1): fail-mit-Auflagen. F1-F6 verifiziert behoben (Per-Entry-Ack, ErrUnavailable ohne Side-Effects und unackt, onError+continue statt log.Fatalf, ctx-Cancel->nil, nur http/https URL, Pending-vor-Neu). Offene Auflagen: A1 (F7) worker.go:131+160-169 Backoff oder Dead-Letter fuer permanent fehlschlagende Pending-Eintraege, verhindert Hot Loop und Log-Flood bei Poison-Eintrag oder laengerem Operator-Ausfall. A2 (F8) worker.go:115/stream.go ReadGroupPending: Cross-Consumer-Recovery (XAUTOCLAIM) fehlt; pending verwaister Consumer bleiben haengen, obwohl ADR-012 Consumer-Group-Skalierung nennt. Kein funktionaler Bug mehr (F1-F6 weg), Tests gruen (go test ./... -race -count=1 = 0).

---

author: warden
created: 2026-12-28T17:39:35Z

---

Documentation (R2 @d6797a1): pass. docs/architecture.md 4.2 (d6797a1) konsistent mit Code und Tests: ErrUnavailable->unackt/Retry, Pending-vor-Neu, Per-Entry-Ack, Handler-Fehler geloggt ohne Loop-Stop, read/ack-Fehler stoppen, ctx-Cancel beendet sauber. CHANGELOG-Bullet (TASK-34.6) korrekt. README/SECURITY: kein Bedarf (README nennt beide Worker, SECURITY-Platzhalter vorbestehend).

---

author: validator
created: 2026-12-28T17:54:18Z

---

Test-Gate final (HEAD bd348d5, F7/F8-Fixes 1cd2679): PASS. Worktree clean; 14 erwartete Dateien; git diff --check/gofmt/vet/build/check-docs/doctor(0 Fehler,47 Warnungen)/bats(6/6) alle Exit 0; go test ./internal/stream ./internal/worker ./cmd/result-worker ./cmd/history-worker -race -count=1 Exit 0 (93 PASS/0 FAIL,164 RUN,kein DATA RACE); go test ./... -race -count=1 Exit 0. Inhalt: AutoClaim = XAUTOCLAIM ms/start/COUNT, parst [next,entries,deleted]; ConsumeLoop pending-first, Per-Entry-Ack, max. 3 Versuche dann Dead-Letter-Ack+onError, Fehler-Backoff, Idle-AutoClaim mit pendingClaimMinIdle 30s+Cursor; Tests decken F7/F8 ab; TDD cdadb1c vor 1cd2679.

---

author: warden
created: 2026-12-28T17:56:20Z

---

Devil (R3 @bd348d5): fail. F9 internal/worker/worker.go:222-234: Dead-Letter nach maxAttempts=3 (worker.go:32) gilt fuer JEDEN Handler-Fehler, auch transiente (operator.ErrUnavailable, Store-/Publish-Fehler); Backoff ist fest 20ms (worker.go:197-203, emptyReadPause), also ein Retry-Fenster von nur ~40-60ms. Operator/Redis/DB laenger down -> Job wird geackt und dauerhaft verworfen, ohne Ergebnis oder Fehler (Zeile bleibt pending). Damit ist der F2-Fix (unackt fuer Retry) faktisch auf 3 schnelle Versuche begrenzt. F10 worker.go:233 Dead-Letter-Ack speichert keinen Terminalstatus, auch echte Poison bleiben pending -> Frontend 504 statt explizitem Fehler. F11 worker.go:149 AutoClaim laeuft nur bei pending==0 && fresh==0 -> bei Dauerlast werden stale Pending gecrashter Consumer nie reclaimt. Tests gruen (go test ./... -race -count=1 = 0).

---

author: warden
created: 2026-12-28T17:56:20Z

---

Review (R3 @bd348d5): fail. F9 (Bug/Risk, Datenverlust): worker.go:222-234 dead-lettert jeden Eintrag nach 3 Handler-Fehlern ohne Unterscheidung transient (ErrUnavailable, Store, Publish) vs. deterministisch (Poison); festes 20ms-Backoff (worker.go:197-203) ergibt ein Retry-Fenster von ~60ms. Konkret: Operator 1s down -> alle Jobs geackt und verworfen, Zeile bleibt pending, kein Ergebnis. Fix: nur deterministische Poison (malformed, missing fields) dead-letteren; transiente Fehler mit exponentiellem Backoff unbeschraenkt bzw. bis Fehlerterminierung retries; Dead-Letter sollte Terminalstatus (error/timeout) persistieren. F10 worker.go:233 kein Terminalstatus beim Drop. F11 worker.go:149 AutoClaim nur im Idle. Doku konsistent, Tests gruen.

---

author: warden
created: 2026-12-28T17:56:20Z

---

Documentation (R3 @bd348d5): pass. docs/architecture.md 4.2 konsistent mit Code: 3-Fehler-Dead-Letter, XAUTOCLAIM 30s, Pending-vor-Neu, Per-Entry-Ack. Hinweis: die dokumentierte 3-Fehler-Drop-Policy ist die Ursache von F9 (transiente Fehler werden als Poison behandelt) - Design-, kein Doku-Defekt. CHANGELOG-Bullet (TASK-34.6) korrekt; README/SECURITY kein Bedarf.

---

author: validator
created: 2026-12-28T18:06:43Z

---

Test-Gate final (HEAD e0ad9eb, F9/F10/F11-Fixes 4354768): PASS. Worktree clean; 14 erwartete Dateien; git diff --check/gofmt/vet/build/check-docs/doctor(0 Fehler,47 Warnungen)/bats(6/6) alle Exit 0; go test ./internal/stream ./internal/worker -race -count=1 Exit 0 (85 PASS/0 FAIL,133 RUN,kein DATA RACE); -count=3 Exit 0; go test ./... -race -count=1 Exit 0. Inhalt: ErrPermanentJob-Sentinel; ProcessJob malformed permanent (mit ID best-effort UpdateResult+Publish), ErrUnavailable/Store/Publish nicht permanent; ConsumeLoop Dead-Letter nur permanent nach 3 Versuchen, transient nie acken + exponentielles Backoff, AutoClaim jede Iteration; Tests decken F9/F10/F11 ab; TDD b8d0a18 vor 4354768.

---

author: warden
created: 2026-12-28T18:08:09Z

---

Devil (R4 @e0ad9eb): pass. F9 behoben: transiente Fehler (ErrUnavailable/Store/Publish) werden in processEntries (worker.go:246) nie gezaehlt und nie geackt, nur onError+continue; exponentielles Backoff 20ms bis 5s (worker.go:39,208-211), Reset bei sauberer Iteration (worker.go:217). F10 behoben: terminalJobError (worker.go:355) schreibt best-effort Terminalstatus (UpdateResult error + CALCULATION_FAILED) fuer permanente Fehler mit calculation_id. F11 behoben: AutoClaim in jeder Iteration (worker.go:183) mit Cursor. Keine neue substantive Break. Minor non-blocking: F12 terminalJobError laeuft bei jedem der 3 Retry-Versuche -> 3 Duplikat-Publish im Result-Stream (dokumentiert 'each attempt'); F13 Backoff global pro Iteration -> ein einzelner persistent fehlschlagender Eintrag drosselt den Loop auf max 5s. go test ./... -race -count=1 = 0.

---

author: warden
created: 2026-12-28T18:08:09Z

---

Review (R4 @e0ad9eb): pass. F9/F10/F11 verifiziert behoben: transiente Fehler werden nie dead-lettered und backoffen exponentiell; terminalJobError persistiert Terminalstatus; AutoClaim reclaimt jede Iteration. Kein blockierender Befund. Minor non-blocking: F12 worker.go:355 terminalJobError wird pro Retry ausgefuehrt -> 3x Duplikat-Publish CALCULATION_FAILED in den Result-Stream (bounded, dokumentiert als 'each attempt'); F13 worker.go:208 globaler Backoff -> ein einzelner persistent transiente fehlschlagender Eintrag haelt den Loop bei max 5s. Tests gruen (go test ./... -race -count=1 = 0), TDD-Reihenfolge, Doku konsistent.

---

author: warden
created: 2026-12-28T18:08:09Z

---

Documentation (R4 @e0ad9eb): pass. docs/architecture.md 4.2 konsistent mit Code und Tests: transient vs. permanent (ErrPermanentJob), Terminalstatus best-effort, 3-Versuche-Dead-Letter nur fuer permanente Fehler, exponentielles Backoff, AutoClaim jede Iteration mit 30s und Cursor. CHANGELOG-Bullet (TASK-34.6) korrekt; README/SECURITY kein Bedarf.

---

author: judge
created: 2026-12-28T18:10:30Z

---

Judge final @e0ad9eb: pass. AC#1-4 weiterhin erfuellt; neue Qualitaet belegt: ErrPermanentJob (worker.go:44), transient ErrUnavailable ohne Side-Effects/unackt (322-326), Per-Entry-Ack (271,277), Pending-first (147), AutoClaim/XAUTOCLAIM jede Iteration (183), exponentielles Backoff (204-213), Dead-Letter nur permanent nach 3 (260-274), Terminalstatus best-effort (355-359), http/https-only URL (cmd/result-worker/main.go:81-89). Doku 4.2 konsistent (docs/architecture.md:115-153). Gates gruen: Test final PASS (validator #15), Devil/Review/Documentation R4 pass (warden #16-18). Diff 47439e6..e0ad9eb nur 14 erwartete Dateien; Status In Progress; Spec-Refs+TDD b8d0a18 vor 4354768 vorhanden.

---

author: orchestrator
created: 2026-12-28T18:10:59Z

---

Closed: PR #160 merged (merge commit 6f4050f, 2026-12-28T18:10:45Z). Worktree/branch removed, main synced (origin/main...main 0 0). Commits: 8e929b7 prover red tests, bfe49b2 smith worker+commands, 9bf8575 smith pgx v5.13.0 driver, b7b40dc governance CHANGELOG/architecture, 9b2f1bb prover F1-F6 red tests, 7d0e304 smith F1-F6 fixes (ErrUnavailable unacked, per-entry ack, handler errors via onError continue, pending read/ReadGroupPending, http/https URL), d6797a1 governance architecture, cdadb1c prover F7/F8 tests, b927c69 prover test fix, 1cd2679 smith F7/F8 fixes (AutoClaim/XAUTOCLAIM, retry limit/dead-letter, backoff), bd348d5 governance architecture, b8d0a18 prover F9/F10/F11 tests, 4354768 smith F9/F10/F11 fixes (ErrPermanentJob sentinel, transient retries with exponential backoff never acked, terminal status best effort, AutoClaim every iteration), e0ad9eb governance architecture. Gates: Test PASS final @e0ad9eb (85 stream/worker tests, -count=3 stable, go test ./... -race green, docs gates green), Judge final PASS, Devil PASS R4 (F1-F11 resolved; F12/F13 non-blocking), Review PASS R4, Documentation PASS R4 (warden fallback; CHANGELOG + architecture 4.2 updated). Required PR checks green (Analyze go/python, Dependency Review, hooks, lint, test); acceptance/CodeQL skipped.

---
<!-- COMMENTS:END -->
