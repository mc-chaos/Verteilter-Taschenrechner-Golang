# Project start

[README](../README.md) → [docs/index.md](index.md) → **project-start.md**

What applies from the start signal onwards. Pre-project rules: [workflow.md](workflow.md).
Back-reference: [AGENTS.md](../AGENTS.md)

## 1. Start signal

Project start is reached when:

- `backlog init` has been run,
- milestone `M1` is defined,
- the task obligation is active,
- the clarification questions are answered.

### Clarification before the start

**Principle:** The orchestrator makes no assumptions about tools,
versions, version managers, frameworks, package managers, test strategy,
interfaces or target environment. If it cannot substantiate a decision from the
project description, it asks. Many follow-up questions are welcome, not
annoying.

**Missing tools:** If a tool is missing, the orchestrator reports it and
asks. It does not install it, does not replace it and does not assume a
version.

**Question catalog:** Before the start the orchestrator clarifies:

- runtime and version,
- version manager (`nvm`, `volta`, `fnm`, `asdf`, `uv`, `rustup`) and whether
  it is available,
- package manager,
- test framework and test types,
- web UI and frontend stack,
- database and migrations,
- interfaces and protocols,
- deployment, containers and target environment,
- naming and language conventions, including two mandatory questions:
  - **Language of the project documentation:** everything written in the
    project (docs, README, CHANGELOG, backlog tasks, code comments where
    required). The default is German; another choice is possible and is
    justified. In this project English was chosen for the documentation (see
    [docs/SPECS.md](SPECS.md) FR-036).
  - **Language of the chat interface:** the language in which the agent
    answers the human. The default is German; another choice is possible and
    is justified. In this project German.
- language servers (LSP): which languages and servers the project needs,
  whether they are available and how they are procured project-locally (see
  [docs/lsp.md](lsp.md), no global installations),
- MCP integrations: which MCP servers and tools development uses,
  how they are configured (project configuration such as `opencode.jsonc`
  or the agent configuration) and which permissions they receive,
- GitHub connection: `gh` is installed and signed in,
- repository visibility on GitHub: public or private,
- test paths of the language: which directories contain tests (for example
  `*_test.go` next to the code, `tests/acceptance/`); afterwards the blocks
  in the role hook and the host configuration are adjusted,
- installed skills and their review status
  ([skills-review.md](skills-review.md)),
- assignment of skills to roles: every role needs at least one
  project-language-specific skill; stack-specific skills are installed but
  not assigned by default; the candidates for the project start are:
  `rf-language`, `rf-setup`, `rf-browser`, `rf-requests`, `rf-restinstance`,
  `rf-python-library` (Robot Framework), `playwright-best-practices`,
  `e2e-testing-patterns`, `webapp-testing`, `javascript-testing-patterns`,
  `breakdown-test`, `structured-autonomy-generate`,
  `structured-autonomy-implement`, `git-guardrails-claude-code`,
  `docker-compose`, `linux-administration`, `secrets-management`,
  `k8s-security-policies`, `sql-code-review`, `ci-cd-security`, plus the Go
  skills `go-documentation`, `go-linting`, `go-style-core`, `golang-testing`,
  `golang-code-style`, `golang-error-handling`, `golang-concurrency`,
  `golang-benchmark`, `golang-samber-slog`, `golang-samber-do`,
  `golang-samber-hot`, `golang-samber-lo`, `golang-samber-mo`,
  `golang-samber-oops` and `golang-samber-ro` (review pending, see
  [skills-review.md](skills-review.md)). `fastapi-python`,
  `nodejs-backend-patterns` and `typescript-best-practices` are not installed
  but are still listed in the `fixer` skill lists of the presets `opencode-go`
  and `free` in `.opencode/oh-my-opencode-slim.json`; `vitest` is likewise
  not installed (listed in the `fixer` and `validator` skill lists),
- preferably best-practices, review and documentation skills of the
  respective programming language and framework; the standard for
  documentation skills is the
  [documentation best practices](best-practices-code-dokumentation.md),
- acceptance criteria and definition of done.

Skill review is mandatory, not optional: a skill without a review entry is
not used, and a role without a project-language-specific skill stays
unassigned until clarified.

