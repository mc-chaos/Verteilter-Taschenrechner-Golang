# Template for a task

A task delivers an independently checkable outcome for a story or directly for
an epic. The binding rules are in
[Task Management, section 3](../task-management.md#3-definition-of-ready-leaf),
[section 4](../task-management.md#4-task-types-and-hierarchy) and
[section 5](../task-management.md#5-mandatory-and-recommended-fields).

## Fields and title

- **Title:** `{{task-title}}` — without a level prefix.
- **CLI type:** `bug`, `feature`, `enhancement`, `task`, `chore`, `docs` or
  `spike`.
- **Parent:** `{{story-or-epic-task-id}}`, set with `--parent`. For a subtask
  the parent is the task ID of the superordinate task.
- **Milestone:** `{{milestone-id}}`, set with `--milestone`.
- **Dependencies:** one `--dep {{task-id}}` per precondition.
- **References:** `--ref` points to the specification and relevant sources;
  `--doc` points to related documentation, if present.
- **Acceptance criteria:** one `--ac` per individually checkable criterion; no
  commas inside a value.
- **Plan:** `--plan` describes approach and risks at the start of work. On
  `backlog task create`, `--plan` is only allowed with an active status.
- **Additional Definition of Done:** `--dod`, if project-specific completion
  conditions are needed.

### Special forms

Subtasks use the same template without a prefix. They follow the same
mandatory-field, milestone and dependency rules as tasks.

- Own task templates: [spike](spike.md), [analysis task](analyse.md),
  [release task](release.md) and [question to the human](frage.md).
- For decision tasks, [decision.md](decision.md) applies.
- [feature.md](feature.md), [bug.md](bug.md) and [refactor.md](refactor.md)
  remain content patterns for the respective work, not level or special forms.

### Dependencies and waves

Precondition tasks are linked with `--dep`. Tasks in the same wave can run in
parallel when their write scopes are disjoint. A task with a dependency belongs
to a later wave; the dependency graph must be acyclic. Details are in
[Task Management](../task-management.md#10-decomposition).

## Description text

### Outcome and context

{{an-independently-checkable-outcome-and-context}}

### Write scope

{{affected-paths}} — in this repository, for example `cmd/`, `internal/` and
`tests/acceptance/`.

### Checks and evidence

State the commands that prove the outcome, for example:

- `go build ./...`
- `go vet ./...`
- `go test ./... -count=1`
- `golangci-lint run -c config/golangci.yml ./...` (manual, before the merge)
- `uv run --project config/robot robot tests/acceptance` when the API or the
  WebUI is touched and the stack is running

The commands and when they block are listed in [Quality](../quality.md).

### Definition of Ready

- Outcome is describable in one sentence.
- Acceptance criteria are individually checkable and contain no either/or
  conditions.
- Exactly one executing role and one write scope are named.
- The work is finishable within one session.
- Dependencies are named and done or marked as a precondition.
- Test type and evidence are named.
- There is no open question that only the human can answer.
- The specification is in `docs/SPECS.md` and named with `--ref`; for behavior
  changes the spec delta is present. For a pure refactoring, it is justified
  why no specification is needed.

### Definition of Done

- Acceptance criteria are met.
- Tests and evidence exist and the changes are reviewed.
- The pull request is merged and the backlog status is `Done`.

Details and splitting rules are in
[Task Management](../task-management.md#3-definition-of-ready-leaf).

## CLI command

```bash
scripts/backlog.sh task create "{{task-title}}" \
  --type {{cli-type}} \
  --description "{{outcome-and-context}}" \
  --assignee {{role}} \
  --milestone {{milestone-id}} \
  --parent {{story-or-epic-task-id}} \
  --dep {{precondition-task-id}} \
  --ref docs/SPECS.md#4-functional-requirements \
  --doc {{documentation-path}} \
  --ac "{{acceptance-criterion-1}}" \
  --ac "{{acceptance-criterion-2}}" \
  --dod "{{additional-project-specific-completion-condition}}"
```

The example shows optional fields for orientation. Use `--dep`, `--doc` and
`--dod` only when the respective information applies. `--plan` can be passed on
creation only with an active status; otherwise add it at the start of work.
