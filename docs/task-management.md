# Task Management

[README](../README.md) → [docs/index.md](index.md) → **task-management.md**

Task management with backlog.md. The backlog is initialized; tasks live
under `backlog/tasks/`.
Back reference: [AGENTS.md](../AGENTS.md)

## 1. Tool

- Task management via **backlog.md** (CLI `backlog`).
- Matching agent skill: **`project-manager-backlog`**.
- Tasks live under `backlog/tasks/`.

## 2. Commands

```bash
# Initialize the backlog (only if backlog/ is missing)
# --agent-instructions none prevents backlog from writing its own AGENTS.md
# and overwriting the project rules.
backlog init "Verteilter-Taschenrechner-Golang" --agent-instructions none

# List tasks
backlog task list --plain

# Create a new task: one --ac per criterion, no commas in the text.
# The level is in the title, not in the type; see section 4.
backlog task create "[epic] {{epic-title}}" \
  --type task \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "{{epic-acceptance-criterion}}"

backlog task create "[story] {{story-title}}" \
  --type task \
  --parent {{epic-task-id}} \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "{{story-acceptance-criterion}}"

backlog task create "{{task-title}}" \
  --type feature \
  --parent {{parent-task-id}} \
  --dep {{dependency-task-id}} \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --doc docs/architecture.md \
  --ac "{{acceptance-criterion-1}}" \
  --ac "{{acceptance-criterion-2}}"

# Create an architecture or product decision
backlog task create "[decision] {{decision-title}}" \
  --type task \
  --doc docs/adr/ADR-NNN-{{short-title}}.md \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "{{decision-and-record-traceable}}"

# Add fields later when they become known
backlog task edit {{task-id}} \
  --modified-file {{file-path-1}} \
  --modified-file {{file-path-2}} \
  --plan "1. Agree the contract 2. Build the implementation"
```

**No commas in `--ac` values.** The CLI splits commas into separate criteria;
nine criteria otherwise become twenty-one fragments. Use enumerations with
"and", "—" or ":".

The implementation plan belongs in the backlog field `--plan` or in the
task, not in `docs/SPECS.md`. Only the orchestrator aligns open questions with
the human; subagents do not ask (see
[Principles](principles.md)).

The orchestrator does **not read** task files to understand them. It queries
`backlog task list --plain` and routes. The task file is the subagent's
working basis.

## 3. Definition of Ready (leaf)

A task is ready to start when all points are met:

1. The outcome is describable in one sentence.
2. Acceptance criteria are individually checkable, no either/or conditions.
3. Exactly one executing role.
4. Write needs are entirely within one area.
5. Finishable within one session, without switching context.
6. Dependencies named and done or marked as a precondition.
7. Test type and evidence named.
8. No open question that only the human can answer.

