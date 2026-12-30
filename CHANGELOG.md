# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and versioning follows [Semantic Versioning](https://semver.org/).
SemVer is mandatory for every project. Version tags use the format
`v` followed by the value of `VERSION`.

## [Unreleased]

### Added

- Rebuilt the static WebUI for TASK-34.11 in `webui/index.html`,
  `webui/styles.css` and `webui/app.js`: English-default/German-toggle
  localization persisted in browser storage, a session login gate and logout,
  calculation submission with 500 ms result polling up to a 5 s client
  deadline, localized validation/error/overload/timeout states, personal
  history and admin history, and trace-ID adoption from `data-trace-id` or
  response headers (`X-Trace-Id`, then W3C `traceparent`) for API requests.
- Frontend OIDC authentication (TASK-34.10): authorization-code login with
  PKCE S256, one-time state/nonce validation, server-side sessions in the
  `calc_session` cookie, `user`/`admin` roles, `/api/session` and
  admin-only `/api/admin/history`; result reads are owner-scoped for
  non-admins, with indistinguishable `404` responses for foreign or ownerless
  rows. Pending logins and in-memory sessions are bounded and expired entries
  are cleaned up; IdP calls use a 10-second default timeout. Documented routes,
  configuration, behavior and the low-impact GET logout-CSRF residual risk in
  the README, architecture guide, REST contract and security guide.
- Backend gRPC service (TASK-34.8; `internal/backend`, `cmd/backend`): TLS
  `SubmitCalculation` on `:8083` with runtime-generated certificates in
  `/run/grpc-tls`, a 64 KiB receive limit, validation before side effects,
  persist-before-queue ordering, backpressure (16 concurrent, 128 waiting),
  HTTP dependency health on `:8081`, and graceful shutdown.
- Frontend REST/JSON API (TASK-34.9; `internal/api`, `internal/frontend`,
  `cmd/frontend`): `POST /api/calculate`, `GET /api/results/{id}`,
  `GET /api/history` and `GET /api/health` per `docs/specs/rest.yaml`; TLS gRPC
  submission with error mapping, Redis result reads using `XREAD BLOCK 5000`,
  a session interface seam, read-only history limited to 10 entries, aggregate
  health checks, and a 64 KiB request-body limit.
- Updated `.agents/skills/project-manager-backlog/SKILL.md` from
  `_tpl_Project` at `ee06eb6` for Backlog CLI 2.0.4 guidance, preserving the
  main-checkout wrapper and project-specific acceptance-criteria rule.
- Rebuild v2 (TASK-34.7): added `internal/grpcapi/calculator.proto` and its
  generated Go stubs for unary `Calculator.SubmitCalculation`; the request
  carries `operator`, `left`, `right`, and optional `owner_sub`/`owner_name`,
  while the response contains only `accepted` and `calculation_id`; added the
  gRPC and protobuf Go dependencies.
- Restart v2 rebuild (TASK-34.6): recreated `internal/worker` (retention loop,
  consumer-group consume loop with acknowledgement, job processing with the
  `CALCULATION_FAILED` result contract) and the `cmd/result-worker` and
  `cmd/history-worker` commands with environment parsing and graceful shutdown.
- Restart v2 rebuild (TASK-34.5): recreated the stdlib RESP2 Redis Streams
  client (`internal/stream`) with XADD, XREAD (COUNT/BLOCK), XGROUP CREATE,
  XREADGROUP and XACK, context/deadline handling, and in-process `net.Pipe`
  contract tests.
- Restart v2 rebuild (TASK-34.4): recreated the PostgreSQL store
  (`internal/store`) with a migration runner and embedded SQL schema for
  `calculations` (nullable result, status, owner columns, `created_at` set by
  the database, and indexes); insert-time retention keeps the newest 10 rows
  per owner in the inserting transaction under a per-owner advisory lock;
  admin history returns the newest 10 per owner, capped at 30; migrations use
  an advisory lock; fake-driver contract tests.
