# Documentation — Index

[README](../README.md) → **docs/index.md** → [PROJECT.md](PROJECT.md)

Central entry point for the project documentation. From here, all
existing documents under `docs/` are reachable. The README links to this
index and to `docs/PROJECT.md`.

## Documents

| Document | Path | Description |
|----------|------|--------------|
| README | [../README.md](../README.md) | Entry, setup and usage |
| Core principles | [principles.md](principles.md) | Binding working principles |
| Project start | [project-start.md](project-start.md) | Walking skeleton, spikes, gates, metrics |
| Post-finish | [post-finish.md](post-finish.md) | Milestone completion and validation template |
| Workflow | [workflow.md](workflow.md) | Branches, commits, workflow commands |
| Agent overview | [agents.md](agents.md) | Roles, write authority, agent catalog and gates |
| Task management | [task-management.md](task-management.md) | Backlog and tasks |
| Quality | [quality.md](quality.md) | Hooks and language-neutral quality checks |
| Code documentation | [best-practices-code-dokumentation.md](best-practices-code-dokumentation.md) | Best practices for code-level docs (Go doc comments) |
| Tests | [testing.md](testing.md) | Test strategy and test evidence |
| Security | [security.md](security.md) | Security rules |
| Acceptance catalog | [abnahme.md](abnahme.md) | Generic acceptance catalog with project parameters |
| Threat model | [threat-model.md](threat-model.md) | Threats per component (STRIDE) |
| Project documentation | [PROJECT.md](PROJECT.md) | Project overview (vision, scope, architecture) |
| Architecture | [architecture.md](architecture.md) | Architecture skeleton (C4, interfaces) |
| Specification | [SPECS.md](SPECS.md) | Requirements and specification skeleton |
| API specs | [specs/rest.yaml](specs/rest.yaml), `internal/grpcapi/calculator.proto`, [specs/calculator.wsdl](specs/calculator.wsdl) (superseded) | REST/JSON API, gRPC contract and historical SOAP WSDL |
| Architecture decisions | [adr/README.md](adr/README.md) | ADR directory, template and process |
| Product decisions | [pdr/README.md](pdr/README.md) | PDR directory, template and process |
| Tools and sources | [tools.md](tools.md) | Sources and project-local procurement of the tools |
| Language Server | [lsp.md](lsp.md) | OpenCode configuration and language servers |
| Observability | [observability.md](observability.md) | Logs, metrics and traces |
| Test automation (ATDD) | [robotframework-atdd.md](robotframework-atdd.md) | Robot Framework example under `examples/atdd-pricing/` |
| Communication | [communication.md](communication.md) | Agent bus, context and handover |
| Suggested skills | [suggested_skills.md](suggested_skills.md) | Suggested agent skills and installation |
| Skill review | [skills-review.md](skills-review.md) | Skill review register (origin, license, hash, status) |
| Project guidelines | [../AGENTS.md](../AGENTS.md) | Agent rules and workflow |
| Judge skill | [../.agents/skills/judge/SKILL.md](../.agents/skills/judge/SKILL.md) | Check in the judge gate |

## Templates

- [feature.md](templates/feature.md) — feature prompt template
- [bug.md](templates/bug.md) — bug prompt template
- [refactor.md](templates/refactor.md) — refactoring prompt template
- [review.md](templates/review.md) — review prompt template
- [votum.md](templates/votum.md) — template for a gate vote
- [adr.md](templates/adr.md) — ADR prompt template
- [spec-delta.md](templates/spec-delta.md) — specification change
- [spec.md](templates/spec.md) — template for a new specification
- [planung.md](templates/planung.md) — Planning template: milestone → epic → story → task with backlog commands
- [meilensteine.md](templates/meilensteine.md) — milestone structure and rules (orientation baseline)
- [meilenstein.md](templates/meilenstein.md) — milestone template: goal, planning gate, completion
- [epic.md](templates/epic.md) — epic prompt template
- [story.md](templates/story.md) — story prompt template
- [task.md](templates/task.md) — task prompt template with checks and evidence
- [decision.md](templates/decision.md) — decision task linking an ADR or PDR
- [pdr.md](templates/pdr.md) — PDR template pointer to the binding template
- [analyse.md](templates/analyse.md) — analysis task template
- [spike.md](templates/spike.md) — spike template (time-boxed, always closed)
- [release.md](templates/release.md) — release task template
- [frage.md](templates/frage.md) — question to the human as a backlog task
- [backlog-config.yml](templates/backlog-config.yml) — status list for `backlog/config.yml`

