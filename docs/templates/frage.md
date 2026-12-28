# Template for a question to the human

Every question, decision or exception for the human is recorded as a backlog
task in addition to the chat. The rules are in
[Task Management, section 9](../task-management.md#9-rules) and the ID
convention in
[AGENTS.md, section 4](../../AGENTS.md#4-sprache-und-dokumentation).

## Fields and title

- **Title:** `[{{question-id}}] {{question-title}}`, for example
  `[Q1] {{question-title}}`, `[E1] {{question-title}}` or
  `[A1] {{question-title}}`.
- **Assignee:** `Mensch`.
- **CLI type:** a type accepted in
  [section 4](../task-management.md#4-task-types-and-hierarchy).
- **Question and context:** {{complete-question-and-decision-context}}

The type prefixes mark the question ID: `Q` for questions, `E` for decisions
and `A` for exceptions. IDs are assigned sequentially within the session and
are not reused.

## Acceptance criteria

- {{question-is-presented-to-the-human-for-an-answer}}
- {{answer-is-noted-in-the-task}}
- {{task-is-closed-after-the-answer}}

## Procedure

1. Create the task with the unique ID in the title and assign it to `Mensch`.
2. Note the answer in the task.
3. Close the task after the answer.

As long as the backlog is not initialized, the pre-project exception from
[Task Management, section 9](../task-management.md#9-rules) applies.

## CLI command

```bash
scripts/backlog.sh task create "[{{question-id}}] {{question-title}}" \
  --type {{cli-type-from-section-4}} \
  --assignee Mensch \
  --description "{{question-and-context}}" \
  --ac "{{answer-is-noted-in-the-task}}" \
  --ac "{{task-is-closed-after-the-answer}}"
```
