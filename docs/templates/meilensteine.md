# Milestone Structure

## Purpose and binding status

This template is an **orientation baseline** for the milestone structure of a
project. It summarizes the common ground of several evaluated projects so that
every milestone is a backlog record and every work item hangs on exactly one
milestone.

The binding sequence and the current state of this project are the milestone
table in [docs/PROJECT.md](../PROJECT.md#11-milestones). This document
describes the rules around it; it does not duplicate the table's status
values. The rules for creating and completing milestones are in
[Task Management, section 6](../task-management.md#6-milestones).

A fillable template for goal, planning gate and completion is
[meilenstein.md](meilenstein.md); individual templates for the backlog children
are [epic.md](epic.md), [story.md](story.md), [task.md](task.md) and
[decision.md](decision.md).

## Milestone sequence

The identifiers follow `M<number>` with an optional sub-level
`M<number>.<number>`. The names in use are recorded in
[docs/PROJECT.md](../PROJECT.md#11-milestones). The typical order:

| Identifier | Name | Goal |
| --- | --- | --- |
| M-1 | Pre-start (phase) | Interview, skills, repository setup |
| M0 | Skeleton | Repository, hooks, backlog, LSP |
| M1 | Walking skeleton | One function end to end |
| M2 | Concept and specifications | Requirements, specification, architecture |
| M3 | Repository infrastructure | Tooling and checks that every later milestone relies on |
| M4 | Calculation core | Domain model and rules |
| M5 | Services | Application services and interfaces |
| M6 | Persistence, queue and observability | Store, queue, logs, metrics, traces |
| M7 | Acceptance tests | Acceptance matrix and end-to-end tests |
| M8 | Documentation | Project documentation complete and current |
| M9 | CI and release | Pipeline, versioning, release |
| M10 | Authentication | Only when the project has authentication |
| M11 | Human acceptance | Acceptance by the human, then completion |
| Mx | Directive | One milestone per directive, at the end |

The project decides the names and the count; the template's sequence is the
starting point, not a second source next to the table in
[docs/PROJECT.md](../PROJECT.md).

## M-1 Pre-start

M-1 is a **phase, not a backlog milestone**: before the start signal there is
no backlog and the pre-project exception applies. Contents:

- Pre-start interview with the human (questions on runtime, tools, test paths,
  skills, repository visibility; see [Project start](../project-start.md)).
- Installation of the programming, framework and technology-specific skills
  for the roles of the project.
- Repository setup (GitHub repository, branch protection, topics).

Results of the phase:

- ADR/PDR from the interview.
- `docs/PROJECT.md` with the technology table.
- `docs/SPECS.md` with the requirements and assumptions.

## M0 Skeleton

- Repository scaffold, hooks installed, backlog initialized (`backlog init`),
  LSP set up project-locally.
- The **ADR/PDR from the pre-start interview** are created, indexed and linked
  from the affected documents.
- Exit criterion: `scripts/doctor.sh` is green.

## M1 Walking skeleton

- One function end to end through all planned components.
- Compose stack for local dependencies.
- First end-to-end test that accepts the vertical slice.
- Only then build out breadth and depth.

## M2 to M11 and Mx

- **M2 Concept and specifications:** specification, project overview and
  architecture skeleton.
- **M3 Repository infrastructure:** repository conventions, local checks and
  hooks.
- **M4 Calculation core:** domain model, rules, validation.
- **M5 Services:** application services, interfaces, persistence.
- **M6 Persistence, queue and observability:** store, queue, logs, metrics,
  traces.
- **M7 Acceptance tests:** acceptance matrix and end-to-end tests (rule below).
- **M8 Documentation:** project documentation complete, current and linked.
- **M9 CI and release:** pipeline, versioning (SemVer), release.
- **M10 Authentication:** only when the project has authentication; otherwise
  drop it explicitly.
- **M11 Human acceptance:** acceptance by the human, then completion.
- **Mx Directive:** one milestone per directive, always at the end.

### Acceptance rule

- For every ADR and PDR there is at least one end-to-end test.
- The end-to-end matrix covers every surface-relevant function **positively**,
  **negatively** and **across functions**. See
  [Acceptance catalog](../abnahme.md) and [Test concept](../testing.md).

## Mandatory epics per milestone

Every milestone contains at least these epics:

- **Implementation** of the planned function.
- **Tests:** end-to-end, observability and documentation tests.
- **Documentation:** affected `docs/*.md`, `README.md`, `CHANGELOG.md`.
- **Review/hardening:** review findings, security, robustness.
- **Project-specific component epics:** one epic per component if the project
  has several.

## Hard rules

- **Every milestone is a backlog record**, not a convention on task titles. A
  milestone name in the title does not replace a record.
- **Every work item hangs on exactly one milestone.**
- **Every epic is an `[epic]` task with `--milestone`.**
- **Children hang on their epic, story or task via `--parent`.**
- **Planning gate before `active`:** the milestone only becomes active once the
  [planning gate](../task-management.md#planning-gate-before-a-milestone-starts)
  has run and the marker `Planning-Gate: PASS` is in the milestone task.
- **Task on `In Progress` before the start**, with assignee and plan.
- **Technically checked:** the single-active rule and the milestone assignment
  are checked by the hook `pre-push/010` and `scripts/backlog-hygiene.sh`.

## Checkpoints for decisions

- **Judge gate per `[decision]` task:** `--doc` points to the ADR or PDR, and
  the record names the task ID.
- **Milestone completion:** all `[decision]` tasks are `Done` and all records
  are `accepted`.
- **Documentation checks:** every record exists, is entered in the index and
  is current.

## Anti-patterns

- Milestone only as a task title instead of a backlog record.
- Epics without a milestone.
- Tasks without a milestone assignment.
- Hierarchy used differently per milestone (sometimes epic → story → task,
  sometimes flat).

## Command example

Parents first, children after: `--parent` needs the ID of the parent. The first
call with a new `--milestone` creates the milestone record in the backlog; the
assigned IDs are shown by `scripts/backlog.sh milestone list --plain`.

```bash
# 1. Epic in the milestone
scripts/backlog.sh task create "[epic] {{component}}" --type task \
  --milestone {{milestone-id}} --assignee {{role}} \
  --ref docs/SPECS.md#4-functional-requirements \
  --ac "{{epic-acceptance-criterion}}"

# 2. Story under the epic
scripts/backlog.sh task create "[story] {{story-title}}" --type task \
  --parent <epic-id> --milestone {{milestone-id}} --assignee {{role}} \
  --ac "{{story-acceptance-criterion}}"

# 3. Task under the story
scripts/backlog.sh task create "{{task-title}}" --type feature \
  --parent <story-id> --milestone {{milestone-id}} --assignee {{role}} \
  --doc docs/architecture.md \
  --ac "{{acceptance-criterion-1}}" --ac "{{acceptance-criterion-2}}"
```
