# Workflow

[README](../README.md) → [docs/index.md](index.md) → **workflow.md**

Rules for branches, commits and the path to `main`.
Back-reference: [AGENTS.md](../AGENTS.md)

## 1. Branch naming convention

Two phases:

### Pre-project phase

As long as `backlog/` does not exist:

- Branch and worktree folder: `{{branch-name}}` (short slug).
- There is no task ID and no branch pattern check; the pull request is
  the evidence.

### From project start

From project start, every feature branch and every worktree belongs to exactly
one task. The task pattern is:

```text
^M[0-9]+(\.[0-9]+)?/task-[0-9]+(\.[0-9]+)*(-[a-z0-9-]+)?$
```

In addition, the daily branch `backlog/<YYYY-MM-DD>` is allowed for the
backlog. It is an exception to the task branch and needs no own
worktree:

1. During the day the backlog is changed in the main checkout and always via
    the `backlog` CLI — also by subagents working in a worktree.
2. At the end of the workday, at the latest before a handover,
    `fast-generic` creates the branch `backlog/<date>` in the main checkout and
    commits the backlog state there with the trailer `Role: backlog`.
3. This commit may contain only paths under `backlog/`. Every
    other path in the same commit falls under the Golden Rule.
4. The branch is merged into `main` with `git merge --no-ff`.

The `backlog` CLI resolves the project by searching upwards from the current
directory. In a worktree it therefore finds `<worktree>/backlog/`
instead of the backlog of the Git root. Run `backlog` only in the
main checkout – easiest via `scripts/backlog.sh` or with
`BACKLOG_CWD=<git-root>` – and never change `backlog/` in a worktree.
The hook `pre-commit/080-backlog-worktree` rejects such commits.

Until the merge, the backlog changes are visible only in the main checkout.
`pre-push/010-prevent-main-push` allows `backlog/<YYYY-MM-DD>` alongside the
task pattern; a push to `main` remains blocked, even if it contains a merge.
`main` is therefore updated on GitHub via a pull request from the backlog
branch.

Examples:

| Branch | Meaning |
| --- | --- |
| `{{branch-name}}` | Pre-project |
| `M1/task-12` | Milestone M1, task 12 |
| `M2/task-7-fix-lychee` | Milestone M2, task 7, slug `fix-lychee` |
| `M1.1/task-3.2` | Sub-milestone M1.1, task 3.2 |
| `backlog/2026-12-09` | daily backlog branch |

