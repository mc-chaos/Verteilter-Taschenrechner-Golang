# Verteilter-Taschenrechner-Golang

> **Fill-in note (delete once filled in):** Replace all placeholders in double
> curly braces (`{{…}}`). Delete the sections marked as optional that this
> project does not need. Then remove this note.

{{One-sentence summary: what is this, and what does it do?}}

## Quickstart

Prerequisites: Go 1.27 and Podman with `podman-compose`.

```bash
# Unit and integration tests
go test ./...

# Start the stack (copy the environment template first and fill it in)
cp config/env.example '.env'
podman-compose up -d --build
```

The WebUI is the only published service and listens on the loopback
interface: <http://localhost:8080>. The REST API is served below `/api/` on
the same port.

Acceptance tests (Robot Framework; the tooling lives in `config/robot/`):

```bash
uv sync --project config/robot
uv run --project config/robot robot -d .tmp/robot tests/acceptance
```

## Local checks

Prerequisites: Go 1.27 (see `go.mod`), Podman with `podman-compose`, and `uv`.

```bash
# Static checks and tests
go vet ./...
go test ./... -count=1

# Acceptance tests (the stack must be running; see tests/acceptance/README.md)
uv run --project config/robot robot tests/acceptance

# Repository state: hooks, lockfiles, backlog, version source
scripts/doctor.sh
```

Git hooks are not installed after a fresh clone:

```bash
bash .githooks/autohook.sh install
```

Linting with `golangci-lint` (configuration `config/golangci.yml`) comes with
the Go linting setup in M3:

```bash
golangci-lint run -c config/golangci.yml ./...
```

Until that setup exists, the command is not available yet.

## Purpose

{{Why does this project exist? Which problem does it solve, and for whom?}}

## Prerequisites

- Git
- Bash ≥ 4.0 (the hooks use `mapfile`; macOS ships 3.2 by default).
  The hooks `pre-commit/020-hygiene` and `pre-commit/060-role-write-scope`
  require Bash ≥ 4.4 (because of `mapfile -d`); the remaining hooks run from
  Bash 4.0.
- Node.js (only for the Visual Companion of the `brainstorming` skill)
- Python ≥ 3.9 (only for the `omoslim-free-model-config` skill)
- Go (toolchain and module version: see `go.mod`)
- {{further tools this project needs}}

## Setup

This directory is a template. For a new project it is copied and
re-initialized without the included Git history:

```bash
cp -r _tpl_Project Verteilter-Taschenrechner-Golang
cd Verteilter-Taschenrechner-Golang
rm -rf .git
git init -b main
backlog init "Verteilter-Taschenrechner-Golang" --agent-instructions none   # optional, if the project uses backlog.md
git add .
git commit -m "chore: initial commit"
# Create repository and remote: see "Creating the repository via GitHub CLI"
git push -u origin main
bash .githooks/autohook.sh install   # only after the first push
```

The hooks are installed only after the first push: `pre-push/010` blocks
pushes to `main`, and a freshly initialized repository has no other branch yet.
If you use the variant with `--push` in the "Creating the repository via GitHub
CLI" section, the separate `git push` is not needed.

`rm -rf .git` is the decisive step: the included history, the remote and the tag
`v0.1.0` come from the originating project and must not migrate into the new
project. After `git init` the history starts empty.

{{further setup steps}}

## Usage

```bash
{{the most important commands: start, test, build}}
```

## Project structure

| Path | Content |
| ------ | -------- |
| `go.mod` | Module definition and dependencies |
| `cmd/` | Entry points, one directory per binary |
| `internal/` | Application code that is not exported |
| `tests/` | {{Tests}} |
| `docs/` | {{Documentation}} |
| `examples/` | Optional standalone examples (e.g. `atdd-pricing/`) |
| `AGENTS.md` | Rules for agents and contributors |

## Documentation

Documentation entry point: **[docs/index.md](docs/index.md)**

