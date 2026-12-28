---
id: TASK-34.5
title: Rebuild Redis Streams RESP client internal/stream
status: Done
assignee:
  - smith
created_date: '2026-12-28T15:50:42Z'
updated_date: '2026-12-28T16:57:21Z'
field_updated_at:
  status: '2026-12-28T16:57:21.555Z'
  content: '2026-12-28T16:57:21.555Z'
labels: []
milestone: m-13
dependencies:
  - TASK-34.2
references:
  - docs/architecture.md
  - docs/SPECS.md
  - docs/adr/ADR-002-async-jobs-redis-streams.md
parent_task_id: TASK-34
type: feature
ordinal: 115000
workflow_history:
  - at: '2026-12-28T15:50:43Z'
    status: To Do
  - at: '2026-12-28T16:12:53Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T16:57:21Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
M13 Restart v2 rebuild step 4: recreate the minimal Redis Streams RESP2 client from docs/architecture.md and the Redis Streams ADR. Prover writes red tests first; smith implements internal/stream to green.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/stream implements a stdlib RESP2 client with New(conn), Close, Add (XADD), Read (XREAD with COUNT/BLOCK), CreateGroup (XGROUP CREATE MKSTREAM), ReadGroup (XREADGROUP) and Ack (XACK) plus Entry and DefaultReadBlock
- [x] #2 Protocol handling covers RESP simple/bulk/array/integer/error replies, null replies, context cancellation/deadlines and malformed reply errors against an in-process fake Redis connection
- [x] #3 Tests cover all client methods and parser edge cases without an external Redis; go test ./... -race passes
- [x] #4 Docs/CHANGELOG updated and docs gates green
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Worktree anlegen 2. prover: rote Tests fuer internal/stream (RESP2-Parser, Add, Read, CreateGroup, ReadGroup, Ack, Kontext/Deadline) 3. smith: internal/stream implementieren 4. Doku/CHANGELOG, Gates (Test/Judge/Devil/Review/Documentation), PR, Merge
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: orchestrator
created: 2026-12-28T16:12:53Z

---

Start: Worktree worktrees/M13/task-34.5-stream, Branch M13/task-34.5-stream auf main 41aefd3. TDD: prover schreibt Tests vor Implementierung; smith implementiert internal/stream.

---

author: validator
created: 2026-12-28T16:22:41Z

---

Test-Gate: PASS. Worktree task-34.5-stream @88ec03d, status clean, diff 41aefd3..HEAD nur fake_test.go/stream_test.go/stream.go/CHANGELOG.md. git diff --check 0; gofmt -l leer; go vet ./... 0; go test ./internal/stream -race -count=1 0 (31 Top-Level-Tests, 0 FAIL); go test ./... -race -count=1 0. Inhalte: stdlib-only RESP2 (Simple/Error/Integer/Bulk/Array inkl. null), Entry, DefaultReadBlock, New/Close/Add/Read(COUNT/BLOCK)/CreateGroup(MKSTREAM)/ReadGroup(XREADGROUP >)/Ack(XACK), ctx/Deadline, net.Pipe-Fake ohne externe Libs; TDD 53f5bb1 vor 470f389, Spec-Refs vorhanden. check-docs --strict 0; doctor 0 (0 Fehler, 46 Warnungen, 2 n/a); bats tests/unit 6/6. golangci-lint nicht installiert. Logs: /tmp/opencode/task-34.5/.

---

author: judge
created: 2026-12-28T16:24:11Z

---

Judge: pass. AC#1-#4 erfuellt/belegt: internal/stream/stream.go (New/Close/Add XADD/Read XREAD COUNT+BLOCK/CreateGroup XGROUP CREATE MKSTREAM/ReadGroup XREADGROUP/Ack XACK, Entry, DefaultReadBlock, ctx/Deadline via SetReadDeadline); 31 Top-Level-Tests ueber net.Pipe-Fake (fake_test.go), go test ./... -race -count=1 grün, go vet 0. Specs vorhanden+referenziert (docs/architecture.md:180-183,233-234; docs/SPECS.md:64,70,76,273-278; ADR-002:29-31). Diff 41aefd3..HEAD nur CHANGELOG.md+internal/stream/* (kein spaeterer Task). Status ToDo->InProgress, kein Done. TDD 53f5bb1<470f389<88ec03d; Test-Gate-Vote #2 vorhanden.

---

author: warden
created: 2026-12-28T16:25:37Z

---

