# Template for an analysis task

An analysis task starts as an analysis; its result decides whether the work is
split into subtasks. The rules for splitting are in
[Task Management, section 3](../task-management.md#3-definition-of-ready-leaf)
and [section 4](../task-management.md#4-task-types-and-hierarchy).

## Fields and title

- **Title:** `{{analysis-goal}}` — without a level prefix.
- **CLI type:** a matching type from
  [section 4](../task-management.md#4-task-types-and-hierarchy).
- **Trigger:** {{newly-found-work-or-cause-after-three-unsuccessful-splits}}
- **Analysis question:** {{concrete-question-the-analysis-answers}}
- **Assignee:** `{{role}}`.
- **Milestone:** `{{milestone-id}}`, if applicable.

Newly discovered work starts as an analysis task. After three unsuccessful
splitting attempts the blocked task becomes `Blocked`; an analysis task takes
over the cause.

## Acceptance criteria

- {{analysis-question-is-answered-and-result-documented-in-the-task}}
- {{follow-up-work-or-no-further-action-is-named}}
- {{if-needed-subtasks-are-derived-from-the-result}}

The analysis result decides whether and how the work is built out through
subtasks; not every analysis has to produce subtasks.

## CLI command

```bash
scripts/backlog.sh task create "{{analysis-goal}}" \
  --type {{cli-type-from-section-4}} \
  --description "{{trigger-and-analysis-question}}" \
  --assignee {{role}} \
  --milestone {{milestone-id}} \
  --ref {{specification-or-source}} \
  --ac "{{analysis-result-is-documented}}" \
  --ac "{{follow-up-work-is-named}}"
```

Use `--milestone` and `--ref` only when they apply.
