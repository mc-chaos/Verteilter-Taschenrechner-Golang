# Milestone Completion (Post-Finish)

[README](../README.md) → [docs/index.md](index.md) → **post-finish.md**

This document is the instruction template for completing a milestone. It
describes when the run starts, which preset it uses, how its tasks are
structured and how findings are handled.

## 1. Purpose

After all tasks of a milestone are closed (Done or Cancelled), the metrics
captured and the retrospective held, the state is reassessed. The run checks
architecture, security settings, documentation, threat model, observability,
DB design and API design and proposes simplifications and accelerations.

The goal is a genuine reassessment, not confirmation of the assumptions from
development. A run that only confirms what was built has missed its purpose.

## 2. Applicability

- The run applies only from milestone M2. M1 (Walking Skeleton) is a thin
  first stage and has no completion run.
- The run starts **automatically** as soon as the orchestrator considers the
  milestone complete. The human does not approve it.
- A milestone counts as complete according to
  [project-start.md](project-start.md#2-milestones) when all tasks are
  complete, the evidence is linked, the metrics captured and the
  retrospective held.

## 3. Own preset

The completion run uses a **different agent preset** than development, for
example `opencode-test` instead of the development preset (`free` or
`openrouter-free`). The preset used per phase is recorded in the result.

The reason is confirmation bias: if the same models and roles that wrote the
code check their own work, they tend to confirm the development assumptions.
Different models and roles force a second, independent view.

## 4. Instruction template

The following block is the assignment to the completion round. It is passed
verbatim; `{{meilenstein}}` is replaced.

```text
Carry out the milestone completion for M{{meilenstein}}. Validate
architecture, security settings, documentation, threat model,
observability, DB design and API design and propose simplifications and
accelerations without losing individual services (services are not
merged or removed). Create an equal-ranking main task ([epic]) for each
point and break it down into sub- and sub-sub-tasks according to the
guidelines for the most fine-grained task creation (task-management.md
sections 3 and 4). Work through all epics including stories and tasks
fully autonomously. If you have questions, ask everyone via the bus
(Council) and follow the majority verdict. The workroot knows the exact
requirements and the procedure.
```

## 5. Task structure

Eight equal-ranking main tasks without a common root are created. Each
carries `[epic]` in the title; below it are `[story]`, then tasks and
subtasks. The `--parent` link carries the hierarchy, as described in
[task-management.md](task-management.md#4-task-types-and-hierarchy). Each
leaf meets the
[Definition of Ready](task-management.md#3-definition-of-ready-leaf).

| Point | Responsible role | Expected evidence |
| --- | --- | --- |
| Architecture | `oracle` (+ `explorer`) | Assessment, target sketch, ADR draft |
| Security settings | `paladin` (+ `warden`) | Review report, configuration diff |
| Documentation | `chronicler` | Gap list, updated docs |
| Threat model | `paladin` (+ `skeptic`) | Updated threat model |
| Observability | `warden` + `oracle` | Metric and trace finding |
| DB design | `oracle` | Schema assessment, migration proposal |
| API design | `oracle` | API assessment, contract draft |
| Simplification/acceleration | `oracle` | Proposal list with effort and benefit |

## 6. Autonomy and Council

- The completion round works through all epics fully autonomously,
  including stories and tasks.
- It asks questions via `bus_send` to `"*"` according to
  [AGENTS.md](../AGENTS.md) section 4; the bus mechanism is described in
  [communication.md](communication.md).
- The evaluation follows the majority of verdicts received on time. On a tie
  or 0 verdicts, the human decides.
- The workroot is a participant and knows the procedure.

## 7. Findings and completion

Each finding is assigned to a class:

| Class | Meaning | Consequence |
| --- | --- | --- |
| Blocker | prevents safe or correct operation | follow-up task in the backlog (mandatory) |
| Improvement | fixable weakness without acute pressure | normal task |
| Idea | possible simplification or acceleration | normal task, lower priority |

Only blockers are mandatory. Since the milestone is already complete, a
blocker is created as a **follow-up task** in the backlog instead of
reopening the milestone. Non-blockers are recorded as normal tasks but do
not block.

Every decision from the run is documented as an **ADR** and linked with a
**backlog task**: ADR plus backlog task. The ADR names the triggering task
ID, the task points to the ADR via `--doc` (see
[task-management.md](task-management.md#4-task-types-and-hierarchy)).

## 8. Scope

The general Definition of Done in
[AGENTS.md](../AGENTS.md#6-definition-of-done) remains unchanged.
Post-finish is an additional layer per milestone, not a replacement for the
normal task flow.