- Restart v2 rebuild (TASK-34.3): recreated the operator HTTP/JSON service
  (`cmd/operator`, `internal/operator`) with `POST /add|/sub|/mul|/div`,
  `GET /health`, a 64 KiB body limit, stable error codes
  (`DIVISION_BY_ZERO`, `INVALID_OPERAND`, `INVALID_REQUEST`, `NOT_FOUND`,
  `METHOD_NOT_ALLOWED`), `OPERATOR_ADDR` default `:8082`, and the HTTP `Client`
  with `RemoteError`/`ErrUnavailable`; table-driven `httptest` coverage.
- Restart v2 rebuild (TASK-34.2): recreated the Go module base (`go.mod`) and
  calculation core `internal/calc` with arbitrary-precision integer arithmetic
  (`math/big`) for `+ - * /`, a 100-digit operand limit, zero-operand
  rejection, division truncation toward zero, and stable sentinel errors;
  table, property, and fuzz tests cover FR-001–FR-008.
- Template alignment (TASK-32): added missing template rules to `AGENTS.md`
  and `docs/` — approval of role and permission extensions before
  implementation (`docs/workflow.md` section 7), mandatory skill review,
  spec before code (`docs/principles.md` section 6), expanded project-start
  clarification catalog and GitHub repository settings
  (`docs/project-start.md` section 1).
- Template alignment (TASK-29): `docs/best-practices-code-dokumentation.md`
  and twelve templates under `docs/templates/` (`analyse.md`,
  `backlog-config.yml`, `decision.md`, `epic.md`, `frage.md`,
  `meilensteine.md`, `meilenstein.md`, `pdr.md`, `release.md`, `spike.md`,
  `story.md`, `task.md`) taken over from the template and adapted to Go and
  English; index and anchor chain updated.
- Template alignment (TASK-30): scripts `backlog-hygiene.sh`, `check-docs.sh`,
  `doctor.sh` advisories; hooks aligned (`commit-msg` `Task:` trailer,
  `pre-commit/050` `.agents/` exception, `pre-commit/060` deny list/test paths
  and warden `.github/` + `.cursorrules`, `pre-push` milestone check);
  `.github/copilot-instructions.md`, `.github/PULL_REQUEST_TEMPLATE.md`,
  `.cursorrules` added.
- Template alignment for skills: 27 missing skills added under
  `.agents/skills/`, `skills-lock.json` updated to 86 entries with licenses,
  review register `docs/skills-review.md` plus check script
  `scripts/skills-review-check.sh`, and per-agent skill mapping in
  `docs/agents.md` section 4.
- CodeQL analysis extended to Go: `.github/workflows/codeql.yml` uses a
  language matrix (`python`, `go`) with Go autobuild, producing the checks
  `Analyze (python)` and `Analyze (go)`; `.yamllint` sets `line-length` to
  100 for SHA-pinned workflow lines.
- Asynchronous calculation split (ADR-012): the backend validates the
  request, stores the row as `pending` and publishes the job; the
  `result-worker` consumes the job stream in a consumer group, evaluates over
  the operator service, updates the row to `done`/`error` and publishes the
  result; the frontend filters result entries by `calculation_id` and `status`.
- Redis consumer groups (`XREADGROUP` with acknowledgement) and
  `XREAD BLOCK` for the frontend result reader.
- Schema migrations in `internal/store/migrate.go`, applied by the backend at
  startup.
- Added OpenTelemetry setup (TASK-34.12) to all five Go
  services: OTLP/HTTP trace and metric setup from
  `OTEL_EXPORTER_OTLP_ENDPOINT`, W3C `traceparent` propagation across HTTP,
  gRPC and the asynchronous worker path, trace-correlated structured logs, and
  `calculations.total`, `http.server.duration` and
  `dependency.health.status` metrics. Empty endpoints do not export telemetry;
  invalid endpoints fail startup.
- Acceptance runner `scripts/acceptance.sh` with normal, timeout and overload
  profiles, plus the M7 acceptance report
  `docs/nachweise/m7-abnahme.md`.
- History retention: `cmd/history-worker` prunes stored rows on an interval
  (`HISTORY_KEEP`, `HISTORY_INTERVAL`).
- Operator service `cmd/operator` with HTTP/JSON endpoints per operator, and
  the separate `result-worker` and `history-worker` binaries (M5, ADR-011).
