---
id: TASK-34.4
title: Rebuild PostgreSQL store and migrations internal/store
status: Done
assignee:
  - smith
created_date: '2026-12-28T15:19:54Z'
updated_date: '2026-12-28T16:12:50Z'
field_updated_at:
  status: '2026-12-28T16:12:50.549Z'
  content: '2026-12-28T16:12:50.549Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.2
references:
  - docs/architecture.md
  - docs/SPECS.md
  - docs/adr/ADR-004-postgres-history.md
parent_task_id: TASK-34
type: feature
ordinal: 114000
workflow_history:
  - at: '2026-12-28T15:19:54Z'
    status: To Do
  - at: '2026-12-28T15:37:24Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T16:12:50Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 3: recreate the PostgreSQL store and migration runner from docs/SPECS.md section 7.4, docs/architecture.md sections 4 and 6, and the persistence ADR. Prover writes red tests first; smith implements internal/store to green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/store provides Postgres with New, Save, Result, UpdateResult, History, HistoryForOwner, AdminHistory, Prune and ErrNotFound plus Calculation struct
- [x] #2 Embedded migrations under internal/store/migrations create the documented calculations schema including owner columns and status; Migrate applies new versions transactionally and is idempotent
- [x] #3 Tests with a hand-written database/sql driver cover all store methods, retention per owner, migration ordering and error propagation; go test ./... -race passes
- [x] #4 Docs/CHANGELOG updated and docs gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen 2. prover: rote Tests fuer internal/store (Store-Methoden, Migrationen, Retention) 3. smith: internal/store inkl. migrations/*.sql implementieren 4. Doku/CHANGELOG, Gates (Test/Judge/Devil/Review/Documentation), PR, Merge
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T15:37:24Z

---