Anchor chain: [README.md](README.md) → [docs/index.md](docs/index.md) →
[docs/PROJECT.md](docs/PROJECT.md)

Changelog: **[CHANGELOG.md](CHANGELOG.md)**

Report security vulnerabilities: **[SECURITY.md](SECURITY.md)**

If the documentation files do not exist yet, create them or remove the
respective links.

Further topics:
[Tests](docs/testing.md) · [Acceptance catalog](docs/abnahme.md) ·
[Observability](docs/observability.md) ·
[Product Decision Records](docs/pdr/README.md) ·
[Language Server](docs/lsp.md) ·
[Tools and sources](docs/tools.md) ·
[Test automation with Robot Framework](docs/robotframework-atdd.md)

## Contributing

All changes go through a feature branch and a pull request against `main`.
The binding rules are in **[AGENTS.md](AGENTS.md)**.

## Task hierarchy

Tasks are organized hierarchically as Epic → Story → Task → Subtask.
Details: [docs/task-management.md](docs/task-management.md).

## Versioning

Semantic Versioning (SemVer) is mandatory for every project. Details on the
version source, tag rule and release process are in
[docs/workflow.md](docs/workflow.md#5-semver-and-release-rules).
Version tags have the format `v` followed by the version, for example
`v{{version}}`.

<!-- ===================================================================== -->
<!-- Optional sections: delete if the project does not use them.          -->
<!-- ===================================================================== -->

## Task management (backlog.md)

> **Optional.** Delete if the project does not need task management.

This repository uses **[backlog.md](https://github.com/MrLesk/Backlog.md)**
(CLI `backlog`) to manage tasks. Tasks live under `backlog/tasks/`.

```bash
# Initialize backlog (once)
backlog init "Verteilter-Taschenrechner-Golang" --agent-instructions none

# List tasks
backlog task list --plain

# Create a new task
backlog task create "Title" -d "Why" --ac "Criterion 1" --ac "Criterion 2"
```

## Creating the repository via GitHub CLI

Prerequisite: `gh` is installed and signed in.

```bash
gh auth login
```

Create and clone a new repository:

```bash
gh repo create "Verteilter-Taschenrechner-Golang" --{{visibility}} --clone
cd "Verteilter-Taschenrechner-Golang"
```

Publish an existing local directory as a repository:

```bash
git init
git add .
git commit -m "chore: initial commit"
gh repo create "Verteilter-Taschenrechner-Golang" --{{visibility}} --source=. --remote=origin --push
```

`{{visibility}}` is `public` or `private`; the answer comes from the
project-start interview (see [docs/project-start.md](docs/project-start.md)).

Install the hooks only **after the first push**. The `pre-push` hook blocks
pushes to the dynamically determined default branch as well as to `main`; after
installation, the first publication must therefore already have happened.

## Git workflow and hooks

> **Optional.** Delete if the project does not use Git hooks.

After a fresh clone the hooks are not installed. Install them manually:

```bash
bash .githooks/autohook.sh install
```

Autohook runs all scripts belonging to a hook type and returns the first failed
exit code. The hook types to install can be configured via `AUTOHOOK_HOOKS`.
`post-index-change` and `reference-transaction` are not installed.

New hook scripts live in `.githooks/hooks/{{hook-type}}/`. The three-digit
number in the file name sets the order; scripts must be executable.

### Hook checks

Short overview (details in [docs/quality.md](docs/quality.md)):

- `pre-commit/010` — linting and formatting (Python, YAML, JSON, Markdown,
  MegaLinter).
- `pre-commit/020-hygiene` — conflict markers, case duplicates, large files.
- `pre-commit/030-secret-scan` — secret scan of the staged diff.
- `pre-commit/040-typos` — typo check.
- `pre-commit/050-markdown-links` — Markdown links.
- `pre-push/010` — protected branches and branch-to-task binding.
- `pre-push/020` — tags against the project version.
- `pre-push/030` — `uv lock --check`.
- `pre-push/040` — pushed refs against `origin/<default-branch>`.
- `commit-msg/010` — Conventional Commit format.
- `post-merge/010`, `post-checkout/010` — `uv sync --frozen`.

Branch patterns and optional check tools are in
[docs/workflow.md](docs/workflow.md) and [docs/quality.md](docs/quality.md).

## Startup check

> **Optional.** Delete if the project does not contain `scripts/doctor.sh`.

```bash
scripts/doctor.sh
```

The startup check verifies the hooks including `core.hooksPath` and symlink
target, the executability of the hook scripts, `skills-lock.json` with `jq`,
and the presence of `backlog/`. It checks `uv` and a lockfile only if they exist
in the project. A missing `jq` or `backlog/` is reported as a warning. Exit 1
only occurs on real errors; a missing Python or `uv` alone does not make the
check fail.

In the template's shipping state the hooks are not installed. The startup check
then reports five missing hooks and exits with status 1 — that is expected.
After `bash .githooks/autohook.sh install` it runs without errors.

## Python and code quality

> **Optional.** Keep only if the project uses `pyproject.toml` and/or
> `uv.lock`. Adapt the check steps to the actual configuration.

A `uv.lock` can pin dependencies. If the project and the lockfile exist,
`uv sync --frozen` aligns the environment with them:

```bash
uv sync --frozen
```

The Python check in the `pre-commit` hook runs only if `pyproject.toml` exists
and `ruff` is installed. Without these prerequisites it prints a note and exits
successfully. `pre-push` checks an existing lockfile with `uv lock --check`;
lifecycle hooks run `uv sync --frozen` only if a lockfile and `uv` exist.

## Configuration and secrets

> **Optional.** Delete if the project does not need local configuration.

The template for the local configuration ships as an example file in the
repository (the name is documented in `.gitignore`). Copy it and enter the
local values only in the copy:

```bash
cp <example-file> <local-file>
```

The local file is excluded in `.gitignore` and is never committed. Secrets
(passwords, tokens, API keys) belong exclusively there, never in Markdown files
or in Git. The template contains only placeholders and comments; it is the only
file with environment variables that is versioned.

## Test automation (ATDD)

> **Optional.** Delete if the project does not need acceptance tests with Robot
> Framework.

A runnable ATDD example is in `examples/atdd-pricing/`: business scenarios,
keywords, glue library and a minimal demo test object, with its own
`pyproject.toml` and `uv.lock`.
Documentation: **[docs/robotframework-atdd.md](docs/robotframework-atdd.md)**

```bash
cd examples/atdd-pricing
uv sync
uv run robot --pythonpath src -d reports tests/acceptance
```

## Architecture of the template components

> **Optional.** Delete if the project does not adopt these components.

| Component | Path | Purpose |
| --- | --- | --- |
| Autohook dispatcher | `.githooks/autohook.sh` | Installs hook entry points and runs the scripts per hook type |
| Hook scripts | `.githooks/hooks/<type>/` | Contains the checks and procedures of the respective hook type |
| Editor configuration | `.editorconfig` | Unifies editor settings |
| MegaLinter configuration | `.megalinter.yaml` | Configures MegaLinter if the project uses it |
| OpenCode configuration | `opencode.jsonc` | Enables the language servers; see [docs/lsp.md](docs/lsp.md) |
| Python project configuration | `pyproject.toml` (optional) | Project metadata and, if applicable, Python tools |
| Skill lockfile | `skills-lock.json` | Records skill metadata if used |
| Agent Skills | `.agents/skills/` | Storage for portable agent skills |
| Judge skill | `.agents/skills/judge/SKILL.md` | Checks task acceptance criteria and evidence, not code quality |
| Spec delta template | `docs/templates/spec-delta.md` | Template for documented specification changes |
| Spec template | `docs/templates/spec.md` | Template for specifications |

---

*Update this README on relevant code or configuration changes.*