## Evidence

Versioned evidence under `docs/nachweise/` (see [testing.md](testing.md#9-tests-in-the-gate-and-evidence)):

- [m7-abnahme.md](nachweise/m7-abnahme.md) — M7 acceptance report (TASK-9.5)
- [task-7-2.md](nachweise/task-7-2.md) — FR-001..FR-008 coverage audit (TASK-7.2)

## Anchor chain

The documents reference each other in a fixed order:

```text
README.md  ->  docs/index.md  ->  docs/PROJECT.md
README.md  ->  docs/index.md  ->  docs/principles.md
README.md  ->  docs/index.md  ->  docs/project-start.md
README.md  ->  docs/index.md  ->  docs/post-finish.md
README.md  ->  docs/index.md  ->  docs/architecture.md
README.md  ->  docs/index.md  ->  docs/adr/README.md
README.md  ->  docs/index.md  ->  docs/pdr/README.md
README.md  ->  docs/index.md  ->  docs/SPECS.md
README.md  ->  docs/index.md  ->  docs/suggested_skills.md
README.md  ->  docs/index.md  ->  docs/skills-review.md
README.md  ->  docs/index.md  ->  docs/workflow.md
README.md  ->  docs/index.md  ->  docs/agents.md
README.md  ->  docs/index.md  ->  docs/quality.md
README.md  ->  docs/index.md  ->  docs/best-practices-code-dokumentation.md
README.md  ->  docs/index.md  ->  docs/security.md
README.md  ->  docs/index.md  ->  docs/task-management.md
README.md  ->  docs/index.md  ->  docs/templates/feature.md
README.md  ->  docs/index.md  ->  docs/templates/bug.md
README.md  ->  docs/index.md  ->  docs/templates/refactor.md
README.md  ->  docs/index.md  ->  docs/templates/review.md
README.md  ->  docs/index.md  ->  docs/templates/votum.md
README.md  ->  docs/index.md  ->  docs/templates/adr.md
README.md  ->  docs/index.md  ->  docs/templates/spec-delta.md
README.md  ->  docs/index.md  ->  docs/templates/spec.md
README.md  ->  docs/index.md  ->  docs/templates/meilensteine.md
README.md  ->  docs/index.md  ->  docs/templates/meilenstein.md
README.md  ->  docs/index.md  ->  docs/templates/epic.md
README.md  ->  docs/index.md  ->  docs/templates/story.md
README.md  ->  docs/index.md  ->  docs/templates/task.md
README.md  ->  docs/index.md  ->  docs/templates/decision.md
README.md  ->  docs/index.md  ->  docs/templates/pdr.md
README.md  ->  docs/index.md  ->  docs/templates/analyse.md
README.md  ->  docs/index.md  ->  docs/templates/spike.md
README.md  ->  docs/index.md  ->  docs/templates/release.md
README.md  ->  docs/index.md  ->  docs/templates/frage.md
README.md  ->  docs/index.md  ->  docs/templates/backlog-config.yml
README.md  ->  docs/index.md  ->  docs/testing.md
README.md  ->  docs/index.md  ->  docs/observability.md
README.md  ->  docs/index.md  ->  docs/lsp.md
README.md  ->  docs/index.md  ->  docs/tools.md
README.md  ->  docs/index.md  ->  docs/robotframework-atdd.md
README.md  ->  docs/index.md  ->  docs/abnahme.md
README.md  ->  docs/index.md  ->  docs/threat-model.md
README.md  ->  docs/index.md  ->  docs/specs/rest.yaml
README.md  ->  docs/index.md  ->  docs/specs/calculator.wsdl
README.md  ->  docs/index.md  ->  docs/nachweise/m7-abnahme.md
README.md  ->  docs/index.md  ->  docs/nachweise/task-7-2.md
```

- [README.md](../README.md) links to this index.
- This index links to all existing documents under `docs/`, directly or via
  the [ADR](adr/README.md) and [PDR](pdr/README.md) indexes.
- The detailed docs (`workflow`, `quality`, `security`, `task-management`,
  `project-start`) link back to `AGENTS.md` and this index.

## Backlog

- The backlog is initialized in this repository; tasks live in `backlog/tasks/`
  (see [Task management](task-management.md)).

## Notes

- One topic per file (short, focused Markdown files).
- New documents are added here in the index and included in the anchor
  chain.