If a task violates a point, it is split. After three unsuccessful splitting
attempts: `Blocked` and an analysis task. The split procedure is in
[section 10](#10-decomposition).

## 4. Task types and hierarchy

This section is the **only** declaration of task types. `AGENTS.md` points
here and does not repeat the list.

### Types accepted by the CLI

`backlog task create --type` accepts, in the widely used version 1.49.2,
exclusively:

`bug`, `feature`, `enhancement`, `task`, `chore`, `docs`, `spike`

A call with `--type epic`, `--type story` or `--type decision` aborts with
`Invalid type`.

### Domain levels

The domain level is independent of that and is made visible in the **title**:

| Level | Title prefix | CLI type |
| --- | --- | --- |
| Epic | `[epic]` | `task` |
| Story | `[story]` | `task` |
| Decision | `[decision]` | `task` |
| Task | no prefix | `feature`, `enhancement`, `task`, `chore`, `docs`, `spike`, `bug` |
| Subtask | no prefix | same as task |

Example: `backlog task create "[decision] Redis Streams instead of AMQP"
--type task --doc docs/adr/ADR-001-....md`.

The prefix is mandatory so that `backlog task list --plain` shows the level
without a second type source existing. The `--parent` link stays unchanged
and carries the hierarchy.

### Why not the type

A type the CLI does not know is not an abstraction but a contract that the
tool breaks. Carrying the level in the title keeps the hierarchy visible and
the task file valid at the same time.

The hierarchy is linked with `--parent` in each case:

| Level | Meaning |
| --- | --- |
| Epic | An epic bundles a larger outcome into stories; it is not a single implementable task. |
| Story | A story describes a user- or domain-visible outcome within an epic; it is not an implementation task. |
| Task | A task delivers an independently checkable outcome for a story or directly for an epic; it is not a catch-all for several independent outcomes. |
| Subtask | A subtask splits a task into a smaller work step; it is not an independent replacement for the parent outcome. |

Linking: `Epic → Story → Task → Subtask`. A child gets the ID of its direct
parent via `--parent`. Tasks may also sit directly under an epic when no
story level is required.

### Definition of Ready per level

- **Epic:** Goal, scope and measurable outcome are described; the stories
  can be derived from them.
- **Story:** User or domain benefit and checkable acceptance criteria are
  described; dependencies and the associated epic are named.
- **Task and Subtask:** The eight binding leaf-task rules from section 3
  apply in full and unchanged.

### Definition of Done per level

- **Epic:**
  - [ ] All assigned stories are `Done` and the epic outcome is proven
        against its criteria.
  - [ ] Backlog status is `Done`. The epic is only `Done` when all children
        are `Done` or `Cancelled`; a `Cancelled` child needs its reason and
        an explicit note in the epic.
- **Story:**
  - [ ] All assigned tasks are `Done` and the story criteria are proven.
  - [ ] Backlog status is `Done`. The story is only `Done` when all children
        are `Done` or `Cancelled`.
- **Task and Subtask:**
  - [ ] Acceptance criteria are met, tests and evidence exist, changes are
        reviewed.
  - [ ] Backlog status is `Done` (after the merge, see
        [section 7](#7-task-status)).
- **Decision:** The linked record is `accepted` or the decision was
  rejected there with reasons; the record names the task ID back; backlog
  status is `Done`.

The general definition of done is in
[AGENTS.md, section 6](../AGENTS.md#6-definition-of-done).

A `decision` task concerns an architecture or product decision. The
mandatory field `--doc` points to
`docs/adr/ADR-NNN-{{short-title}}.md` or
`docs/pdr/PDR-NNN-{{short-title}}.md`; the record file names the triggering
task ID. See the [ADR process](adr/README.md) and
[PDR process](pdr/README.md).

### Linking between task and documentation

The task points to its documentation with `--doc` and to specifications and
other sources with `--ref`. An ADR, PDR or [docs/SPECS.md](SPECS.md) names the
ID of the task that triggered the entry. This backlink does not apply to
`CHANGELOG.md`, as it is release documentation. Templates:
[Specification](templates/spec.md)
and [Spec Delta](templates/spec-delta.md).

## 5. Mandatory and recommended fields

Mandatory (the CLI enforces only the title, but more applies in substance):

- Title as an outcome statement
- `-d` description: outcome and context, with a reference to the specification
- `--ac` per acceptance criterion, individually checkable
- Write scope: `--ref` for spec/sources and affected paths
- Executing role (`--assignee`)
- Test type and evidence

Fill in where possible (recommended, not required):

| Field | Flag | When |
| --- | --- | --- |
| Type | `--type` | always; allowed types in section 4 |
| Parent | `--parent <ID>` | for stories, tasks and subtasks; only on `create` |
| Dependencies | `--depends-on` / `--dep` | when precondition tasks exist |
| References | `--ref` | specification, sources, affected files |
| Documentation | `--doc` | related docs; mandatory for `decision` |
| Changed files | `--modified-file` | after the work, project-root-relative |
| Plan | `--plan` | at the start of work; on `create` only allowed in an active status |
| Milestone | `--milestone` | from project start; rules in section 6 |
| Labels | `--labels` (create), `--add-label` (edit) | when useful |
| Priority | `--priority` | when useful |
| DoD | `--dod` | project-specific points in addition to the defaults |

Rule: fill a field only when the information exists. Do not invent it. If it
is missing, it is noted as an open question in the task, or the task moves to
`Blocked`.

## 6. Milestones

The identifier follows `M<number>`, with a sub-level `M<number>.<number>` if
needed, for example `M1` or `M1.1`. Allowed status values are `planned`,
`active`, `completed` and `abandoned`.

A milestone is created in the backlog and tracked in the milestone table of
[docs/PROJECT.md](PROJECT.md); that table is maintained by another subagent and
is not duplicated here. The associated branch follows the pattern in
[workflow.md](workflow.md#1-branch-naming-convention).

A new milestone (number greater than 1) is only started once the previous
milestone is fully complete.

A milestone is `completed` when all assigned epics, stories and tasks are
complete, gate evidence is linked, milestone metrics are captured and a
retrospective has been held. The explicit check is in
[project-start.md](project-start.md#2-milestones).
Completed and abandoned milestones remain in the table with their status;
their tasks move to the backlog archive.

## 7. Task status

The allowed status values are in `backlog/config.yml`. After
`backlog init`, `Cancelled` is added there as well; the spelling must match
the configuration exactly. A status the CLI does not know is rejected.

**State of this repository:** `backlog/config.yml` currently lists only
`To Do`, `In Progress` and `Done`. The table below also uses `Blocked`,
`In Review` and `Cancelled`; these values must exist in the configuration
with exactly this spelling before they can be set. Maintaining that file is
outside this document.

### Transitions

| From → To | When | Who | Command |
| --- | --- | --- | --- |
| To Do → In Progress | at lane start, before the first change | executing role | `scripts/backlog.sh task edit <task-id> -s "In Progress" --assignee <role> --plan "1. … 2. …"` |
| any → Blocked | immediately when the task cannot continue; the comment names the reason and who or what blocks it | executing role | `scripts/backlog.sh task edit <task-id> -s "Blocked" --comment "Blocked: <reason>; waiting for <who/what>" --comment-author <agent>` |
| In Progress → In Review | as soon as the pull request is open, or the gate votes are present | lane | `scripts/backlog.sh task edit <task-id> -s "In Review"` |
| In Review → Done | only after the merge, on the same workday | lane or `fast-generic` | `scripts/backlog.sh task edit <task-id> -s "Done" --comment "Merged: PR #<number>, merge commit <sha>, evidence docs/nachweise/<task-id>.md" --comment-author <agent>` |
| any → Cancelled | the task is no longer pursued | role that owns the decision | see below; a reason comment is mandatory |

Example for the lane start:

```bash
scripts/backlog.sh task edit 123 -s "In Progress" --assignee prover \
  --plan "1. Read the spec 2. Write the failing test 3. Implement 4. Update the docs"
```

An `In Progress` without `--plan` and assignee is a finding. A `Blocked`
without a reason comment is invalid, just like a `Cancelled` without one.
The orchestrator sets no status; it reads it (section 8).

`Cancelled` applies to tasks that will no longer be done: abandoned spikes,
outdated or obsolete questions, replaced tasks. It does not apply to finished
work (that is `Done`) and is no substitute for `Blocked`: blocked means the
task is waiting for something and is still being pursued.

For `Cancelled`, a comment with the reason is mandatory:

`backlog task edit <task-id> --comment "<reason>" --comment-author <agent>`

A `Cancelled` without a reason is invalid.

`Cancelled` is closed but does not count as done: Definition of Done, metrics
and milestone completion treat the task as not completed.

**Spikes** (type `spike`) are time-boxed and have a learning goal. A spike
ends with `Done` or `Cancelled`, never open:

- `Done`: The initial question is answered and the decision is recorded. A
  spike without an answer is not `Done`.
- `Cancelled`: no usable answer, time box exceeded or the question is
  outdated.

The milestone status `abandoned` (section 6) is separate from this.

As long as `backlog/` is missing, this section is a requirement for projects:
there is no task status to set here (see the pre-project exception in
section 9).

## 8. Evidence

- Status, comments, acceptance criteria and other backlog data are changed
  during the day in the main checkout and always via the `backlog` CLI — also
  by subagents working in a worktree. No separate worktree is needed for
  that. The CLI resolves the project by searching upward from the current
  directory and would hit `<worktree>/backlog/` in a worktree; therefore run
  it exclusively in the main checkout, most easily via `scripts/backlog.sh`.
  The wrapper changes into the main checkout and passes all arguments
  unchanged to `backlog`, for example `scripts/backlog.sh task list --plain`
  or `scripts/backlog.sh task edit 123 -s "In Progress"` (details:
  [workflow.md](workflow.md)). It also clears Git hook environment variables
  such as `GIT_DIR`, so invocations from hooks or worktrees reach the main
  checkout.
- **Hygiene round before the daily commit:** `fast-generic` reconciles the
  state with `scripts/backlog.sh task list --plain -s "In Progress"` and
  reports orphaned tasks to the orchestrator, which routes them. A task is
  orphaned when it is `In Progress` without an open pull request, without an
  active worktree, or unchanged for more than N days. N is a project
  parameter; until it is fixed, the report names the age in days for every
  task.
- At the end of the workday, at the latest before a handover, `fast-generic`
  creates the daily branch `backlog/<YYYY-MM-DD>` in the main checkout,
  commits the backlog state with the trailer `Role: backlog` and merges it
  into `main` with `git merge --no-ff`.
- The commit may contain exclusively paths under `backlog/`; every other path
  in the same commit falls under the Golden Rule. Until the merge, the changes
  are visible only in the main checkout.
- Every change has evidence: command plus output, file or check result.
- "It runs" is not a statement.
- Handover to the next role as a file, not via memory.
- Suggestion: `.handoff/{{task-id}}.md` with goal, changes, commands,
  results and risks. At most 15 lines, details in linked files.
- Verdicts of the reviewing role as a **comment in the task**:
  `backlog task edit <task-id> --comment "..." --comment-author <agent>`.
- The reviewer checks off acceptance criteria with `--check-ac <index>`.
- The status is maintained by the role that does the work: the lane sets
  `In Progress`, `Blocked` and `In Review`; after the merge it, or
  `fast-generic`, sets `Done` with the closing comment (section 7). The
  orchestrator sets no status; it only reads it.
- Long evidence is stored as a file under `docs/nachweise/<task-id>.md` and
  linked from the task. A log under `tmp/` is not a durable reference; see
  [Test concept](testing.md#evidence-must-be-versioned).

## 9. Rules

- Create tasks according to the skill's rules: atomic, testable, one PR per
  task.
- Backlog changes go through the daily branch exception in section 8, not
  through a separate worktree; `main` is updated on GitHub via a pull request
  from the backlog branch.
- **Questions as a backlog task:** Every question, decision or exception for
  the human is created as a backlog task in addition to the chat and assigned
  to the assignee `Mensch` so that it is visible in the dashboard. The ID
  (`Q1`, `E1`, `A1` …) is in the title; the type follows section 4:
  `backlog task create "[Q1] {{question-title}}" --assignee Mensch --type {{type}}`
  (flags see section 5). The answer is noted in the task, then the task is
  closed. From project start; as long as `backlog/` is missing, the
  pre-project exception below applies.
- **Pre-project exception:** As long as there is no initialized backlog,
  milestone and task ID are dropped. The PR is then the evidence. From
  project start, the task requirement applies without exception.
- Task gate evidence:
  [project-start.md](project-start.md#6-task-completion-and-evidence).

## 10. Decomposition

Decomposition runs top-down: milestone → epic → story → task. Every level is
created before its children; a child receives the ID of its direct parent via
`--parent` (section 4). Run the CLI in the main checkout via
`scripts/backlog.sh`. A filled example is in
[the planning template](templates/planung.md).

### Milestone

1. Derive goal, exit criteria and scope from `docs/SPECS.md`.
2. List the epics that reach the exit criteria.
3. Create the milestone:
   `scripts/backlog.sh milestone create "M<n> <title>"`. The flags are shown
   by `backlog milestone create --help`.
4. Read the assigned ID from `backlog milestone list --plain` and use exactly
   this ID in the `--milestone` of the children. Never pass a guessed name:
   the CLI silently creates an unknown milestone
   ([workflow.md](workflow.md#1-branch-naming-convention)).

### Epic

One epic carries one measurable outcome.

```bash
scripts/backlog.sh task create "[epic] <outcome>" \
  --type task \
  --milestone <milestone-id> \
  --ref docs/SPECS.md#<anchor> \
  --ac "<measurable outcome>" \
  --assignee <role>
```

### Story

Stories are derived from user journeys or spec sections; each names its
source with `--ref`.

```bash
scripts/backlog.sh task create "[story] <user-visible outcome>" \
  --type task \
  --parent <epic-id> \
  --milestone <milestone-id> \
  --ref docs/SPECS.md#<anchor> \
  --ac "<checkable criterion>" \
  --assignee <role>
```

### Task

A task is a vertical slice: a user-visible result plus checkable acceptance
criteria. Before creating it, run the DoR check (section 3). If a point is
violated, split further or create a subtask.

```bash
scripts/backlog.sh task create "<outcome>" \
  --type feature \
  --parent <story-id> \
  --milestone <milestone-id> \
  --dep <precondition-task-id> \
  --ref docs/SPECS.md#<anchor> \
  --doc docs/architecture.md \
  --ac "<acceptance criterion 1>" \
  --ac "<acceptance criterion 2>" \
  --assignee <role>
```

### Splitting rules

- One executing role and one write scope per task.
- Finishable in one session.
- More than one independent outcome → several tasks.
- A dependency is `--dep`, not prose.
- Order the tasks as waves: a wave is a set of parallel lanes with disjoint
  write scopes. This matches the wave gates in
  [project-start.md](project-start.md#wave-gates).

### Planning gate before a milestone starts

- [ ] Every story has at least one task.
- [ ] Every task meets the DoR (section 3) and has an assignee.
- [ ] The dependency graph is acyclic (`--dep` links).
- [ ] The exit criteria are formulated.

Only then is the milestone activated
(`backlog milestone edit <milestone-id>`; status values in section 6, the
flag is shown by `backlog milestone edit --help`).

### Re-planning

If a task stops meeting the DoR while it runs (it grows, the write scopes
collide), it is split before continuing: stop, create the sibling or
subtasks, move the open work there and note in the parent what moved. After
three unsuccessful attempts the task becomes `Blocked` and an analysis task
is created (section 3). The analysis task names the cause and the proposed
split.
