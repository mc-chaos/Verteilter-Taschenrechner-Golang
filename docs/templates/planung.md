# Planning: milestone → epic → story → task

Worked example for the top-down decomposition described in
[Task Management, section 10](../task-management.md#10-decomposition).
All commands run in the main checkout via `scripts/backlog.sh`.

Scenario: milestone `M1` delivers one addition end to end. The IDs are
assigned by the CLI; read them from the output and use them in the children
(`--parent`, `--dep`, `--milestone`).

```bash
# 1. Milestone: goal, exit criteria and scope derived from docs/SPECS.md
scripts/backlog.sh milestone create "M1 Walking Skeleton"
scripts/backlog.sh milestone list --plain
# -> m-1  M1 Walking Skeleton   (example ID)

# 2. Epic: one measurable outcome
scripts/backlog.sh task create "[epic] Addition end to end" \
  --type task \
  --milestone m-1 \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "A user adds two numbers in the WebUI and sees the persisted sum" \
  --assignee orchestrator
# -> TASK-1

# 3. Story: user-visible outcome plus checkable criteria
scripts/backlog.sh task create "[story] Compute and show one sum" \
  --type task \
  --parent TASK-1 \
  --milestone m-1 \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "An entered sum is persisted and displayed after a reload" \
  --assignee orchestrator
# -> TASK-2

# 4. Task: vertical slice, DoR checked (section 3)
scripts/backlog.sh task create "Calculation core for addition" \
  --type feature \
  --parent TASK-2 \
  --milestone m-1 \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --doc docs/architecture.md \
  --ac "Add(2, 3) returns 5" \
  --ac "Invalid input returns a typed error" \
  --assignee prover
# -> TASK-3

# 5. Task with a dependency: --dep, not prose
scripts/backlog.sh task create "REST endpoint for addition" \
  --type feature \
  --parent TASK-2 \
  --milestone m-1 \
  --dep TASK-3 \
  --ref docs/SPECS.md#4-funktionale-anforderungen \
  --ac "POST /add returns the sum as JSON" \
  --ac "A failing calculation returns 4xx with an error body" \
  --assignee fixer
# -> TASK-4
```

Then the planning gate applies ([Task Management, section 10](../task-management.md#10-decomposition)):
every story has at least one task, every task meets the DoR and has an
assignee, the dependency graph is acyclic, and the exit criteria are
formulated. Only then is the milestone activated.

Waves for this example: wave 1 is `TASK-3` alone; wave 2 is `TASK-4`
(depends on `TASK-3`). Two lanes in one wave would need disjoint write
scopes.
