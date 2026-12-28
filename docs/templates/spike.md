# Template for a spike

A spike is a time-boxed task with a learning goal. The binding status rules are
in [Task Management, section 7](../task-management.md#7-task-status).

## Fields and learning goal

- **Title:** `{{learning-goal}}` — without a level prefix.
- **CLI type:** `spike`.
- **Initial question:** {{concrete-question-the-spike-answers}}
- **Time box:** {{time-box}}
- **Outcome:** {{expected-insight-or-decision}}
- **Assignee:** `{{role}}`.
- **Milestone:** `{{milestone-id}}`, if applicable.

The time box and the learning goal belong in the description and criteria.
There is no separate CLI option for the time box.

## Acceptance criteria

- {{initial-question-is-answered-or-the-lack-of-a-usable-answer-is-documented}}
- {{decision-is-recorded-in-a-record-or-in-the-task}}
- {{short-report-with-findings-and-evidence-is-in-the-task-or-linked}}

Spike code is not merged; it is discarded or rewritten. The rule and the result
format (decision plus short report) are also in
[Project start, section 3](../project-start.md#3-spikes).

## Status and completion

A spike always ends with `Done` or `Cancelled`; it does not stay open:

- **`Done`:** The initial question is answered and the decision is recorded in
  a record or in the task.
- **`Cancelled`:** There is no usable answer, the time box was exceeded or the
  question is outdated.

## CLI command

```bash
scripts/backlog.sh task create "{{learning-goal}}" \
  --type spike \
  --description "{{initial-question-time-box-and-learning-goal}}" \
  --assignee {{role}} \
  --milestone {{milestone-id}} \
  --ref {{specification-or-source}} \
  --ac "{{initial-question-and-outcome-are-traceable}}" \
  --ac "{{decision-is-recorded}}"
```

Use `--milestone` and `--ref` only when they apply. The status and cancellation
rules are in [Task Management, section 7](../task-management.md#7-task-status).
