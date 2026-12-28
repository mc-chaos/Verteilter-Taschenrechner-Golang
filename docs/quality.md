# Quality

[README](../README.md) → [docs/index.md](index.md) → **quality.md**

Language-neutral overview of hook contracts and quality checks. Back-reference:
[AGENTS.md](../AGENTS.md).

## 1. Installing and running hooks

Hooks live under `.githooks/hooks/{{hook-typ}}/{{laufnummer}}-{{name}}`.
After a fresh clone they are not installed. Installation is required manually:

```bash
bash .githooks/autohook.sh install
```

`autohook.sh` runs all scripts of the respective hook type and returns the
first failed exit code. On install it derives the types to install from the
directories under `.githooks/hooks/`; `AUTOHOOK_HOOKS` (comma-separated)
overrides this selection. `post-index-change` and `reference-transaction` are
not installed.

For hooks that read `stdin`, `autohook.sh` creates a temporary file under
`<repo_root>/.tmp/` and removes it on exit. Existing foreign hooks are moved to
`<ziel>.pre-autohook.bak` before replacement, and the backup is reported. If
this backup already exists, the installation aborts with a non-zero exit code
instead of overwriting the hook. After installation, `autohook.sh` checks that
every configured entry exists and is executable.

## 2. Checks before the commit

`pre-commit` checks only staged files, not the entire tree. The only exception
is MegaLinter, which checks the entire tree because this version cannot accept
a file list.

| Hook | Check | Behavior |
|------|---------|-----------|
| `pre-commit/010-lint-and-format` | Python: only when `pyproject.toml` exists and `ruff` is installed | Missing prerequisite or tool: notice, exit 0; otherwise Ruff lint and format check |
| `pre-commit/010-lint-and-format` | YAML: staged `*.yml` and `*.yaml` with `yamllint` | Missing `yamllint`: notice, not a blocker |
| `pre-commit/010-lint-and-format` | JSON: staged `*.json` with `python3 -m json.tool`, excluding `tsconfig*.json` | `*.jsonc` excluded; missing `python3`: notice, not a blocker |
| `pre-commit/010-lint-and-format` | Markdown: `markdownlint` | Notice only, not a blocker |
| `pre-commit/010-lint-and-format` | MegaLinter over the entire tree (only exception to the restriction to staged files) | Only if installed; if missing: notice |
| `pre-commit/020-hygiene` | Conflict markers, case duplicates against the index and files over 1 MiB, each for staged files | Blocks the commit |
| `pre-commit/030-secret-scan` | Staged diff | Local `gitleaks git --staged`, then Podman image, then a minimal fallback on the diff |
| `pre-commit/040-typos` | Staged text files of many extensions | Notice only, not a blocker |
| `pre-commit/050-markdown-links` | Markdown links in staged `*.md` files, excluding paths under `.agents/` | Local `lychee`, then Podman image, otherwise a clear "skipped" message; vendored third-party skills under `.agents/` are not checked with our configuration (see [security.md](security.md) Section 3) |
| `pre-commit/080-backlog-worktree` | Change the backlog only in the main checkout | Blocks when paths under `backlog/` are staged in a linked worktree; no effect in the main checkout |
| `pre-commit/090-main-commit-guard` | Direct commits on `main` | Blocks direct commits on `main` (also in the main checkout); allows merge commits from `git merge` via `.git/MERGE_HEAD`; other branches unaffected; tested by `bats tests/unit/main-commit-guard.bats` |

`pre-commit/020-hygiene` and `pre-commit/060-role-write-scope` require Bash 4.4
or newer because they use `mapfile -d`. The other hooks using `mapfile` —
`010-lint-and-format`, `040-typos` and `050-markdown-links` — use `mapfile -t`
and run from Bash 4.0.

The secret scan uses `ghcr.io/gitleaks/gitleaks:v8.30.1` as the pinned container
version; the link check uses `docker.io/lycheeverse/lychee:0.24.2`. Both pins must
be adjusted if needed. In a worktree the Podman path for the secret scan is not
usable; the hook reports this explicitly instead of silently reporting success.

Without `gitleaks`, the fallback only detects known patterns (OpenAI, Stripe,
Slack webhooks, JWTs, database URLs with credentials and generic assignments
such as `password=`), but not arbitrary credentials. `gitleaks` is the
recommended prerequisite; without the tool the scan is a sample, not complete
protection.

