# Agents

[README](../README.md) → [docs/index.md](index.md) → **agents.md**

Central overview of the agents: roles, permissions, duties and use.
Back reference: [AGENTS.md](../AGENTS.md)

## 1. Purpose

This file is the central and only agent overview of the project. It contains
the binding role and path assignment, the limits of the roles, and the
catalog of agents with duty, use and return or verdict. The role table here
is the sole truth for role, write authority and agent; it is not repeated in
other documents, only linked.

For an open human question, the orchestrator can consult the Council; a
majority verdict counts as the human's answer. Procedure and limits are in
[AGENTS.md](../AGENTS.md) section 4, the bus mechanism in
[communication.md](communication.md) section 1.

## 2. Roles and write authority

One branch, one role. Each role writes only in its area; other files are
requested via a task.

| Role | Write authority | Agent |
| --- | --- | --- |
| `orchestrator` | `AGENTS.md`, `.slim/codemap.json`, `codemap.md`, `*/codemap.md`, `backlog/` (via `backlog` CLI / `scripts/backlog.sh`) | `orchestrator` |
| `governance` | `docs/`, `README.md`, `CHANGELOG.md`, `SECURITY.md`, `.agents/`, `CLAUDE.md` | `chronicler`, `documenter` |
| `smith` | `cmd/`, `internal/`, `go.mod`, `go.sum` | `smith` |
| `prover` | `tests/`, `internal/*_test.go`, `cmd/*_test.go` | `prover` |
| `warden` | `podman-compose.yml`, `config/`, `services/db/`, `services/otel/`, `webui/`, `scripts/`, `.github/`, `.cursorrules`, `.githooks/`, `.tools/`, `opencode.jsonc`, `.megalinter.yaml`, `VERSION`, `.yamllint`, `.gitignore`, `.editorconfig`, `.dockerignore`, `.containerignore`, `.opencode/`, `skills-lock.json` | `warden` |
| `backlog` | `backlog/` | `fast-generic` |

The orchestrator may additionally write the bus store `.bus/**`; it remains
runtime state and is not committed. The hook allows `AGENTS.md`, the codemap
files (`.slim/codemap.json`, `codemap.md`, `*/codemap.md`) and `backlog/` for
`Role: orchestrator`. The orchestrator maintains `backlog/**` exclusively via
the backlog CLI or `scripts/backlog.sh` in the main checkout (see
[task-management.md](task-management.md) section 8).

Since 2026-12-27, per-agent permissions are defined natively in
`opencode.jsonc` under `agents.<id>.permissions`. The
`.opencode/oh-my-opencode-slim.json` configuration no longer contains
`permission` blocks; oh-my-opencode-slim 3.0.11 rejects them.

This table is the binding role and path assignment. The hook
`.githooks/hooks/pre-commit/060-role-write-scope` rejects a commit if staged
paths lie outside the corresponding write authority. In addition, `prover`
may not write manifest files under `tests/`. For that, the hook checks the
base names `pyproject.toml`, `uv.lock`, `Cargo.toml`, `Cargo.lock`,
`package.json`, `package-lock.json`, `pnpm-lock.yaml` and `tsconfig.json`;
if a commit by `prover` contains such a file under `tests/`, it is rejected.
The hook also keeps a deny list per role: `smith` may not write test paths
(including `*_test.go`, `*_test.py`, `test_*.py`, `*/src/test/*`,
`*/__tests__/*`, `*/spec/*`, `*Test.java`, `*Tests.java`, `*IT.java`,
`*.test.*` and `*.spec.*`); test paths belong to `prover`.