Devil: fail. F1 desync on aborted blocking read: do() sets read deadline to ctx.Deadline (stream.go:167-173); when XREAD/XREADGROUP is aborted by a shorter context deadline, readReply fails and do returns ctx.Err() without closing/poisoning the conn. In-flight reply is then read by the next command (stale null array -> expectBulk error, connection off-by-one). Proof: deadline-cancelled XREAD BLOCK 5000, then Add. Fix: Close conn on read abort. F2 risk: unbounded alloc make([]byte,n+2) stream.go:236 and make([]respValue,n) stream.go:255 accept e.g. 073741824/*1073741824 -> OOM; cap lengths.

---

author: warden
created: 2026-12-28T16:25:37Z

---

Review: fail-mit-Auflagen. Bug/Risk F1: connection desync after context deadline aborts a blocking read (stream.go:167-173/172-178): conn not poisoned, next command reads stale reply -> wrong results; Fix: Close conn on read timeout; Folge: intermittent corruption of shared conn under request deadlines. Risk F2: unbounded bulk/array allocation (stream.go:236,255) -> cap to proto-max-bulk-len. Lean F3: ReadBlock doc (stream.go:39-42) claims BLOCK sent for XREADGROUP but ReadGroup (stream.go:120) never sends BLOCK -> fix comment or impl. go test ./internal/stream/ ok (exit 0).

---

author: validator
created: 2026-12-28T16:35:21Z

---

Test-Gate final (HEAD 7a51434, Fixes 5077b16/f9f0efa/7a51434): PASS mit Flake-Hinweis. status leer, diff nur internal/stream/* + CHANGELOG.md, diff --check 0, gofmt leer, vet 0, go build 0, stream-Tests 37 PASS/0 FAIL (-race), checks/docs/bats 6/6 alle 0. Inhalt: Poison/Close bei abgebrochenem Blocking-Read, Oversize-Bulk/Array/int64-Overflow-Tests, fake_test errcheck bereinigt, ReadBlock-Doku nur XREAD. Hinweis: erster go test ./... -race Lauf Exit 1 (TestAbortedBlockingReadPoisonsConnection, 3s-Guard, stream_test.go:536); isoliert 3x und voller Retry Exit 0 - Schutzfenster unter Last knapp. Logs: /tmp/opencode/task-34.5-final/.

---

author: warden
created: 2026-12-28T16:37:12Z

---

Devil (Re-Review @7a51434): fail-mit-Auflagen. F1/F2/F3 fixed and well-tested (deterministic poison test, oversized-array child-process test). New F4 (watcher race): stream.go:198-211 — watcher sets SetReadDeadline(time.Now()) (line 202) before do() sets the real deadline (207-211); if ctx.Done fires in that window for a no-deadline context, line 210 (time.Time{}) overwrites it, the read blocks the full server BLOCK and returns success (empty entries) instead of context.Canceled. Fix: set the read deadline before spawning the watcher (or re-check ctx.Err() after line 211).

---

author: warden
created: 2026-12-28T16:37:12Z

---

Review (Re-Review @7a51434): fail-mit-Auflagen. F1 conn-desync fixed (poisonLocked on ctx abort, stream.go:220). F2 unbounded RESP lengths fixed (bulk cap 512MiB :280, array cap 1<<20 :303, ParseInt-64). F3 ReadBlock doc fixed (line 57, XREAD only). Open F4 (race, stream.go:198-211): lost ctx.Done signal in the watcher-spawn->deadline-set window makes a deadline-less cancel block and return success instead of aborting; Fix: set deadline before spawning watcher. go test ./internal/stream -race -count=1 ok (exit 0).

---

author: validator
created: 2026-12-28T16:49:58Z

---

Test-Gate final (HEAD d7541da, F4/F5-Fixes d7541da): PASS. status leer, diff nur internal/stream/* + CHANGELOG.md, diff --check 0, gofmt leer, vet 0, build 0. stream -race: 39 Top-Level-Tests PASS/0 FAIL (count=1 und count=3 stabil, 8.0s), go test ./... -race 0. check-docs 0, doctor 0 (0 Fehler), bats 6/6. Geprueft: Read-Deadline vor Watcher gesetzt, jeder Read-Fehler poisons, TestReadTimeoutBeforeContextExpiryPoisonsConn, F1/F2-Tests gruen, Abort-Guards 10s. Logs: /tmp/opencode/task-34.5-final2/.

---

author: warden
created: 2026-12-28T16:51:00Z

---

Devil (Re-Review R3 @d7541da): pass. F4 fixed (read deadline set before watcher spawn, stream.go:193-199; watcher can no longer be overwritten). F5 fixed (every read error poisons conn, :226; ctx.Err returned when set). No new issues: watcher always drained via close(stop)+<-done before deadline reset (:216-218), no goroutine leak, poisonLocked idempotent under held mu, no nested locking/deadlock. go test ./internal/stream -race -count=3 ok (exit 0).

---

author: warden
created: 2026-12-28T16:51:00Z

---

Review (Re-Review R3 @d7541da): pass. F4 lost-wakeup race and F5 read-timeout desync both resolved. Verified full do(): deadline set before watcher, stop drained before reset, any read error poisons (correct - server error replies like -ERR parse as values and reach expect* handlers, so legit replies are unaffected, only I/O/parse/timeout errors poison). go test ./internal/stream -race -count=3 ok, go test ./... -race -count=1 ok (exit 0).

---

author: warden
created: 2026-12-28T16:51:00Z

---

Documentation: pass. CHANGELOG.md (88ec03d) truthfully and briefly records the rebuilt client incl. context/deadline handling (subsumes poisoning; RESP length caps are internal hardening, not a user-facing contract). README already lists internal/stream (line 92); docs/architecture.md 233-234 already document XADD/XREAD/XREADGROUP/XACK. No README/SECURITY.md/docs change needed for TASK-34.5 (client talks to a trusted local Redis).

---

author: judge
created: 2026-12-28T16:51:48Z

---

Judge final @d7541da: pass. AC#1-#4 belegt: stream.go New/Close/Add/Read/CreateGroup/ReadGroup/Ack/Entry/DefaultReadBlock, RESP2 null/error/ctx/Deadline (stream.go:197-233, F4/F5-Fixes). 39 Tests, net.Pipe-Fake, go test ./... -race -count=1 gruen. Spec-Refs vorhanden. Gates gruen: Test final PASS (#9), Devil R3 pass (#10), Review R3 pass (#11), Documentation pass (#12). Diff 41aefd3..HEAD nur internal/stream/*+CHANGELOG.md; Status InProgress (kein Done vor Merge); TDD 53f5bb1<470f389.

---

author: validator
created: 2026-12-28T16:55:51Z

---

Test-Gate final (HEAD d991490, CodeQL-Cast-Fix d991490): PASS. status leer, diff nur internal/stream/* + CHANGELOG.md, diff --check 0, gofmt leer, vet 0, build 0. stream -race 39 Top-Level-Tests PASS/0 FAIL; go test ./... -race 0; check-docs 0; doctor 0 (0 Fehler); bats 6/6. grep 'int(' in stream.go: 0 Treffer (keine narrowing casts), Overflow-Tests gruen, Testdateien seit 3d92898 unveraendert. Logs: /tmp/opencode/task-34.5-final3/.

---

author: warden
created: 2026-12-28T16:55:52Z

---

Devil+Review (R4 @d991490): pass. CodeQL-Fix korrekt: ':' speichert Rohstring, expectInt konvertiert via strconv.Atoi (Overflow -> 'out of range'-Fehler, kein int64->int-Cast); Laengen via Atoi mit gleicher Validierung (negativ/-1-Null/Oversize-Caps), Fehlermeldungen konsistent. F1-F5 unberuehrt (do/watcher/poison/parser-caps identisch). go test ./internal/stream -race -count=1 ok (exit 0).

---

author: judge
created: 2026-12-28T16:56:19Z

---

Judge final @d991490: pass. AC#1-#4 weiterhin erfuellt; CodeQL-Fix expectInt via strconv.Atoi ohne int64->int-Casts (stream.go:366-374), keine narrowing casts. 39 Tests -race gruen. Gates: Test final PASS (#14), Devil+Review R4 pass (#15), Documentation pass (#12 unveraendert). Diff 41aefd3..d991490 nur internal/stream/*+CHANGELOG.md; Status InProgress (kein Done vor Merge).

---

author: orchestrator
created: 2026-12-28T16:57:21Z

---

Closed: PR #158 merged (merge commit 89f9a0f, 2026-12-28T16:57:04Z). Worktree/branch removed, main synced (origin/main...main 0 0). Commits: 53f5bb1 prover red tests, 470f389 smith stream client, 88ec03d CHANGELOG, 5077b16 prover overflow/errcheck, f9f0efa prover F1/F2 tests, 7a51434 smith F1/F2/F3 + CodeQL fixes (poison on abort, bulk 512MiB/array 1<<20 caps, ReadBlock doc), b78e492 prover guard hardening, 3d92898 prover F5 red test, d7541da smith F4/F5 fixes (deadline before watcher, poison on every read error), d991490 smith strconv-based integer conversion (CodeQL). Gates: Test PASS final (39 tests, -count=3 stable, docs gates green), Judge final PASS, Devil PASS R4, Review PASS R4 (F1-F5 resolved: conn desync after aborted blocking read, unbounded RESP allocation, ReadBlock doc, watcher/deadline race, read timeout before ctx expiry not poisoning), Documentation PASS (warden fallback; CHANGELOG updated, README/architecture consistent). Required PR checks green (Analyze go/python, Dependency Review, hooks, lint, test); acceptance/CodeQL skipped at final run.

---
<!-- COMMENTS:END -->
