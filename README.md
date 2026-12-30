# Verteilter-Taschenrechner-Golang

A web-based integer calculator built as a small distributed system: a static
WebUI behind nginx, a Go frontend, a Go backend over gRPC with TLS, an
operator service, asynchronous workers over Redis Streams, PostgreSQL for
durable history and OpenTelemetry for traces, metrics and logs.

## Quickstart

Prerequisites: Go 1.27 (see `go.mod`), Podman with `podman-compose`, and `uv`.

```bash
# Unit and integration tests
go test ./...

# Start the stack: copy the environment template first and fill in the values
cp config/env.example <lokale-env-datei>
podman-compose up -d --build
```

The WebUI is the only published service and listens on the loopback
interface: <http://localhost:8080>. The REST API is served below `/api/` on the
same port. The local environment file is Git-ignored; its template is
`config/env.example`.

Acceptance tests (Robot Framework; the tooling lives in `config/robot/`):

```bash
uv sync --project config/robot
uv run --project config/robot robot -d .tmp/robot tests/acceptance
```

Or run the stack and the suites in one step:

```bash
scripts/acceptance.sh            # normal profile
scripts/acceptance.sh --degraded # plus timeout and overload profiles
```

## Local checks

```bash
# Static checks and tests
go vet ./...
go test ./... -count=1
golangci-lint run -c config/golangci.yml ./...

# Acceptance tests (the stack must be running; see tests/acceptance/README.md)
uv run --project config/robot robot tests/acceptance

# Repository state: hooks, lockfiles, backlog, version source
scripts/doctor.sh
```

Git hooks are not installed after a fresh clone:

```bash
bash .githooks/autohook.sh install
```

## Architecture

Five Go binaries: `frontend`, `backend`, `operator`, `result-worker` and
`history-worker`, each running as its own container. Their entry points live
under `cmd/`, the code under `internal/`. nginx serves the static WebUI from
`webui/` and proxies `/api/*`. A calculation is persisted by the backend as
`pending`, published to a Redis job stream and processed by the result worker
in a consumer group; the frontend submits the calculation to the backend over
gRPC with TLS. The worker calls the operator service and publishes the result
to a second stream that the frontend reads. The history worker prunes stored
rows on an interval. PostgreSQL is the durable store, Redis the transient
queue.

