# Suggested Skills

Installed agent skills in this project and their origin. The installed state
is pinned in `skills-lock.json`.

> Skills are stored according to `AGENTS.md` (section 3, "Ablage von Agents
> und Agent Skills") under `.agents/skills/<skill-name>/`. Non-portable LLM
> directories (`.claude/`, `.opencode/`) are not versioned.

## Origin

External skills come from the sources listed below and are pinned in
`skills-lock.json` with source and commit. `project-manager-backlog`, `judge`
and `podman-fedora-rootless` are maintained locally; no external source is
documented for them.

## Installation (external sources)

```bash
# Caveman (token efficiency)
npx skills add JuliusBrussee/caveman

# Ponytail (lean, YAGNI-oriented code)
npx skills add DietrichGebert/ponytail

# Documentation Writer (Diátaxis)
npx skills add github/awesome-copilot

# GitHub CLI
npx skills add logicrw/gh-cli-skill

# Superpowers (brainstorming, systematic-debugging, writing-plans)
npx skills add obra/superpowers

# OpenTelemetry
npx skills add grafana/skills

# Playwright
npx skills add currents-dev/playwright-best-practices-skill

# Vitest
npx skills add antfu/skills

# pytest coverage
npx skills add github/awesome-copilot

# oh-my-opencode-slim free preset
# The bundled copy is adapted locally; a clone overwrites this
# adaptation.
git clone --depth 1 https://github.com/yekai1024/omoslim-free-model-config.git .agents/skills/omoslim-free-model-config
rm -rf .agents/skills/omoslim-free-model-config/.git
```

## Installed skills

| Skill | Origin | Purpose | License |
|-------|--------|---------|---------|
| `brainstorming` | external: `obra/superpowers` | Mandatory before creative work: develop ideas, requirements and plans | MIT |
| `caveman` | external: `JuliusBrussee/caveman` | Terse answer style, all technical facts kept | Apache-2.0 |
| `caveman-commit` | external: `JuliusBrussee/caveman` | Conventional commit message, compressed to the intent | Apache-2.0 |
| `documentation-writer` | external: `github/awesome-copilot` | Technical documentation following the Diátaxis framework | MIT |
| `gh-cli` | external: `logicrw/gh-cli-skill` | GitHub operations via the `gh` CLI | MIT |
| `judge` | local, no external source documented | Judge gate: check acceptance criteria and evidence completeness | project-owned |
| `omoslim-free-model-config` | external: `yekai1024/omoslim-free-model-config` | Align the free preset of oh-my-opencode-slim with the live model catalog | MIT |
| `opentelemetry` | external: `grafana/skills` | Instrumentation, OTLP export, collector and backend integration | Apache-2.0 |
| `playwright-best-practices` | external: `currents-dev/playwright-best-practices-skill` | Playwright tests: selectors, waiting, flakiness, POM, CI | MIT |
| `podman-fedora-rootless` | local, no external source documented | Rootless Podman on Fedora: Containerfiles, Compose, SELinux, networking | `unbekannt` |
| `ponytail` | external: `DietrichGebert/ponytail` | Lean mode: smallest complete solution | MIT |
| `ponytail-audit` | external: `DietrichGebert/ponytail` | Repo audit (bugs, security, load, missing tests, bloat) | MIT |
| `ponytail-debt` | external: `DietrichGebert/ponytail` | Debt ledger of all `shortcut:` comments | MIT |
| `project-manager-backlog` | local, no external source documented | Create, maintain and check tasks with the `backlog` CLI | `unbekannt` |
| `pytest-coverage` | external: `github/awesome-copilot` | Run pytest with coverage and close gaps up to 100 % | MIT |
| `systematic-debugging` | external: `obra/superpowers` | Systematic approach to bugs, test failures and unexpected behavior | MIT |
| `vitest` | external: `antfu/skills` | Vitest: configuration, mocking, coverage, filters, fixtures | MIT |
| `writing-plans` | external: `obra/superpowers` | Create a multi-step plan from a specification or requirements | MIT |

## Notes

- After installation, check that the skills are under `.agents/skills/`.
- The installed state is pinned in `skills-lock.json`.
- `.agents/` is excluded from the project linters (vendored third-party
  skills).
- Subject new skills to a security review before use
  (see `AGENTS.md`, sections 2 and 3).
- `omoslim-free-model-config` maintains the model configuration of the
  respective machine. It only makes sense for projects that run
  oh-my-opencode-slim with a free preset; a project without this setup can
  remove it. The local adaptation is in `SKILL.md` under "Lokale Anpassung
  in diesem Projekt".
- Every installed skill is listed with source and version in
  `skills-lock.json`.

## Governance

- Check the source: security audit, reputation, no network or credential
  access in the skill.
- Every installed skill is listed with source and version in `skills-lock.json`.
- No substitution by a similarly named skill. If the matching skill is
  missing, it is requested and the task moves to `Blocked`.
- Remove unused skills — the same logic as for dead documentation.
- Skills may not bypass gates, hooks or write authority.
- Installation is a new dependency: document and check it.

## Installing skills

Skills are **always installed project-locally**, never globally. A globally
installed skill is not part of the project, not pinned and not present on any
other machine.

```bash
cd <project-root>
npx skills add <owner>/<repo>@<skill> -p -y
```

- `-p` forces the project-local installation. `-g` is not allowed.
- `-y` skips the confirmation. `--bypass-audit` is **not** allowed; the
  CLI's security check is part of the review.
- The skill lands in `.agents/skills/<name>/` and gets an entry in
  `skills-lock.json`.

### Check after every installation

`npx skills add` synchronizes the lockfile with the CLI's view and may
remove skills it does not know. One observed case: two existing skills were
deleted in the main checkout while the installation ran in a worktree.

Therefore, after **every** installation:

```bash
cd <main-checkout>
git status --short
```

If the main checkout is not clean, the installation is not finished. The
state is checked and either restored or committed as its own change — never
silently accepted.

### Completing the lockfile

The CLI default does not carry all fields that the template keeps. After
installation, add:

- `license` — from the LICENSE file in the pinned commit
- `skillPathScope` — `upstream` for external, `project` for own skills
- the LICENSE file in the skill directory, as with the existing skills

If a license is missing and cannot be determined, `unbekannt` is in the
lockfile. Nothing is invented.