- The milestone identifier follows the
  [milestone rules](task-management.md#6-milestones). The branch contains the
  **project identifier** (`M1`, `M1.1`), not the backlog ID of the milestone
  (`m-0`). Backlog assigns this ID itself and does not allow renaming it.
- The task number in the branch is the number from the file name `task-<n>`
  under `backlog/tasks/`; the display ID `TASK-<n>` is the same number in
  uppercase.
- Backlog silently creates an unknown milestone passed as `--milestone`.
  Check the assigned IDs with
  `backlog milestone list --plain` before naming a branch.
- Worktree names follow the branch name exactly.
- Task branches may carry multi-level task IDs: `task-<ID>(.<ID>)*`
  (`M1/task-2.1-<topic>`, `M1/task-2.1.7`).
- The commit type is in the commit message, not in the branch name.

**Check by the hook:** `pre-push/010` checks the task pattern or the
backlog pattern once `backlog/` exists in the repo root. `BRANCH_PATTERN`
replaces the pattern (POSIX ERE), `BRANCH_CHECK=off` disables the
branch check. The block for `main` and the default branch is unaffected.
For a branch `M<n>/task-...` the hook also checks `M<n>` against the active
milestones: it blocks the push only when exactly one other milestone is
active; with an unknown format, no active milestone or more than one active
milestone it only warns. Without `backlog/` (pre-project) there is no branch
check.

## 2. Commit convention (Conventional Commits)

Format: `{{type}}({{scope}}): {{result}}` — scope optional.

Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `test`, `chore`,
`ci`, `build`, `perf`, `revert`, `bump`.

The `commit-msg` hook (`conventional-pre-commit`) enforces the format locally.
Merge commits (`Merge pull request ...`) are allowed. With
`gh pr merge --merge` the platform-generated default subject remains
unchanged; task ID and milestone do not have to be in the merge commit. They
are evidenced in the task and pull request.

From project start additionally trailers:

```text
  Role: {{role}}
  Task: {{task-id}}
```

In the pre-project phase the `Task:` trailer is omitted. From project start
(`backlog/` present) the `commit-msg/010` hook enforces a non-empty `Task:`
trailer for every commit; the only exception is `Role: backlog` for the daily
backlog branch. `pre-commit/060-role-write-scope` checks the `Role:` trailer
against the write authority from [agents.md](agents.md).

Examples:

- `feat(api): add health endpoint`
- `docs: describe worktree workflow`
- `fix(hooks): correct megalinter invocation`
- `chore: ignore generated reports`

## 3. Workflow commands

```bash
# 0. Sync check before starting a new milestone (must print: 0	0)
git fetch origin
git rev-list --left-right --count origin/main...main

# 1. Update main
git checkout main
git pull --ff-only origin main

# 2. Create worktree + branch
git worktree add worktrees/{{branch-name}} -b {{branch-name}}

# 3. Work and commit in the worktree
cd worktrees/{{branch-name}}

# 4. Push the branch
git push -u origin {{branch-name}}

# 5. Open the pull request
gh pr create --base main --head {{branch-name}}

# 6. Wait for the pull request checks
gh pr checks {{pr-number}} --watch

# 7. Merge the PR (after review) and delete the branch
gh pr merge {{pr-number}} --merge --delete-branch

# 8. Remove the worktree, update main
cd {{main-checkout}}
git worktree remove worktrees/{{branch-name}}
# A removed worktree directory can remain as a prunable entry.
# Without prune, git branch -d refuses to delete the branch.
git worktree prune
git branch -d {{branch-name}}
git checkout main
git pull --ff-only origin main
```

`origin` is the project's GitHub repository. `main` lives there and is
updated exclusively via the pull request (`gh pr create` /
`gh pr merge`).

Keep local `main` synchronized with `origin/main` regularly, no later than
the end of an epic or milestone. Before starting a new milestone, run
`git fetch origin` and
`git rev-list --left-right --count origin/main...main`; the command must
print `0	0`. Otherwise, if local `main` contains commits not on
`origin/main`, send them through a branch and pull request first. Then run
`git pull --ff-only origin main` locally to synchronize with the updated
remote. Do not start new work until the check returns `0	0`.

Pushing branches is part of the normal workflow and does not require separate
human approval. Direct pushes to `main` remain forbidden by GitHub branch
protection and `pre-push/010-prevent-main-push`; changes reach `main` through
a branch and pull request.

## 4. Exception: bypassing a hook

Only when the human user explicitly instructs it may the
`pre-push` hook be bypassed with `git push --no-verify`. That is the
exception, not the rule.

## 5. SemVer and release rules

SemVer and release apply to every project.

- Versioning according to [Semantic Versioning](https://semver.org/):
  `MAJOR.MINOR.PATCH`.
- The version source is `version` in `pyproject.toml` (`[project]`;
  commitizen reads it with `version_provider = "pep621"`).
- Pre-release suffixes are allowed if they are in the version source.
  A tag must exactly match `v` plus the complete source value.
- Tags: `v{{major}}.{{minor}}.{{patch}}` (`tag_format = "v$version"`).
- Tool: commitizen (`cz`) with `cz_conventional_commits`; configuration in
  `pyproject.toml` under `[tool.commitizen]`.
- Mapping: `feat` → MINOR, `fix` → PATCH, `BREAKING CHANGE` → MAJOR.
- Before the first release a baseline tag is required so that `cz bump` can
  calculate the next version.

### Release process

```bash
# 1. Create release worktree and branch
#    From project start the release branch belongs to a release task.
git worktree add worktrees/M{{milestone}}/task-{{task-id}}-release \
  -b M{{milestone}}/task-{{task-id}}-release

# 2. Preview: derive the next version from the commits
uvx --from commitizen==4.20.1 cz bump --dry-run --yes

# 3. Write the version to the version source (no commit, no tag)
uvx --from commitizen==4.20.1 cz bump --files-only --yes

# 4. Commit, push, open the PR
git commit -am "chore(release): bump version to {{version}}"
git push -u origin M{{milestone}}/task-{{task-id}}-release

# 5. After the merge to main, set the tag and push it
git checkout main && git pull origin main
git tag v{{version}}
git push origin v{{version}}
```

- `CHANGELOG.md` stays manual (Keep a Changelog); `cz bump` does not write it.
- The tag comparison is an exact match against `v` plus the version source.
  `pre-push/020` reads the version source and skips the check with a note if
  the source or the required tool is missing or the version is not readable.
- A baseline tag uses `v` plus the complete version value,
  including any existing pre-release suffix.
- **Range check:** `pre-push/040` checks the commit range of the actually
  pushed refs against `origin/<default-branch>`, not against a
  baseline tag. The baseline tag is needed only for `cz bump` and for the
  version comparison. If the remote default branch or `cz`/`uvx` is missing,
  the hook skips with a note.
- **Fresh remote:** With a newly created remote, `origin/HEAD` is not
  set, and the hook cannot determine the default branch. Set it
  once with `git remote set-head origin -a`; afterwards the range check runs.

## 6. Worktrees (mandatory)

Development takes place in a Git worktree. The main checkout stays on
`main` and clean.

- Worktree root: `worktrees/` (gitignored, inside the project)
- Folder and branch carry the same name:
  - Pre-project: `{{branch-name}}`, as long as `backlog/` does not exist.
  - From project start: the branch follows the task pattern from section 1.

```bash
# Pre-project
git worktree add worktrees/{{branch-name}} -b {{branch-name}}

# From project start
git worktree add worktrees/M1/task-12 -b M1/task-12

git worktree list
```

- Hooks apply automatically (shared `.git/hooks`).
- If a `uv.lock` exists, `post-checkout` synchronizes the environment
  with `uv sync --frozen`; without a lockfile this hook is a no-op.
- One worktree per task; no parallel changes in the same worktree.
- Creation is idempotent: if the branch or worktree exists, it is
  reused, not recreated.
- A worktree with unversioned changes is not removed with `--force`;
  back up first, then remove.
- No direct commit on `main`, not even in the main checkout. The local
  `pre-commit/090-main-commit-guard` rejects direct commits on `main` while
  allowing merge commits created by `git merge` via `.git/MERGE_HEAD`;
  `pre-push/010-prevent-main-push` remains unchanged.

### Cleanup

```bash
git worktree remove worktrees/{{branch-name}}
# remove prunable entries before deleting the branch
git worktree prune
git branch -d {{branch-name}}
```

## 7. Write authority

The binding role and path assignment as well as the limits of the roles are in
[agents.md](agents.md).

Role and permission extensions require the approval of the human or a
majority Council vote **before** implementation. Only then does the
maintenance order table → hook → host permissions follow (see
[AGENTS.md](../AGENTS.md)).

## 8. Context and handover

- After every epic and every milestone the orchestrator runs a `compact`.
- It estimates its context usage; at the limit it does not continue working
  but writes the handover.
- The handover is `docs/uebergabe.md`, not chat text: status per task, next
  steps, open decisions, known pitfalls, verifying commands.
- It explicitly reports that it is handing over and ends the work.

Details: [communication.md](communication.md).

## 9. Temporary files

- Project temp: `.tmp/` in the project root, gitignored.
- Per task `.tmp/{{task-id}}/`; clean up at the end of the task.
- Never commit `.tmp/`.
- Lanes (subagents) put their temporary output and logs under `.tmp/` in the
  project; nothing is written outside the project directory.
- Do not write to `~`, `/var/tmp` or other project directories.
- Exception: temp provided by the harness (`{{harness-temp}}`) for
  tool output.

## 10. Acceptance

The project-wide acceptance after the gates (test, judge, devil, review,
documentation) follows the [acceptance catalog](abnahme.md);
quality checks and hooks are in [quality.md](quality.md).

## 11. Spec before code

Every coding session follows specification → contract → test →
implementation.

- Before the first line of code the specification is present in
  `docs/SPECS.md`; for a behaviour change the spec delta there.
- The task names the specification via `--ref`.
- Only then follow the implementation plan (`--plan`), the red test and the
  code.
- Without a specification no implementation lane starts; the finding is
  recorded in the task and the work stops.