Each Go service configures OpenTelemetry from `OTEL_EXPORTER_OTLP_ENDPOINT`.
The implementation can export traces and metrics over OTLP/HTTP and adds trace
and span IDs to structured logs when a valid trace context is available. See the
[observability guide](docs/observability.md#11-project-application-verteilter-taschenrechner)
for endpoint behavior, instrumentation and current limitations.

The frontend exposes calculation, result, history, session and health routes
under `/api/`. A Rauthy session is required for registered API routes except
`/api/health`. It reads results from Redis and aggregates backend, PostgreSQL
and Redis health; request bodies are limited to 64 KiB. Its environment
defaults and validation are documented in the
[architecture guide](docs/architecture.md#41-service-layout).

### Login and roles

The calculator requires a Rauthy login. Configure `RAUTHY_ISSUER_URL`,
`RAUTHY_CLIENT_ID` and `RAUTHY_REDIRECT_URI` for OIDC; the redirect URI must
match the provider's registered callback. `RAUTHY_CLIENT_SECRET` is optional
for public PKCE clients. The frontend provides `/auth/login`,
`/auth/callback`, `/auth/logout` and `/auth/discovery`. Authenticated sessions
have role `user` or `admin`: `/api/history` remains limited to the caller's
own history, while admins can use `/api/admin/history` for the cross-user
history view. See [Authentication and sessions](docs/architecture.md#44-authentication-and-sessions)
and the [REST contract](docs/specs/rest.yaml) for details.

The static WebUI lives in `webui/index.html`, `webui/styles.css` and
`webui/app.js`. It defaults to English, offers a German toggle whose choice is
stored in browser storage, and gates the calculator behind `/api/session`.
Signed-in users see their personal history; admins also see the cross-user
history. Submitting a calculation posts to `/api/calculate` and polls
`/api/results/{id}` every 500 ms for up to 5 seconds, with localized
validation, error, overload and timeout states. For trace correlation, the UI
uses a non-empty `#app[data-trace-id]` when present; otherwise it adopts
`X-Trace-Id` from the first API response, falls back to the trace ID in its
`traceparent` header, or generates an ID. It sends the adopted ID as
`X-Trace-Id` on subsequent API requests.

The backend exposes TLS gRPC `SubmitCalculation` on `:8083` (64 KiB request
limit) and HTTP health checks on `:8081`. It validates input before side
effects, persists accepted work before queueing it, and shuts down gracefully.
`PG_DSN` is required; backend environment defaults and startup validation are
documented in the [architecture guide](docs/architecture.md#41-service-layout).

Detailed architecture, data flow and interfaces: **[docs/architecture.md](docs/architecture.md)**.

## Status

Milestone state according to the backlog and [docs/PROJECT.md](docs/PROJECT.md#11-milestones):

- **M0–M12 archived/completed.**
- **M13 — Restart v2: active.** The old calculator software artifacts were
  removed on the restart branch. The rebuild from the existing specification
  and architecture is in progress; the calculation core, operator HTTP/JSON
  service, and gRPC contract and generated stubs have been recreated.

## Project structure

| Path | Content |
| ------ | -------- |
| `go.mod` | Module definition and dependencies |
| `cmd/` | Entry points, one directory per binary |
| `internal/` | Application code (api, auth, backend, calc, frontend, grpcapi, operator, soap (legacy), store, stream, telemetry, worker) |
| `webui/` | Static WebUI assets (HTML, CSS, JavaScript) |
| `config/` | nginx, container files, `golangci.yml`, Robot tooling, `env.example` |
| `services/` | Database init scripts and the OTel collector configuration |
| `scripts/` | `acceptance.sh`, `doctor.sh`, `backlog.sh`, `normalize-markdown.sh` |
| `tests/` | Robot acceptance suites and hook unit tests |
| `examples/` | Standalone ATDD example (`atdd-pricing/`) |
| `docs/` | Project documentation, see [docs/index.md](docs/index.md) |
| `backlog/` | backlog.md tasks (managed by the `backlog` CLI) |
| `AGENTS.md` | Rules for agents and contributors |

## Documentation

Documentation entry point: **[docs/index.md](docs/index.md)**

Anchor chain: [README.md](README.md) → [docs/index.md](docs/index.md) →
[docs/PROJECT.md](docs/PROJECT.md)

Changelog: **[CHANGELOG.md](CHANGELOG.md)**

Report security vulnerabilities: **[SECURITY.md](SECURITY.md)**

Further topics:
[Architecture](docs/architecture.md) · [Tests](docs/testing.md) ·
[Acceptance catalog](docs/abnahme.md) ·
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
Version tags have the format `v` followed by the version from `VERSION`
(currently `0.0.0`).

## Git workflow and hooks

Autohook runs all scripts belonging to a hook type and returns the first failed
exit code. The hook types to install can be configured via `AUTOHOOK_HOOKS`.
`post-index-change` and `reference-transaction` are not installed.

New hook scripts live in `.githooks/hooks/<hook-type>/`. The three-digit
number in the file name sets the order; scripts must be executable.

### Hook checks

Short overview (details in [docs/quality.md](docs/quality.md)):

- `pre-commit/010` — linting and formatting (Python, YAML, JSON, Markdown,
  MegaLinter).
- `pre-commit/020-hygiene` — conflict markers, case duplicates, large files.
- `pre-commit/030-secret-scan` — secret scan of the staged diff.
- `pre-commit/040-typos` — typo check.
- `pre-commit/050-markdown-links` — Markdown links.
- `pre-commit/060-role-write-scope` — committed paths against the `Role:`
  trailer of the commit message ([docs/agents.md](docs/agents.md)).
- `pre-commit/070-project-start` — project-start evidence.
- `pre-commit/080-backlog-worktree` — rejects `backlog/` changes from a linked
  worktree.
- `pre-push/010` — protected branches and branch-to-task binding.
- `pre-push/020` — tags against the project version.
- `pre-push/030` — `uv lock --check`.
- `pre-push/040` — pushed refs against `origin/<default-branch>`.
- `commit-msg/010` — Conventional Commit format.
- `post-merge/010`, `post-checkout/010` — `uv sync --frozen`.

Branch patterns and optional check tools are in
[docs/workflow.md](docs/workflow.md) and [docs/quality.md](docs/quality.md).

## Startup check

```bash
scripts/doctor.sh
```

The startup check verifies the hooks including `core.hooksPath` and symlink
target, the executability of the hook scripts, `skills-lock.json` with `jq`,
and the version source. A missing `backlog/` is reported as a warning. It
checks `uv` and a lockfile only if they exist in the project. Exit 1 only
occurs on real errors; a missing Python or `uv` alone does not make the check
fail.

If the hooks are not installed, the startup check reports the missing hook
types and exits with status 1. After
`bash .githooks/autohook.sh install` it runs without errors.

## Configuration and secrets

The template for the local configuration ships as `config/env.example`. Copy
it to the local environment file at the project root and enter the values only
in the copy:

```bash
cp config/env.example <lokale-env-datei>
```

The local file is excluded in `.gitignore` and is never committed. Secrets
(passwords, tokens, API keys) belong exclusively there, never in Markdown files
or in Git. The template contains only placeholders and comments; it is the only
file with environment variables that is versioned.

## Test automation (ATDD)

A runnable ATDD example is in `examples/atdd-pricing/`: business scenarios,
keywords, glue library and a minimal demo test object, with its own
`pyproject.toml` and `uv.lock`.
Documentation: **[docs/robotframework-atdd.md](docs/robotframework-atdd.md)**

```bash
cd examples/atdd-pricing
uv sync
uv run robot --pythonpath src -d reports tests/acceptance
```

## Repository components

| Component | Path | Purpose |
| --- | --- | --- |
| Autohook dispatcher | `.githooks/autohook.sh` | Installs hook entry points and runs the scripts per hook type |
| Hook scripts | `.githooks/hooks/<type>/` | Contains the checks and procedures of the respective hook type |
| Editor configuration | `.editorconfig` | Unifies editor settings |
| MegaLinter configuration | `.megalinter.yaml` | Configures MegaLinter |
| OpenCode configuration | `opencode.jsonc` | Enables the language servers; see [docs/lsp.md](docs/lsp.md) |
| Python project configuration | `pyproject.toml` | Project metadata and tool configuration (commitizen, ruff) |
| Skill lockfile | `skills-lock.json` | Records skill metadata |
| Agent Skills | `.agents/skills/` | Storage for portable agent skills |
| Judge skill | `.agents/skills/judge/SKILL.md` | Checks task acceptance criteria and evidence, not code quality |
| Spec delta template | `docs/templates/spec-delta.md` | Template for documented specification changes |
| Spec template | `docs/templates/spec.md` | Template for specifications |

---

*Update this README on relevant code or configuration changes.*