**Process:** Questions are asked in summarized blocks, not individually.
The human's answer is binding. Answers are recorded at the existing
places: in the technology table of
[docs/PROJECT.md](PROJECT.md), as assumptions in section 8 of
[docs/SPECS.md](SPECS.md) and for decisions with alternatives as an ADR under
`docs/adr/`. Versions belong in the project's dependency file
(`engines` in `package.json`, `.nvmrc`, `requires-python` in `pyproject.toml`,
the `go` directive in `go.mod`), not in [docs/tools.md](tools.md), which
deliberately stays version-free.

**Blockade:** An open question blocks the start. Deciding "provisionally" is
not allowed. Only an explicit instruction from the human to decide themselves
is an exception; the decision is then recorded as an ADR with a rationale.

**Self-test:** If the orchestrator cannot point to the place in the
project description that answers a question, it asks.

**Grounds for suspicion:** A project start without a single follow-up question
is suspicious, unless the description is demonstrably complete.

Details: [Section 8](principles.md#8-no-assumptions-about-the-goal)
and
[AGENTS.md, section 0](../AGENTS.md#0-der-orchestrator-macht-nichts-selbst).

Until then the pre-project rules apply: branch and worktree according to
`{{branch-name}}`, no milestone, no task ID.

### GitHub repository settings

At the GitHub repository of a new project the following is set at the start:

- **Branch protection for `main`:** pull requests only, no force-push, no
  direct pushes, "Require conversation resolution before merging" active.
  Required status checks only once the CI workflows exist (M9).
- **`delete_branch_on_merge = true`:** delete the branch after the merge.
- **Wiki disabled.**
- **Repository description and topics set.**

**Note:** For private repositories branch protection is available only with
GitHub Pro. Without Pro (and as long as the repository is private) it stays
inactive and `main` is technically pushable.

**Note:** Code Scanning (CodeQL) and Secret Scanning are free on public
repositories; private repositories require GitHub Advanced Security. If code
scanning is not enabled, the CodeQL workflow fails on upload. Clarify at the
project start whether the repository is public or GitHub Advanced Security is
available.

### Check points and markers

The hook `.githooks/hooks/pre-commit/070-project-start` checks the
project start on every commit. It is **inactive** as long as `backlog/` is
missing (pre-project exception).

**Directly checked points:** Git repository, `backlog/` present,
milestone `M1` defined, `gh` connection, LSP configuration and
MCP configuration in `opencode.jsonc`.

**Marker obligation for points that cannot be checked:** The keys are in
`scripts/lib/project-start-checks.sh` (function
`project_start_marker_keys`) and are binding there; this documentation does
not enumerate them as a second truth but refers to the library.
Markers live under `docs/projekt-start/<key>.ok`, need not be empty
and must contain the evidence (date, checker, proof).

**Waiver:** If a point is not applicable for a project (e.g. no
MCP server), this is recorded in `docs/projekt-start/<key>-entfaellt.ok` with a rationale;
the point then counts as waived, not as an error.

**Who writes markers:** Not the orchestrator; it has no write authority
over `docs/`. Markers are written by the subagent who performed the check,
or by the human.

**Emergency brake:** `PROJECT_START_CHECK=off` skips the check. It is
allowed only on express instruction of the human.

`scripts/doctor.sh` reports the same state in the section `== Projektstart ==`.

## 2. Milestones

Milestones use `M<number>` and, if needed, `M<number>.<number>` (for example
`M1` and `M1.1`). Their status values are `geplant`, `aktiv`, `abgeschlossen`
and `abgebrochen`. The order of the milestones is governed by
[task-management.md](task-management.md#6-milestones).

Every milestone is created in the backlog and tracked in the milestone table of
[docs/PROJECT.md](PROJECT.md). The table is maintained by another subagent and
is not duplicated here. From project start every branch and worktree belongs
exactly to one task and follows the
[branch pattern](workflow.md#1-branch-naming-convention).

A milestone is complete when **all** epics, stories and tasks under it are
complete, gate evidence is linked, its metrics are recorded and a retro has
been held. The check is explicit and not implied by "all tasks":

```bash
scripts/backlog.sh task list --plain
scripts/backlog.sh task list --plain -p <epic-id>
```

Every epic and story is checked individually for open children. A
`Cancelled` child counts as closed but not as done
([task-management.md](task-management.md#7-task-status)); it needs its reason
comment and an explicit note in the milestone. Completed and abandoned
milestones remain in the table with their status; their tasks move to the
backlog archive.

### M1: Walking skeleton

- Thin end-to-end slice through all planned components.
- Locally runnable, with at least one end-to-end acceptance test.
- Only then build out breadth and depth.
- A milestone M1 without a runnable vertical slice is not a stage but a
  collection of parts.

## 3. Spikes

- Timeboxed, insight goal instead of delivery goal.
- Result: decision plus a short report.
- Spike code is not merged; it is discarded or rewritten.
- A spike without an answer to the initial question is a lost task.

## 4. Decisions and spec delta

Every decision with alternatives is recorded: context, options,
chosen option, rationale, consequences, date, author. Storage: ADR under
`docs/adr/` following the [binding ADR template](adr/README.md).

If a decision changes the specification, a delta belongs to it:

- before (verbatim),
- after (complete),
- reason,
- impact on contracts and tests.

A silent rewrite is drift and a finding.

## 5. Gates

Before the gate chain stands **Spec before code**: the specification (or
spec delta) is present before the first line of code and named in the task.
Implementation without specification counts as a process finding and is not
checked.

Order: **Test → Judge → Devil → Review → Documentation → Merge.**

- **Test — validator agent:** checks formatters, linters and tests and provides
  commands, exit codes and logs. Does not check whether the acceptance criteria
  are met.
- **Judge — skill `judge` (`.agents/skills/judge/`):** checks whether all
  acceptance criteria are met and all evidence is present. Additionally
  checks that the specification or spec delta is named in the task and
  current, and that the changes concern only the described task — nothing
  from a later task or milestone is pulled forward. Additionally checks that
  the status history is plausible: the task was at least once `In Progress`,
  and there is no `Done` without a merge. Does not check code quality. The
  skill is created by another subagent.
- **Devil:** before implementation the agent `skeptic` (if installed in the
  host) tries to break the proposal deliberately; for finished changes the
  security agent `paladin` takes over. If `skeptic` is not available,
  the orchestrator takes the opposing position and notes this in the vote.
- **Review — `paladin` plus the review method from
  [docs/templates/review.md](templates/review.md):** checks security and
  review findings. Possible votes: `pass`, `fail`,
  `fail-mit-Auflagen`.
- **Documentation — `chronicler`:** updates `CHANGELOG.md`,
  `README.md`, `SECURITY.md` and `docs/*.md`.
- **Merge — orchestrator:** merges only when all gates are green. Before
  merging it checks with `backlog task view <task-id>` that the task is not
  on `To Do` or `Blocked`.

Every checking agent writes its vote **itself into the backlog task**:

```bash
backlog task edit <task-id> \
  --comment "Test: pass. Eleven checks exit 0, 105 tests. Evidence:
docs/nachweise/<task-id>.md" \
  --comment-author validator
```

The orchestrator transcribes no vote. It checks with
`backlog task view <task-id>` whether all five votes (test, judge, devil,
review, documentation) are present and routes.
Long evidence is stored as a file under `docs/nachweise/<task-id>.md` and
linked from the task.

- `fail` without a nameable defect is invalid.
- **The orchestrator does not build and does not check.** It has no write
  right; see [AGENTS.md, section 0](../AGENTS.md#0-der-orchestrator-macht-nichts-selbst).
  A finding goes back to the subagent who wrote the file.
- At most three rounds per task and gate, then `Blocked`.
- The same error in two tasks: mandatory retro.

### Return contract for checking agents

A checking agent writes its vote into the backlog task and answers
the orchestrator with **at most 150 words**:

- the vote,
- one line with `file:line` per open condition,
- the path of the evidence file, if it created one.

The rationale belongs in the task comment, not in the answer. A report of 1500
words costs the orchestrator context without enabling a decision. The
orchestrator does not read it.

An agent that does not respect this limit is a finding against the assignment,
not against the checked change.

### Wave gates

With parallel subagents of the same wave, a shared gate chain may run instead
of one chain per task, if all involved tasks share the same base, the same
toolchain and disjoint write scopes.

The orchestrator must justify this in the task comment. Without justification
the chain per task applies.

### Keep the order of the gates

The gates run **one after another**, not in parallel. Judge checks whether the
acceptance criteria are met **and the evidence is present**. If judge starts
before the test gate has filed its vote, it does not find the evidence
and must award `fail` — even though the matter is fine in substance. That
is a process error and not a defect of the change.

Binding order:

1. Run **Test** and file the vote.
2. Run **Judge** with the test vote as input.
3. Run **Devil** and **Review**.
4. Run **Documentation**.
5. **Merge** only once all five votes (test, judge, devil, review,
    documentation) are present and green.

Devil and review may run in parallel with steps 1 and 2 because they check
the code and not the test evidence. Judge may not. Documentation runs as the
last gate before the merge.

### Checkers without write permission

A read-only checker cannot create a file. But it can call the
`backlog` CLI — that is a normal tool and not a write access to a file that
would be denied to it.

Binding procedure:

- The checker writes its vote itself with
  `backlog task edit <task-id> --comment ... --comment-author <agent>`.
- Transcription by the orchestrator is **inadmissible**. It bloats the
  orchestrator context and violates
  [AGENTS.md, section 0](../AGENTS.md#0-der-orchestrator-macht-nichts-selbst).
- If a checker truly has no CLI tool, it is not used as a checker;
  instead a writing agent applies the check method. The judge skill is the
  model for this.
- The orchestrator never accepts a vote as text.

### Formatting rules for votes

A vote is a versioned Markdown file and is subject to the same
checks as any other file. For `.editorconfig`, `indent_size = 2` applies;
the `EDITORCONFIG_EDITORCONFIG_CHECKER` rejects every line whose
leading spaces are not a multiple of two. Continuation lines under
a numbered list are therefore indented with **four** spaces,
not three or five.

`scripts/normalize-markdown.sh` corrects this before the commit:

```bash
scripts/normalize-markdown.sh docs/nachweise/
```

Votes live in the backlog task and are generated by the CLI; they are not
subject to this check.

The script changes only indentation, never content.

Foundations for the gates: [Testing](testing.md) and
[Observability](observability.md).

## 6. Task completion and evidence

The binding general definition of done is in
[AGENTS.md, section 6](../AGENTS.md#6-definition-of-done). This section
describes the task-related gate evidence and neither replaces nor duplicates
it.

For the task gate evidence before the merge (test evidence in detail:
[testing.md](testing.md)):

1. Acceptance criteria met and evidenced.
2. A failing test documented that fails without the change.
3. Formatter, linter, tests green.
4. Review `pass`, no open veto, no open security finding "high".
5. Documentation updated in the same task.
6. No new `TODO` comments without a task.

After the merge:

1. The platform default subject of the merge commit stays unchanged; task ID
    and milestone need not be there and are evidenced in the task and pull
    request.
2. Verification on the merge result is green.
3. Evidence linked in the task.
4. The lane, or `fast-generic`, sets the task to `Done` with a closing
    comment (PR number, merge commit, evidence path):

    ```bash
    scripts/backlog.sh task edit <task-id> -s "Done" \
      --comment "Merged: PR #<number>, merge commit <sha>, evidence docs/nachweise/<task-id>.md" \
      --comment-author <agent>
    ```

    This is the order: the merge is done by the orchestrator, the status by
    the lane. The orchestrator sets no status.

## 7. Metrics

Per milestone: cycle time per task (median), rework share, gate failure rate,
blocked time, tokens per start (bytes / 4), red incidents.

Without numbers, the retro is a conversation, not an improvement.

## 8. Startup check

```bash
scripts/doctor.sh
```

Checks hook installation (including `core.hooksPath` and symlink target),
executability of the hook scripts and `uv`/`python3` if `pyproject.toml`
or `uv.lock` is present. `skills-lock.json` is validated with `jq`, or with
`python3` as a fallback; without both tools there is a warning. A
missing `backlog/` is also reported as a warning. Exit 1 only occurs
on real errors.
