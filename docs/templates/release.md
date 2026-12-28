# Template for a release task

A release is a task without a level prefix with the CLI type `chore`. It
belongs to a release branch. Binding are the
[release rules](../workflow.md#5-semver-and-release-rules) and the general
[workflow commands](../workflow.md#3-workflow-commands).

## Fields and title

- **Title:** `{{release-outcome}}` — without a level prefix.
- **CLI type:** `chore`.
- **Milestone:** `{{milestone-id}}`.
- **Assignee:** `{{role}}`.
- **Version source:** `VERSION`; the version is the first non-empty line of
  this file.
- **Target version:** `{{version-from-version-source}}`.

The branch follows the task pattern from
[Workflow, section 1](../workflow.md#1-branch-naming-convention) and the
release pattern from section 5:
`M{{milestone-number}}/task-{{task-id}}-release`.

## Description and acceptance criteria

### Release scope

{{release-scope-and-relevant-commits}}

### Acceptance criteria

- The target version matches the result of `cz bump` and the `VERSION` file.
- `CHANGELOG.md` was updated manually in Keep a Changelog format; `cz bump`
  does not write this file.
- Before the first release a baseline tag exists with `v` plus the complete
  value of the version source.
- The release branch was opened as a pull request and the PR checks were
  awaited.
- After the merge, `main` carries the tag `v{{version}}`; it matches `v` plus
  the complete value of the version source exactly.

## Process

1. Create the release branch and worktree as in section 5.
2. Run the preview and the version change:

   ```bash
   uvx --from commitizen==4.20.1 cz bump --dry-run --yes
   uvx --from commitizen==4.20.1 cz bump --files-only --yes
   ```

3. Update `CHANGELOG.md` manually.
4. Commit the release change and push the branch.
5. Open the pull request, await the checks and merge the PR after review. The
   general PR commands are in
   [Workflow, section 3](../workflow.md#3-workflow-commands).
6. On `main` set the tag `v{{version}}` and push it.

A baseline tag before the first release also uses `v` plus the complete version
value, including any existing pre-release suffix. The tag must match the source
value exactly.

## CLI command

```bash
scripts/backlog.sh task create "{{release-outcome}}" \
  --type chore \
  --description "{{release-scope-and-target-version}}" \
  --assignee {{role}} \
  --milestone {{milestone-id}} \
  --ref docs/workflow.md#5-semver-and-release-rules \
  --ac "{{version-source-and-target-version-match}}" \
  --ac "{{changelog-is-updated-manually}}" \
  --ac "{{release-pr-is-merged-and-tag-matches-version-source-exactly}}"
```