- Security rule for proxy and client address (`docs/security.md`
  section 7): the edge proxy overwrites `X-Forwarded-For`, the frontend
  trusts the header only from its own proxy, spoofing tests are mandatory.
- Human contact via the agent bus documented: `bus_send` with `to: "Mensch"`
  delivers to `.bus/inbox/Mensch/` and additionally sends an ntfy
  notification to the phone; a ticket ID in `subject` or `text` as well as a
  short, secret-free wording are mandatory (`docs/communication.md`,
  `.agents/skills/agent-bus/SKILL.md`).
- Acceptance catalog `docs/abnahme.md` (generic, with project parameters) and
  threat-model skeleton `docs/threat-model.md` (STRIDE per component)
  created and linked.
- Every question, decision or exception for the human is created in addition
  to the chat as a backlog task with assignee `Mensch` (ID in the title,
  answer in the task, closed afterwards); details in
  `docs/task-management.md` section 9.
- Clarification duty before project start: questions about tools and versions
  are asked instead of assumed; missing tools are reported instead of
  replaced, and open questions block the start.
- ATDD test automation with Robot Framework as a standalone example
  under `examples/atdd-pricing/`: business `.robot` scenarios, keywords and
  glue library, demo test object `pricing_demo`, own `pyproject.toml` and
  `uv.lock`; documentation in `docs/robotframework-atdd.md`.
- Project-start hook `.githooks/hooks/pre-commit/070-project-start` with
  shared check logic in `scripts/lib/project-start-checks.sh`: directly
  checked points (Git repository, `backlog/`, milestone `M1`, `gh` connection,
  LSP and MCP configuration in `opencode.jsonc`) and marker obligation for
  points that cannot be checked under `docs/projekt-start/`; `scripts/doctor.sh`
  reports the same state in the section `== Projektstart ==`; documentation in
  `docs/project-start.md` section 1.
- Wrapper `scripts/backlog.sh` that always runs `backlog` in the main checkout,
  and hook `pre-commit/080-backlog-worktree` that rejects commits staging
  `backlog/` from a linked worktree; doctor hint about it.
- `SECURITY.md` with a reporting channel for security vulnerabilities created;
  the roles `documenter` and `chronicler` (role `governance`) maintain it.
- Vote template `docs/templates/votum.md` added, referenced by the judge skill;
  linked in the index and in the anchor chain.
- Restricted shell for `documenter` and `chronicler` (only `git add` and
  `git commit`) documented in `docs/agents.md` section 3.
- Milestone completion documented as its own procedure:
  `docs/post-finish.md` describes the automatic completion run from M2
  with its own agent preset, eight peer epics and the handling
  of findings (blockers as follow-up tasks, every decision as an ADR plus
  backlog task).
- Go module with the calculator core: exact arbitrary-precision arithmetic
  via `math/big`, operands limited to 100 digits.
- SOAP 1.1 codec (hand-written with `encoding/xml`) with DOCTYPE and
  external-entity protection against XXE.
- REST API handlers for `/api/calculate`, `/api/results/{id}`, `/api/history`
  and `/api/health`.
- Backend SOAP calculation handler that persists the accepted calculation
  before publishing it to the stream (save-before-publish).
- PostgreSQL repository for calculations and history.
- Minimal RESP2 Redis stream client.
- Frontend adapters: SOAP submitter, stream result reader, history source
  and health probe.
- `cmd/frontend` and `cmd/backend` entry points.
- Bilingual static WebUI (English by default, German toggle).
- Rootless Podman Compose topology with PostgreSQL, Redis, OTel collector and
  an nginx edge.
- Robot acceptance suites and project-local robot tooling under
  `config/robot/`.
- Milestone-start synchronization rule for local `main`, including the
  required `origin/main...main` count check; local
  `pre-commit/090-main-commit-guard` and its Bats test
  (`tests/unit/main-commit-guard.bats`), documented in
  `docs/workflow.md` and `docs/quality.md`.

### Changed

- TASK-4 updates Workroot permissions in `opencode.jsonc`: all existing agents
  may read the external `_tpl_Project` directory, while `edit`, `write` and
  `apply_patch` are denied there. Read/env and shell rules are unchanged; the
  update takes effect after a confirmed host reload.