- The orchestrator writes `AGENTS.md` and the codemap files
  (`.slim/codemap.json`, `codemap.md` in any directory), and maintains the
  backlog via the CLI; see
  [AGENTS.md, section 0](../AGENTS.md#0-der-orchestrator-macht-nichts-selbst).
- **Smith and Prover do not write into each other's area.** The Prover does
  not touch product code under `cmd/` or `internal/`, the Smith does not touch
  `tests/`. This is the technical safeguard of TDD: whoever implements cannot
  weaken a test. In this Go project, product code lives in `cmd/` and
  `internal/`, and the Go tests live next to it as `*_test.go`.
- `prover` writes Go unit and integration tests as `*_test.go` next to the
  code under `internal/` and `cmd/`: Go tests live next to the code they
  test. It still cannot write product code, and `tests/` remains the home of
  Robot acceptance tests.
- `docs/` belongs to `governance`. Neither Smith nor Prover write
  documentation; they report the need as a finding.
- A task spanning several areas is split.
- Before committing, check the diff against your own area.
- Every commit carries the `Role:` trailer. The hook
  `.githooks/hooks/pre-commit/060-role-write-scope` checks it against this
  table.
- There is **no** pre-project exception for write permissions. The same table
  applies before the first commit.
- As a rule, the role that finished the work sets the task status. Since
  2026-12-26, the orchestrator may also read and maintain the backlog via the
  CLI, including creating and editing tasks and setting their status.

## 3. Limits of the roles

In addition to `edit` and `write`, the agents `smith`, `prover` and `warden`
have mutating bash patterns blocked: `sed -i`, `tee`, `cp`, `mv`, `rm` as well
as `git push`, `merge`, `rebase`, `reset`, `restore`, `stash`, `checkout`,
`apply`, `worktree` and `branch`. They may run `git add` and `git commit`
themselves; the hook `.githooks/hooks/pre-commit/060-role-write-scope` remains
the content limit and checks the staged paths against the role.

The agents `documenter` and `chronicler` (role `governance`) have a restricted
shell that only allows `git add`, `git commit` and the backlog wrapper
`scripts/backlog.sh`. The wrapper always runs in the main checkout
([task-management.md](task-management.md) section 8) so that `backlog` does
not resolve the worktree instead of the git root.

**Known gap:** Output redirection such as `cargo test > file` is still
possible. It can create a file that does not enter the index without
`git add`; whoever stages it must expect the hook, which checks the staged
paths against the role, and a dirty working tree is caught by the test gate.
The hard limit remains the host permission.

## 4. Agent catalog

The sources of this table are the `description` fields in
`.opencode/oh-my-opencode-slim.json` (section `agents`), the gates in
[project-start.md](project-start.md#5-gates), `AGENTS.md` sections 0 and 5,
and [workflow.md](workflow.md). For `fixer`, `explorer`, `oracle`, `observer`
and `designer`, the host agent configuration is the source. Where no source
establishes a responsibility, the field stays empty.

| Agent | Duty | Use | Return/Verdict |
| --- | --- | --- | --- |
| `orchestrator` | Project lead: distributes tasks, routes findings, manages branches and worktrees, merges after green gates | Distributes and routes, checks the status and integrates; maintains `AGENTS.md`, codemap files, bus store and backlog via `backlog` / `scripts/backlog.sh`; may use `git log` | Checks with `backlog task view` whether all five verdicts are present; transcribes no verdict |
| `smith` | Implements product code; makes the Prover's red test green without touching it | Product code under `cmd/` and `internal/`, plus `go.mod` and `go.sum`; not for tests, documentation or infrastructure | `PASS`, `FAIL` or `BLOCKED` with working directory, commands and exit status, changed files; under 150 words |
| `prover` | Writes tests before the implementation and delivers the red test with failure evidence | Tests under `tests/` and Go `*_test.go` next to the code under `internal/` and `cmd/`; not for implementing the tested behavior | `PASS`, `FAIL` or `BLOCKED` with working directory, commands and exit status, changed files; under 150 words |
| `warden` | Operations surface: Compose, container configuration, database and collector setup, scripts, hooks and tool installation | Not for product code, tests or documentation | `PASS`, `FAIL` or `BLOCKED` with working directory, commands and exit status, changed files; under 150 words |
| `fixer` | Limited multi-file or mechanical changes | Not for investigation, design decisions, small clear fixes or context-heavy writing tasks | — |
| `validator` | Checks formatter, linter and tests; delivers commands, exit codes and logs. Does not check whether the acceptance criteria are met | Test gate as the first gate | Verdict itself in the backlog task; reply to the orchestrator with at most 150 words |
| `paladin` | Security agent; checks security and review findings with the review method | Devil for finished changes and review gate | Verdicts `pass`, `fail`, `fail-mit-Auflagen`; verdict itself in the backlog task |
| `skeptic` | Tries to deliberately break the proposal before implementation | Devil before implementation, if installed in the host | Verdict itself in the backlog task |
| `judge` (skill) | Checks whether all acceptance criteria are met and all evidence is present; does not check code quality | Judge gate after the test gate | Verdict itself in the backlog task |
| `chronicler` | Updates `CHANGELOG.md`, `README.md`, `SECURITY.md` and `docs/*.md` | Documentation gate; role `governance` | Verdict itself in the backlog task |
| `documenter` | Agent of the role `governance`; maintains, together with `chronicler`, among others `SECURITY.md` | Role `governance` | — |
| `fast-generic` | Runs commands the orchestrator may not run; has `bash` but no `edit` and no `write` | Status queries and check runs; creates the daily backlog branch in the main checkout | — |
| `explorer` | Read-only exploration of the codebase, parallel searches, official documentation, current APIs and tricky bugs | Read known files directly and use facts already in context directly | — |
| `oracle` | Escalation for large architecture, high-risk trade-offs, simplification or debugging after two failed fixes | Not for routine verification | — |
| `observer` | Analysis of images, PDFs or diagrams, not plain text | Pass the full file path and goal; requires a vision-capable model | — |
| `designer` | Entire UI/UX: layout, hierarchy, motion, styling and responsive behavior | Check user-facing texts separately without changing the visuals | — |

The duty and use of these five come from the host agent configuration;
no return contract is described there.

### Skills per agent

The mapping is the union of the `skills`/`skills_remove` fields of the active
preset `opencode-go` and the `skills`/`skills_add` fields in the root block
`agents` of `.opencode/oh-my-opencode-slim.json`. It states which skills an
agent can load; the names are the skills from the configuration. `*` means
all skills, minus the entries in `skills_remove`. `simplify`, `step-back`
and `deanchor` ship with the oh-my-opencode-slim plugin; they must be listed
per agent in the configuration. `bash-linux`, `bash-scripting` and
`verification-planning` live as local copies in the project under
`.agents/skills/`. The complete installed skill list in the project is in
[suggested_skills.md](suggested_skills.md) and
[skills-review.md](skills-review.md).

Some configuration entries are currently not installed under `.agents/skills/`,
for example the Python, TypeScript and Vitest skills (`fastapi-python`,
`typescript-best-practices`, `vitest`, `python-testing-patterns`).

| Agent | Skills |
| --- | --- |
| `orchestrator` | all skills except `using-superpowers`, `subagent-driven-development`, `executing-plans`, `dispatching-parallel-agents`, `using-git-worktrees`, `finishing-a-development-branch`, `diagnosing-superpowers`; plus `find-skills` |
| `oracle` | `simplify`, `project-manager-backlog`, `ponytail`, `caveman` |
| `explorer` | `opentelemetry`, `project-manager-backlog`, `ponytail`, `caveman` |
| `designer` | `project-manager-backlog`, `ponytail`, `caveman`, `frontend-craft`, `frontend-design`, `web-design-reviewer`, `modern-javascript-patterns` |
| `fixer` | `simplify`, `systematic-debugging`, `bash-defensive-patterns`, `bats-testing-patterns`, `podman-fedora-rootless`, `opentelemetry`, `playwright-best-practices`, `fastapi-python`, `nodejs-backend-patterns`, `typescript-best-practices`, `vitest`, `project-manager-backlog`, `ponytail`, `caveman` |
| `observer` | `project-manager-backlog`, `ponytail`, `caveman` |
| `paladin` | `project-manager-backlog`, `ponytail`, `caveman`, `ai-agent-security`, `linux-hardening`, `container-hardening`, `container-scanning`, `mcp-server-security`, `secrets-management`, `secret-hygiene`, `k8s-security-policies`, `sql-code-review`, `postgresql-code-review` |
| `documenter` | `project-manager-backlog`, `ponytail`, `caveman`, `documentation-writer`, `writing-plans` |
| `validator` | `podman-fedora-rootless`, `playwright-best-practices`, `bats-testing-patterns`, `vitest`, `project-manager-backlog`, `ponytail`, `caveman` |
| `judge` | `judge`, `project-manager-backlog`, `ponytail`, `caveman` |
| `skeptic` | `project-manager-backlog`, `ponytail`, `caveman`, `step-back`, `code-review-excellence`, `deanchor` |
| `chronicler` | `project-manager-backlog`, `ponytail`, `caveman`, `documentation-writer`, `writing-plans` |
| `fast-generic` | `project-manager-backlog`, `ponytail`, `caveman`, `bash-linux`, `bash-defensive-patterns`, `bash-scripting`, `shellcheck-configuration`, `gh-cli` |
| `smith` | `systematic-debugging`, `simplify`, `verification-planning`, `step-back`, `rust-best-practices`, `python-code-style`, `python-design-patterns`, `python-performance-optimization`, `python-configuration`, `modern-javascript-patterns`, `typescript-advanced-types`, `bash-defensive-patterns`, `shellcheck-configuration`, `frontend-craft`, `api-design-principles`, `project-manager-backlog`, `ponytail`, `caveman` |
| `prover` | `tdd`, `verification-planning`, `deanchor`, `systematic-debugging`, `python-testing-patterns`, `javascript-testing-patterns`, `bats-testing-patterns`, `e2e-testing-patterns`, `webapp-testing`, `playwright-best-practices`, `web-design-reviewer`, `rf-language`, `rf-python-library`, `rf-browser`, `rf-requests`, `rf-setup`, `project-manager-backlog`, `ponytail`, `caveman` |
| `warden` | `podman`, `podman-fedora-rootless`, `container-hardening`, `container-scanning`, `docker-compose`, `linux-hardening`, `linux-administration`, `bash-linux`, `secret-hygiene`, `secrets-management`, `opentelemetry`, `ai-agent-security`, `mcp-server-security`, `k8s-security-policies`, `gh-cli`, `project-manager-backlog`, `ponytail`, `caveman` |

Whoever may run `backlog` or `scripts/backlog.sh` has
`project-manager-backlog`.

## 5. Which agent when

The gate chain is **Test → Judge → Devil → Review → Documentation →
Merge**. The gates run in sequence; Judge only runs with the test verdict as
input, and the merge happens only once all five verdicts (Test, Judge, Devil,
Review, Documentation) are present and green.

| Gate | Agent | Duty in the gate |
| --- | --- | --- |
| Test | `validator` | Check formatter, linter and tests; deliver commands, exit codes and logs |
| Judge | skill `judge` | Check acceptance criteria and evidence |
| Devil | `skeptic` before implementation; `paladin` for finished changes | Deliberately break the proposal or finished change; if `skeptic` is unavailable, the orchestrator takes the opposing position and notes it in the verdict |
| Review | `paladin` plus the review method from [docs/templates/review.md](templates/review.md) | Check security and review findings |
| Documentation | `chronicler` | Update `CHANGELOG.md`, `README.md`, `SECURITY.md` and `docs/*.md` |
| Merge | `orchestrator` | Merges only when all gates are green |

In addition, the use rules from the `description` fields apply:

- `smith` implements product code and makes the Prover's red test green
  without writing tests, documentation or infrastructure.
- `prover` first writes the red test under `tests/` or as `*_test.go` next to
  the Go code and delivers it with failure evidence before the implementation
  exists.
- `warden` is responsible for the operations surface, not for product code,
  tests or documentation.
- `fast-generic` runs what the orchestrator may not run and cannot write a
  file itself.

## 6. Maintenance

- One topic per file: this file remains the only agent overview; the role
  table and limits are maintained here and not in a second list.
- If the write authority of a role changes, first the table in section 2 is
  adjusted and then the hook
  `.githooks/hooks/pre-commit/060-role-write-scope`.
- New documents are entered in [docs/index.md](index.md) and added to the
  anchor chain.