If the commit hook fails because of a MegaLinter cache error, repeat the commit
**exactly once**; the second run rebuilds the cache. If the commit fails again
after that, it is a real finding and not a cache problem: fix the reported
linter error instead of repeating the commit.

### Local checks (outside the hooks)

Prerequisites: Go 1.27 (see `go.mod`), Podman with `podman-compose`, and `uv`.

| Check | Command | When needed | Blocks? |
|-------|---------|-------------|---------|
| Go vet | `go vet ./...` | before every commit that changes Go code | Yes, in the quality gate |
| Go tests | `go test ./... -count=1` | before every commit that changes Go code | Yes, in the quality gate |
| Acceptance tests (Robot Framework) | `uv run --project config/robot robot tests/acceptance` | before a merge that touches the API or the WebUI; the stack must be running (see `tests/acceptance/README.md`) | Yes, in the quality gate |
| Repository state | `scripts/doctor.sh` | at the start of a session and after hook changes | No; exit 1 only on real errors (see Section 5) |
| Documentation check | `scripts/check-docs.sh [--strict]` | after changing `docs/**` or `README.md` | No; checks index links, relative links and anchors; exit 1 only with `--strict` |
| Backlog hygiene | `scripts/backlog-hygiene.sh [--strict]` | at the start of a session and after backlog changes | No; advisory (stale `In Progress` tasks, open PRs without matching task status, tasks without milestone, more than one active milestone, missing `Planning-Gate: PASS` marker on an active milestone's epics, epics without children); exit 1 only with `--strict` |
| Go linting | `golangci-lint run -c config/golangci.yml ./...` | before every commit that changes Go code | No hook runs it; manual check before the merge |
| Hook installation | `bash .githooks/autohook.sh install` | after a fresh clone | No; prerequisite for the hook checks |

The `golangci-lint` configuration is `config/golangci.yml` (v2 format). The
binary is installed project-locally, never globally.

## 3. Push and commit checks

In CI, the Go steps in the `lint` and `test` jobs and the CodeQL Go analysis
are skipped when `go.mod` is absent; when it exists, they run unchanged.

| Hook | Check | Behavior |
|------|---------|-----------|
| `pre-push/010` | Protected branches, branch binding to tasks and active milestone | Blocks `main` and the dynamically determined default branch; `PROTECTED_BRANCHES` adds further branches, `main` always stays protected. With an existing `backlog/`, every pushed non-protected branch must match the task pattern `M<Zahl>/task-<ID>(.<ID>)*` or `backlog/<JJJJ-MM-TT>`; `BRANCH_PATTERN` replaces the pattern (POSIX ERE), `BRANCH_CHECK=off` disables the branch check. For `M<n>/task-...` the hook checks against the active milestones: the push is blocked only when exactly one other milestone is active; with an unknown format, no active milestone or more than one active milestone it only warns. Without `backlog/`: no branch check |
| `pre-push/020` | Pushing tags against the project version | Only for actually pushed `refs/tags/v*`. Version source is the `VERSION` file (see [workflow.md](workflow.md#5-semver-and-release-rules)); the tag must be exactly `v` plus the version; if the source or the required tool is missing: notice and exit 0 |
| `pre-push/030` | `uv lock --check` | Skipped without `uv.lock` or `uv` |
| `pre-push/040` | Actually pushed refs against `origin/<default-branch>` | Missing remote default branch or `cz`/`uvx`: notice and exit 0 |
| `commit-msg/010` | Conventional commit format and `Task:` trailer | From project start (`backlog/` present) every commit needs a non-empty `Task:` trailer; exception: `Role: backlog`. Format checked with `conventional-pre-commit`, then `uvx` with version `conventional-pre-commit==4.5.0`, then the built-in Bash rule; format violations block even without an external dependency |
| `post-merge/010`, `post-checkout/010` | `uv sync --frozen` | No-op without `uv.lock` or `uv` |

For the commit message check, `conventional-pre-commit==4.5.0` is pinned and
must be adjusted if needed. `commitizen==4.20.1` is also pinned. `typos` is
invoked by the hook as a local tool without a version pin; there is no pinned
version for it.

## 4. Optional Python and uv checks

The following rules apply only if the respective project files exist:

- **Python (optional; `pyproject.toml`):** Ruff runs only if `ruff` is also
  installed. Without Ruff there is a notice and exit 0.
- **uv (optional; `uv.lock`):** `pre-push/030` checks the lockfile with
  `uv lock --check`; `post-merge` and `post-checkout` run `uv sync --frozen`
  only with an existing `uv.lock` and an installed `uv`.
- The tag comparison reads the version only on an actual tag push and from the
  `VERSION` file.

## 5. Startup check

`scripts/doctor.sh` checks the hooks, including `core.hooksPath` and the symlink
target, as well as the executability of the hook scripts. `uv`/`python3` are
checked when `pyproject.toml` or `uv.lock` exists; the lockfile check runs only
with an existing `uv.lock`. `skills-lock.json` is validated with `jq`, or with
`python3` as a fallback; if both tools are missing, there is a warning. A
missing `backlog/` is also reported as a warning. In addition, the startup check
verifies the version source and — with an existing `backlog/` — the current
branch against the task pattern (violation: warning). Entries in
`skills-lock.json` with `skillPathScope: "project"` are checked against the
file that actually exists; if it is missing, there is a warning with the
affected paths. Entries with `skillPathScope: "upstream"` refer to the upstream
repository and are not checked. The startup check also runs
`scripts/skills-review-check.sh` (if present, otherwise `n/a`),
`scripts/check-docs.sh` and `scripts/backlog-hygiene.sh` as advisory checks;
their warnings are hints, not gates. Exit 1 is returned only for real errors.

If the hooks are not installed, the startup check derives five expected hook
types from the directories under `.githooks/hooks/` and reports the five
missing types as errors; there are 16 hook scripts in total. It ends with
exit 1. This is expected and not a defect; after
`bash .githooks/autohook.sh install` it runs without errors.

## 6. Normalizing Markdown indentation

`EDITORCONFIG_EDITORCONFIG_CHECKER` rejects every line whose leading spaces are
not a multiple of `indent_size`. Agents writing votes and evidence often indent
continuation lines under numbered lists with three or five spaces — with
`indent_size = 2` that is a gate finding.

`scripts/normalize-markdown.sh` corrects this before the commit:

```bash
scripts/normalize-markdown.sh docs/nachweise/  # a directory
scripts/normalize-markdown.sh                  # all versioned Markdown files
```

The script changes only the indentation, leaves content in code blocks
untouched, and changes neither text nor structure.

## 7. Role write authority

`.githooks/hooks/pre-commit/060-role-write-scope` enforces the table from
[agents.md](agents.md) technically. The hook reads the `Role:` trailer of the
commit message and rejects every commit whose staged paths lie outside this
role's write authority.

`Role: orchestrator` may write `AGENTS.md` and the codemap files
(`.slim/codemap.json`, `codemap.md`, `*/codemap.md`). A commit with this role
that stages another path is rejected. See
[AGENTS.md, Section 0](../AGENTS.md#0-der-orchestrator-macht-nichts-selbst).

In addition to the allowlist per role, the hook keeps a deny list: `smith`
may not write test paths (`*_test.go` and other test-file patterns); these
paths belong to `prover`. For `warden`, the write authority covers `.github/`
entirely (not only `.github/workflows/`) and `.cursorrules`. The role table in
[agents.md](agents.md) remains the binding source.

The hook does not replace host permissions. The hard limit is `deny` on all
write tools of the orchestrator in the host, except `edit` and `write` on
`AGENTS.md` and the codemap files, and `deny` on every shell; it must be
configured in the environment, not in the project.

## 8. Documentation

- Update documentation in the same task, before the merge.
- Delete outdated or wrong documentation instead of commenting on it.
- Documentation describes the confirmed current state, not an intention.
- One topic per file; descriptive file names.
- Comments explain the why, not the what.

## 9. Further documents

- [Test concept](testing.md)
- [Observability concept](observability.md)
- [Test automation with Robot Framework](robotframework-atdd.md) — optional
  ATDD example under `examples/atdd-pricing/` with its own `pyproject.toml`
  and `uv.lock`; the root `pyproject.toml` does not get a Robot dependency
  for it.