- Restart v2 (TASK-34.1): removed the previous calculator software artifacts
  (Go product code and tests, WebUI assets, Robot acceptance suites,
  service/deployment/container configuration, and examples) while keeping
  documentation, ADRs, PDRs, README, `AGENTS.md`, hooks, scripts, CI workflows,
  backlog, and agent configuration; the rebuild follows under M13. CI skips
  the Go lint/test steps and CodeQL Go analysis when `go.mod` is absent.
- Per-agent permissions migrated 1:1 from
  `.opencode/oh-my-opencode-slim.json` to native `opencode.jsonc`
  `agents.<id>.permissions` for oh-my-opencode-slim 3.0.11 (`judge`,
  `orchestrator`, `smith`, `prover`, `warden`, `documenter`, `chronicler`);
  permission content is unchanged.
- TASK-38 (Council Q46): aligned `warden`'s native permissions in
  `opencode.jsonc` with its existing write scope by allowing `edit` and `write`
  for `webui/**` and `worktrees/**/webui/**`; the change takes effect after a
  confirmed host reload.
- SOAP 1.1 between frontend and backend replaced by gRPC with TLS (ADR-014):
  unary `SubmitCalculation` (`internal/grpcapi/calculator.proto`) returns the
  calculation ID while the result stays asynchronous over Redis Streams;
  errors map to `invalid_argument`, `resource_exhausted` and `internal`; the
  request limit is 64 KiB via `MaxRecvMsgSize`; TLS certificates are generated
  at runtime into `/run/grpc-tls` (`BACKEND_GRPC_TLS_*`), server on `:8083`,
  frontend dials `backend:8083`; backend health stays HTTP on `:8081`;
  `docs/specs/calculator.wsdl` is superseded and kept for history.
- Documentation audit for M8: README rewritten for the current project state,
  docs index completed, milestone table updated, stale statements in
  architecture, observability, quality and testing corrected, ADR-011 title
  corrected.
- The backend no longer calculates: it validates, persists and queues. The
  dispatch to the operator service moved to the result worker (ADR-012).
- The frontend reads `FRONTEND_RESULT_STREAM` first and falls back to
  `RESULT_STREAM` (default `results`); the result worker writes to
  `RESULT_STREAM`.
- Context discipline of the orchestrator anchored in `AGENTS.md` §0
  (small outputs, delegation, external memory, concise bus) and
  described in `docs/communication.md` section 1.
- Council anchored in `AGENTS.md` and described in `docs/communication.md`,
  `.agents/skills/agent-bus/SKILL.md` and `docs/agents.md`.
- Council vote switched to majority: a majority vote counts as the
  human's answer; on a tie or 0 votes the human decides
  (`AGENTS.md` section 4, `docs/agents.md`).
- Hooks hardened: Bash 4.4 gate for `020-hygiene` and `060-role-write-scope`,
  temporary files under `.tmp/`, backup of foreign hooks before replacement,
  derivation of hook types from existing directories and checking of the
  installed entries.
- Write paths of `smith` and `warden` extended, and writing manifests under
  `tests/` locked for `prover`; `pre-push/010` additionally allows
  `backlog/<YYYY-MM-DD>` as a branch pattern.
- Hook documentation corrected and the backlog process via the daily
  branch added to the workflow and task-management documentation.
- Documentation clarified: the `backlog` CLI resolves the project by searching
  upwards from the cwd; worktree pitfall and reference to `scripts/backlog.sh`
  in `docs/workflow.md` and `docs/task-management.md`.
- `scripts/backlog.sh` described in the backlog skill and in
  `docs/task-management.md` section 8: invoke via the wrapper so that `backlog`
  always runs in the main checkout.
- AGENTS.md: orchestrator may only run Git commands;
  `.bus/**` as write scope (runtime state); terminology
  vote/subagent/milestone; bus details refer to
  `docs/communication.md`.
- Documentation: gate chain aligned with the documentation gate; terminology
  unified; `docs/communication.md` new; README hook texts streamlined;
  SemVer only normative in `docs/workflow.md`.
- `warden` may write `.github/workflows/` (permission and role hook); the
  table in `docs/workflow.md` section 7 reflects this.