Start: Worktree worktrees/M13/task-34.4-store, Branch M13/task-34.4-store auf main 0e172af. TDD: prover schreibt Tests vor Implementierung; smith implementiert internal/store und migrations/*.sql.

---

author: validator
created: 2026-12-28T15:51:11Z

---

Test-Gate: PASS — Worktree M13/task-34.4-store @ aafe01d (status clean, diff --check 0; scope 7 files: internal/store/{store,migrate,migrations/001_schema.sql,store_test,migrate_test,fakedriver_test}.go + CHANGELOG.md). gofmt/vet exit 0; go test ./internal/store -race -count=1 exit 0 (23/23 PASS); go test ./... -race -count=1 exit 0; golangci-lint nicht installiert. check-docs --strict exit 0 (469 Links); doctor exit 0 (46 ok, 46 Warnungen, 0 Fehler; v.a. uv.lock fehlt, Backlog-Meilenstein-Hygiene); bats tests/unit/ exit 0 (6/6). Inhalt: ErrNotFound/Calculation/Postgres mit New/Save/Result/UpdateResult/History/HistoryForOwner/AdminHistory/Prune (keep<=0 ohne SQL); Migrate transaktional mit schema_migrations + Skip, go:embed Migrations; Schema id/operator/left_operand/right_operand/result nullable/status/created_at TIMESTAMPTZ DEFAULT now()/owner_sub/owner_name, 2 Indizes, idempotent; handgeschriebener database/sql-Fake, keine externen DB/Mock-Libs; TDD ddb79c0 vor cff3953; Task referenziert SPECS/architecture/ADR-004.

---

author: judge
created: 2026-12-28T15:52:23Z

---

Judge: pass — AC#1: store.go:15 ErrNotFound, :18 Calculation, :36 New, :81 Save, :91 Result, :106 UpdateResult, :122/:128/:134 History/HistoryForOwner/AdminHistory, :140 Prune. AC#2: migrations/001_schema.sql owner_sub/owner_name/status/created_at DEFAULT now(); migrate.go:36 Migrate transaktional (:146 tx), geordnet (:90 sort), idempotent (:49 skip). AC#3: fakedriver_test.go handgeschriebener database/sql-Fake; 23 Tests (-race, bestaetigt: go test ./internal/store -race ok). AC#4: CHANGELOG.md +, check-docs --strict 0 (validator #2). SPECS 7.4/FR-024/FR-026, architecture 4/6, ADR-004 vorhanden und referenziert. Scope nur TASK-34.4. TDD ddb79c0 vor cff3953; Historie To Do, In Progress.

---

author: warden
created: 2026-12-28T15:54:25Z

---

Devil: Votum = fail. F1 blocking: FR-026/ADR-004 nicht umgesetzt - Save (store.go:81-87) ist nacktes ExecContext-Insert ohne Transaktion, ohne Advisory Lock (pg_advisory_xact_lock) und ohne Retention; Insert von Zeile 11 entfernt die aelteste Zeile nicht. Prune (store.go:140-149) rankt korrekt per owner, wird aber von nichts aufgerufen. Spez-Konflikt: architecture.md 4.3/5.1 (Retention nicht Teil des Insert, History-Worker intervall) vs FR-026/ADR-004. F2: FR-024 Akzeptanz created_at wird von DB gesetzt - Save bindet c.CreatedAt (Param 7, store.go:84) und ueberschreibt DEFAULT now(). F3: FR-027 - adminHistoryQuery (store.go:64-67) nur ORDER BY created_at DESC LIMIT, keine Union neueste-10-pro-User/Cap-30; Test AdminHistoryKeepsAllRowsPerOwner dokumentiert Abweichung. Parametrisierung, ErrNotFound/NULL, Migrations-Zeitreihenfolge/Rollback ok; go test gruen.

---

author: warden
created: 2026-12-28T15:54:25Z

---

Review: Votum = fail. F1 (Bug/Risk, store.go:81-87): FR-026 MUST offen - kein Advisory Lock, keine per-Insert-Retention im selben TX; Fall: Zeile 11 eines Owners bleibt erhalten. Fix: Insert + pg_advisory_xact_lock(hashtext(owner_sub)) + Prune im einen TX. Folge: unbegrenztes Wachstum. F3 (Spec, store.go:64-67): FR-027 Admin-Ansicht ohne per-User-Fensterung und Cap 30. Fix: row_number() partition by owner_sub, rn<=10, limit 30. R1 (Scale, migrate.go:143): Migrate ohne Lock; paralleler Start zweier Instanzen kollidiert am PRIMARY KEY version. F2 (Spec, store.go:84): created_at verbatim vs FR-024 klären. Tests decken nicht die fehlende Retention ab.

---

author: validator
created: 2026-12-28T16:04:05Z

---

Test-Gate Re-Validierung: PASS @ 44271d6 (status clean; diff --check 0; 7 erwartete Dateien). gofmt/vet 0; go test ./internal/store -race -count=1 exit 0 (32/32 PASS); go test ./... -race -count=1 exit 0; check-docs --strict exit 0 (469 Links); doctor exit 0 (45 ok, 47 Warnungen, 0 Fehler); bats tests/unit/ exit 0 (6/6); golangci-lint nicht installiert. F1 behoben: Save in TX mit pg_advisory_xact_lock(hashtext()), INSERT ohne created_at, DELETE-Retention neueste 10 je Owner, Rollback je Fehler, Tests. F2 behoben: created_at nur DB DEFAULT now(), INSERT 8 Spalten. F3 behoben: AdminHistory PARTITION BY owner_sub, rn<=10, ORDER BY created_at DESC, Cap 30 + Tests. R1 behoben: Migrate Session-Lock auf dedizierter Conn, Unlock auch bei Fehler, Migration je TX + Tests. TDD ae20914 vor 44271d6; Lint-Fixes d5f6b27/48dbdb2 vorhanden.

---

author: warden
created: 2026-12-28T16:06:22Z

---

Devil (Re-Validierung): Votum = pass. F1 behoben: Save (store.go:81-120) nimmt TX + pg_advisory_xact_lock(hashtext($1)) je Owner, INSERT ohne created_at, Retention-DELETE (rn > 10) im selben TX, Rollback bei jedem Fehlerpfad. F2 behoben: insertQuery ohne created_at -> DB DEFAULT now() (store.go:43-44). F3 behoben: AdminQuery PARTITION BY owner_sub rn<=10 + LIMIT $1, Cap 30 in AdminHistory (store.go:67-77, 190-196). R1 behoben: Migrate nimmt pg_advisory_lock auf dedizierter Conn, Unlock vor Close (LIFO), Unlock bei Fehler (migrate.go:58-74). Kein neuer Defekt; go test/vet gruen. Hinweis (nicht blockierend): ORDER BY created_at DESC ohne Tiebreaker -> bei identischem Timestamp nichtdeterministische Retenttion; magic 10 nicht als Konstante.

---

author: warden
created: 2026-12-28T16:06:22Z

---

Review (Re-Validierung): Votum = pass. Alle vier Findings belegt behoben; Transaktionsgrenzen/Advisory-Lock/Deadlock (Lock je Owner, Session-Lock je Conn) sauber; Rollback & Unlock-on-error abgedeckt; Insert-Spalten ohne created_at; Admin PARTITION/Rank/Cap; Kontextabbruch via conn/tx ctx propagiert. Tests decken Save-Retention/Order/Rollback, Admin-Union/Cap, Migrate-Lock/Unlock/Error ab. Restrisiko (R2, Lean/Scale, nicht blockierend): Ranking ohne id-Tiebreaker (store.go:59, 72, 120) macht Retention bei gleichem created_at nichtdeterministisch; Fix: id als sekundaeren Sortierschluessel. R3 (Lean): rn>10 und Cap-30 als benannte Konstanten. go test ./internal/store/ & go vet sauber.

---

author: validator
created: 2026-12-28T16:07:39Z

---

Test-Gate Nachpruefung Doku-Commit 68ce885: PASS. Worktree M13/task-34.4-store @ 68ce885, status clean; diff --check Exit 0 leer; Scope 8 erwartete Dateien (7 Store/CHANGELOG + docs/architecture.md). gofmt leer, go vet 0, go test ./... -race -count=1 0, check-docs --strict 0 (469 Links), doctor 0 (45 ok, 47 Warnungen, 0 Fehler), bats tests/unit/ 0 (6/6).

---

author: judge
created: 2026-12-28T16:07:57Z

---

Judge (final): pass — F1/F2/F3/R1 behoben. Save transaktional mit pg_advisory_xact_lock je Owner (store.go:49,:108-129) plus insert-time Retention (rn greater-than 10, :52-60) und DB-DEFAULT now() (created_at nicht im INSERT, :44); AdminHistory Union je Owner + Cap 30 (:83-90,:101-102,:174-182); Migrate-Lock (migrate.go:30-32). Tests 32/32 mit -race ok. FR-024/FR-026/FR-027, SPECS 7.4, ADR-004, architecture 4.3/5.1 konsistent. Scope nur TASK-34.4. Historie plausibel.

---

author: warden
created: 2026-12-28T16:08:41Z

---

Documentation: pass. CHANGELOG-Bullet deckt Insert-Retention (neueste 10 je Owner, Insert-TX, per-Owner Advisory Lock), created_at per DB, Admin-History Cap 30, Migrations-Lock, Fake-Driver-Tests ab. architecture.md 4.3/5.1 konsistent mit FR-024/FR-026/FR-027/7.4/ADR-004; keine widerspruechliche Aussage mehr. README/SECURITY nicht noetig: Store-Rebuild aendert weder Einstieg, Ports noch Rollen-/Least-Privilege-Modell.

---

author: validator
created: 2026-12-28T16:11:12Z

---

Test-Gate final (staticcheck-Fix c64e135): PASS. Worktree M13/task-34.4-store @ c64e135, status clean; diff --check Exit 0 leer; gofmt leer, go vet 0; go test ./internal/store -race -count=1 0 (32/32 PASS); go test ./... -race -count=1 0; check-docs --strict 0 (469 Links); doctor 0 (45 ok, 47 Warnungen, 0 Fehler); bats tests/unit/ 0 (6/6). QF1001: beide De-Morgan-Stellen in store_test.go korrekt vereinfacht, keine !(&&/||)-Muster mehr.

---

author: orchestrator
created: 2026-12-28T16:12:50Z

---

Closed: PR #157 merged (merge commit 41aefd3, 2026-12-28). Branch and worktree removed, main synced (origin/main...main 0 0). Commits: ddb79c0 prover tests, cff3953 smith implementation, aafe01d CHANGELOG, d5f6b27 prover staticcheck, 48dbdb2 smith errcheck, ae20914 prover red tests for F1/F2/F3/R1, 44271d6 smith fixes (insert-time retention under per-owner advisory lock, DB created_at, admin union cap 30, migrate advisory lock), 68ce885 governance docs alignment, c64e135 prover staticcheck. Gates: Test PASS final (32 store tests, docs gates green), Judge PASS final, Devil PASS, Review PASS (warden fallback, findings F1/F2/F3/R1 resolved), Documentation PASS (warden fallback; chronicler updated CHANGELOG and architecture 4.3/5.1). Required PR checks lint, test, hooks, Analyze (go), Analyze (python), Dependency Review all green; acceptance/CodeQL skipped.

---
<!-- COMMENTS:END -->