- `governance` may write `CLAUDE.md`.
- `VERSION` is now maintained by `warden` instead of `smith`; the role
  table in `docs/agents.md` section 2 is adjusted.
- `orchestrator` may additionally write the codemap files `.slim/codemap.json`,
  `codemap.md` and `*/codemap.md` (host permissions and role hook); the table
  in `docs/workflow.md` section 7 reflects this.
- `orchestrator` may run the codemap script (`codemap.mjs`) in the shell in
  addition to Git commands, so the codemap can be updated more autonomously;
  write authority for the codemap files remains unchanged.
- Agent overview `docs/agents.md` created, role table migrated there from
  `docs/workflow.md` §7, references updated.
- Threat-model skeleton `docs/threat-model.md` extended with target type/target,
  triage and rationale in the STRIDE table, a table
  "Countermeasures" with stable `C` IDs, residual assessment, decision and
  review date for the residual risks, and a section "Assumptions"
  (modelled on precogly).
- Agent catalog in `docs/agents.md` extended with the descriptions of `fixer`,
  `explorer`, `oracle`, `observer` and `designer` from the
  host agent configuration.
- Task status vocabulary extended with `Cancelled` (`docs/task-management.md`
  section 7): applies to abandoned spikes, superseded questions and replaced
  tasks, requires a justification comment and does not count as done;
  the status list is maintained in `backlog/config.yml` after `backlog init`.
- Spikes are always closed: `Done` with the initial question answered and
  the decision recorded, or `Cancelled` when no usable answer exists, the
  timebox is exceeded or the question is superseded.
- GitHub is mandatory: `main` lives on GitHub, every pull request against `main`
  runs via GitHub (`gh pr create` / `gh pr merge`); the
  repository visibility (public or private) is asked at project start.
- PR flow completed in `docs/workflow.md`: `gh pr checks --watch`
  waits for the checks before the merge, and updating `main` uses
  `git pull --ff-only`.
- Troubleshooting hint in `docs/quality.md`: on a MegaLinter
  cache error, repeat the commit exactly once; repeated failure
  is a real finding.
- `git add` and `git commit` enabled for `smith`, `prover` and `warden`;
  all other Git write commands (`push`, `merge`, `rebase`, `reset`,
  `restore`, `stash`, `checkout`, `apply`, `worktree`, `branch`) remain
  blocked (`docs/agents.md` section 3).
- The documentation roles `documenter` and `chronicler` (`governance`) may
  additionally run the backlog wrapper `scripts/backlog.sh`, so that
  `backlog` always runs in the main checkout (`docs/agents.md` section 3).
- Role write scopes extended for the Go source paths and `webui/`.
- `.editorconfig` aligned with `gofmt` (tabs for Go, final newline).
- Removed separate human approval for pushes: pushing is part of the normal
  workflow; direct pushes to `main` remain forbidden.

### Fixed

- `scripts/backlog.sh` clears Git hook environment variables (`GIT_DIR` and
  others), so the backlog CLI reliably reads the main checkout from worktrees
  and hooks; fixes wrong milestone queries in `pre-push/010-prevent-main-push`
  (TASK-33).
- The model configuration validator now also covers marketplace
  and custom agents. Agents without a model are reported as a warning;
  `--strict` exits the validator with status 1 only if
  an agent has no model. Other warnings do not block; without
  `--strict` the status remains 0.
- The root `pyproject.toml` uses a valid placeholder as package name
  (`projektname`) instead of `{{project_name}}`. The previous value was not a
  valid package name per PEP 508, causing `uv` to abort on every
  project-reading invocation — also in subprojects such as
  `examples/atdd-pricing`, because it reads the root `pyproject.toml` as well.
- Redis container starts as the `redis` user without the dropped
  capabilities the upstream entrypoint would need.
- SELinux relabel (`:z`) for the nginx mounts so the WebUI assets and the
  nginx configuration are readable inside the container.
- WebUI operator click target selected the wrong element.
- SOAP client faults from the backend are mapped to `INVALID_OPERAND`
  instead of a generic error.

<!-- The project adds its comparison links here once a remote exists:
    [Unreleased]: https://example.com/compare/v1.0.0...HEAD -->
