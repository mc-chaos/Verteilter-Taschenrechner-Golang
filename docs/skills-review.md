# Skill Review

[README](../README.md) → [docs/index.md](index.md) → **skills-review.md**

Review evidence for the agent skills under `.agents/skills/`.
Back references: [AGENTS.md](../AGENTS.md), [Security](security.md)

## 1. Purpose

Every foreign skill under `.agents/skills/` has an entry here. The overview
makes visible which skills are installed, where they come from and whether
they have been reviewed. A skill without an entry is not used.

The source for origin, license and hash is
[skills-lock.json](../skills-lock.json). The table shows the first 12
characters of the `computedHash`; the full hash is in the lock file.

## 2. Rule

- If the hash of a skill changes, a new review is required.
- A skill without an entry is not used.
- The status is honest: without a performed review it stays `ausstehend`,
  even if the skill is already in use.

## 3. Status values

| Status | Meaning |
| --- | --- |
| `ausstehend` | Use allowed, review still open |
| `bestanden` | Reviewed and approved |
| `abgelehnt` | Do not use |

## 4. Review checklist

- **Origin:** source and commit are traceable in `skills-lock.json`.
- **License:** declared and compatible with use in the project.
- **Executable files:** check scripts, hooks and binaries in the skill.
- **Network and secret access:** no unexpected calls, no reading or sending
  of credentials.
- **Write paths:** no writes outside the project root.

## 5. Overview

Status as of 2026-12-28: 90 entries, of which 74 `bestanden`, 16 `ausstehend`
and 0 `abgelehnt`. `Reviewed` names the date of the review performed. The 20
imported template skills reviewed on 2026-12-24 carry a review adopted from
the template register (marked in the Notes column).

| Skill | Source | License | Hash (skills-lock.json) | Status | Reviewed | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `agent-bus` | local | GPL-3.0 | — | bestanden | 2026-12-22 | not in `skills-lock.json`; license confirmed by the human |
| `ai-agent-security` | BagelHole/DevOps-Security-Agent-Skills | MIT | `cedf10fd7226` | bestanden | 2026-12-22 | — |
| `api-design-principles` | wshobson/agents | MIT | `cd8889e86d65` | bestanden | 2026-12-22 | example template binds 0.0.0.0 and CORS *, example code only |
| `architecture-blueprint-generator` | github/awesome-copilot | MIT | `c18a34455f29` | bestanden | 2026-12-24 | review adopted from template register |
| `audit-integrity` | github/awesome-copilot | MIT | `c6592ec70f25` | bestanden | 2026-12-24 | Markdown only; references .github/Security/; review adopted from template register |
| `bash-defensive-patterns` | wshobson/agents | MIT | `ef4e019e1278` | bestanden | 2026-12-22 | — |
| `bash-linux` | local (copy of a global user skill) | MIT | — | bestanden | 2026-12-24 | local copy of a global user skill; MIT license confirmed by the human; documentation examples use /tmp paths, network fetches and process termination |
| `bash-scripting` | local (copy of a global user skill) | MIT | — | bestanden | 2026-12-24 | local copy of a global user skill; MIT license confirmed by the human |
| `bats-testing-patterns` | wshobson/agents | MIT | `352fe7871adc` | bestanden | 2026-12-22 | — |
| `brainstorming` | obra/superpowers | MIT | `a7424777b7f8` | bestanden | 2026-12-22 | locally modified (telemetry off); server binds 127.0.0.1, writes to `/tmp` and `.superpowers/`, branding fetch disabled locally |
| `breakdown-epic-pm` | github/awesome-copilot | MIT | `4dbcfce6d8ff` | bestanden | 2026-12-24 | outputs under docs/ways-of-work/; review adopted from template register |
| `breakdown-feature-prd` | github/awesome-copilot | MIT | `b4193e634ea5` | bestanden | 2026-12-24 | outputs under docs/ways-of-work/; review adopted from template register |
| `breakdown-test` | github/awesome-copilot | MIT | `782a89222dbe` | bestanden | 2026-12-24 | templates under docs/ways-of-work/; review adopted from template register |
| `caveman` | JuliusBrussee/caveman | Apache-2.0 | `b51af74aacda` | bestanden | 2026-12-22 | locally modified |
| `caveman-commit` | JuliusBrussee/caveman | Apache-2.0 | `2c1472fb59ee` | bestanden | 2026-12-22 | locally modified |
| `ci-cd-security` | superagent-ai/skills | MIT | `e867152a9265` | bestanden | 2026-12-22 | license confirmed by the human |
| `code-review-excellence` | wshobson/agents | MIT | `1cc17f0cc82c` | bestanden | 2026-12-22 | — |
| `codeql` | github/awesome-copilot | MIT | `6423300c8b76` | bestanden | 2026-12-24 | documentation mentions the GitHub token environment variable and GitHub download; no secrets; review adopted from template register |
| `container-hardening` | BagelHole/DevOps-Security-Agent-Skills | MIT | `66d7207f8ed9` | bestanden | 2026-12-22 | — |
| `container-scanning` | BagelHole/DevOps-Security-Agent-Skills | MIT | `8be500a1655f` | bestanden | 2026-12-22 | — |
| `create-architectural-decision-record` | github/awesome-copilot | MIT | `39fdd31681a0` | bestanden | 2026-12-24 | creates ADRs under docs/adr/; review adopted from template register |
| `create-implementation-plan` | github/awesome-copilot | MIT | `c84cea419c51` | bestanden | 2026-12-24 | local grep/sed snippets only; review adopted from template register |
| `dependabot` | github/awesome-copilot | MIT | `e7dcdefae426` | bestanden | 2026-12-24 | examples with secret placeholders and registry URLs, no scripts; review adopted from template register |
| `docker-compose` | BagelHole/DevOps-Security-Agent-Skills | MIT | `825190e3b81a` | bestanden | 2026-12-22 | demo password is a placeholder, not a real secret |
| `documentation-writer` | github/awesome-copilot | MIT | `b2de0a266264` | bestanden | 2026-12-22 | locally modified |
| `e2e-testing-patterns` | wshobson/agents | MIT | `4cbd1f546414` | bestanden | 2026-12-22 | — |
| `editorconfig` | github/awesome-copilot | MIT | `e2950e14f775` | bestanden | 2026-12-24 | review adopted from template register |
| `fedora-linux-triage` | github/awesome-copilot | MIT | `96f363d593ab` | bestanden | 2026-12-22 | license confirmed by the human |
| `frontend-craft` | sentimony/skills | MIT | `08b00d4b0b31` | bestanden | 2026-12-22 | — |
| `frontend-design` | anthropics/skills | Apache-2.0 | `83485963700b` | bestanden | 2026-12-22 | — |
| `gh-cli` | logicrw/gh-cli-skill | MIT | `cc2f7d1ec645` | bestanden | 2026-12-22 | locally modified |
| `git-guardrails-claude-code` | mattpocock/skills | MIT | `7aa92e9d469c` | bestanden | 2026-12-22 | can write hooks to `~/.claude/` (user-initiated) |
| `github-actions-hardening` | github/awesome-copilot | MIT | `ce7df8e90622` | bestanden | 2026-12-24 | documentation with deliberately insecure examples, not executed; review adopted from template register |
| `go-documentation` | cxuu/golang-skills | unbekannt | `7314b3d17890` | ausstehend | — | project-specific Go skill; review pending |
| `go-linting` | cxuu/golang-skills | unbekannt | `5b89d0d04147` | ausstehend | — | project-specific Go skill; review pending |
| `go-style-core` | cxuu/golang-skills | unbekannt | `8941ea48f2ab` | ausstehend | — | project-specific Go skill; review pending |
| `golang-benchmark` | samber/cc-skills-golang | unbekannt | `fbe3a79a9459` | ausstehend | — | project-specific Go skill; review pending |
| `golang-code-style` | samber/cc-skills-golang | unbekannt | `8013e3aeeb53` | ausstehend | — | project-specific Go skill; review pending |
| `golang-concurrency` | samber/cc-skills-golang | unbekannt | `c6c1829be72b` | ausstehend | — | project-specific Go skill; review pending |
| `golang-error-handling` | samber/cc-skills-golang | unbekannt | `81f5c3fcd032` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-do` | samber/cc-skills-golang | unbekannt | `8ab675a8f9c0` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-hot` | samber/cc-skills-golang | unbekannt | `78bab956757f` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-lo` | samber/cc-skills-golang | unbekannt | `9797553678fc` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-mo` | samber/cc-skills-golang | unbekannt | `4ab8687ffe52` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-oops` | samber/cc-skills-golang | unbekannt | `d14e8a0165a8` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-ro` | samber/cc-skills-golang | unbekannt | `8b36775ab758` | ausstehend | — | project-specific Go skill; review pending |
| `golang-samber-slog` | samber/cc-skills-golang | unbekannt | `b2c1c4792213` | ausstehend | — | project-specific Go skill; review pending |
| `golang-testing` | samber/cc-skills-golang | unbekannt | `adfaf95d4538` | ausstehend | — | project-specific Go skill; review pending |
| `grilling` | mattpocock/skills | MIT | `d5a97de4772c` | bestanden | 2026-12-22 | license confirmed by the human |
| `javascript-testing-patterns` | wshobson/agents | MIT | `df9a91c014dd` | bestanden | 2026-12-22 | — |
| `judge` | local | project-owned | — | bestanden | 2026-12-22 | project skill, no upstream |
| `k8s-security-policies` | wshobson/agents | MIT | `e53f7f282fa2` | bestanden | 2026-12-22 | — |
| `linux-administration` | BagelHole/DevOps-Security-Agent-Skills | MIT | `d51da00919a7` | bestanden | 2026-12-22 | — |
| `linux-hardening` | BagelHole/DevOps-Security-Agent-Skills | MIT | `1d8e460d2145` | bestanden | 2026-12-22 | `harden-system.sh --apply` writes to `/etc` and `/tmp` (symlink race, mktemp recommended); `audit-system.sh` reads the password file under `/etc` |
| `mcp-server-security` | BagelHole/DevOps-Security-Agent-Skills | MIT | `f69ce1fab34d` | bestanden | 2026-12-22 | — |
| `multi-stage-dockerfile` | github/awesome-copilot | MIT | `c74ad7dbfdc5` | bestanden | 2026-12-22 | license confirmed by the human |
| `omoslim-free-model-config` | yekai1024/omoslim-free-model-config | MIT | — | bestanden | 2026-12-22 | hash not computed, locally adapted; remove checked-in `.pyc` file |
| `opentelemetry` | grafana/skills | Apache-2.0 | `e4302d3369cb` | bestanden | 2026-12-22 | — |
| `playwright-best-practices` | currents-dev/playwright-best-practices-skill | MIT | `111e9d3e9d63` | bestanden | 2026-12-22 | — |
| `podman` | BagelHole/DevOps-Security-Agent-Skills | MIT | `7495b1893fde` | bestanden | 2026-12-22 | — |
| `podman-fedora-rootless` | local | MIT | — | bestanden | 2026-12-22 | project skill, no upstream; license confirmed by the human |
| `ponytail` | DietrichGebert/ponytail | MIT | `56d72677aca0` | bestanden | 2026-12-22 | locally modified |
| `postgresql-code-review` | github/awesome-copilot | MIT | `a847ed08b9b1` | bestanden | 2026-12-22 | — |
| `prd` | github/awesome-copilot | MIT | `424b3e518d54` | bestanden | 2026-12-24 | MIT frontmatter; review adopted from template register |
| `project-manager-backlog` | local | MIT | — | bestanden | 2026-12-22 | project skill, no upstream; not in `skills-lock.json`; license confirmed by the human |
| `repo-standardizer` | github/awesome-copilot | MIT | `617dc57f3522` | bestanden | 2026-12-24 | documentation instructs gh calls and git write commands; templates harmless; review adopted from template register |
| `rf-browser` | manykarim/robotframework-agentskills | Apache-2.0 | `753d41ee82f6` | bestanden | 2026-12-22 | — |
| `rf-language` | manykarim/robotframework-agentskills | Apache-2.0 | `9f82f4c4a6c0` | bestanden | 2026-12-22 | — |
| `rf-platynui` | manykarim/robotframework-agentskills | Apache-2.0 | `d8cd120e41aa` | ausstehend | — | project-specific Robot Framework desktop skill; review pending |
| `rf-python-library` | manykarim/robotframework-agentskills | Apache-2.0 | `726ea07a2889` | bestanden | 2026-12-22 | — |
| `rf-requests` | manykarim/robotframework-agentskills | Apache-2.0 | `2e1a71700b72` | bestanden | 2026-12-22 | — |
| `rf-restinstance` | manykarim/robotframework-agentskills | Apache-2.0 | `5d9d5e1b2659` | bestanden | 2026-12-22 | — |
| `rf-setup` | manykarim/robotframework-agentskills | Apache-2.0 | `a9afd3604efc` | bestanden | 2026-12-22 | — |
| `secret-hygiene` | sentimony/skills | MIT | `f0999f70028d` | bestanden | 2026-12-22 | — |
| `secret-scanning` | github/awesome-copilot | MIT | `8dde2bc195cf` | bestanden | 2026-12-24 | documentation mentions force-push and history cleanup (remediation); review adopted from template register |
| `secrets-management` | wshobson/agents | MIT | `29151cb60e64` | bestanden | 2026-12-22 | — |
| `security-review` | github/awesome-copilot | MIT | `17a664332a57` | bestanden | 2026-12-24 | reference Markdown only, no scripts; review adopted from template register |
| `shellcheck-configuration` | wshobson/agents | MIT | `e4a65482cd93` | bestanden | 2026-12-22 | — |
| `sql-code-review` | github/awesome-copilot | MIT | `843182cd2360` | bestanden | 2026-12-22 | — |
| `structured-autonomy-generate` | github/awesome-copilot | MIT | `b087f589e439` | bestanden | 2026-12-24 | outputs under plans/; review adopted from template register |
| `structured-autonomy-implement` | github/awesome-copilot | MIT | `daafe6123fc1` | bestanden | 2026-12-24 | review adopted from template register |
| `structured-autonomy-plan` | github/awesome-copilot | MIT | `914dcf21c0bd` | bestanden | 2026-12-24 | plans and stores under plans/; review adopted from template register |
| `systematic-debugging` | obra/superpowers | MIT | `79ff05831753` | bestanden | 2026-12-22 | locally modified |
| `tdd` | mattpocock/skills | MIT | `e3e0f78ff1c2` | bestanden | 2026-12-22 | — |
| `test-gap-audit` | github/awesome-copilot | MIT | `e8bd97ba89af` | bestanden | 2026-12-24 | script coverage_map.py (stdlib+git, read-only); MIT frontmatter; review adopted from template register |
| `threat-model-analyst` | github/awesome-copilot | MIT | `bb880dee7f90` | bestanden | 2026-12-24 | Markdown references only with documentation URLs; review adopted from template register |
| `verification-planning` | local (copy from oh-my-opencode-slim, src/skills/verification-planning) | MIT | — | bestanden | 2026-12-24 | local copy from oh-my-opencode-slim (MIT package), no lock entry |
| `web-design-reviewer` | github/awesome-copilot | MIT | `73ae10d78050` | bestanden | 2026-12-22 | — |
| `webapp-testing` | anthropics/skills | Apache-2.0 | `48cd9a742a59` | bestanden | 2026-12-22 | example scripts write outside the project root; `with_server.py` executes passed commands |
| `writing-plans` | obra/superpowers | MIT | `ef082ddb5354` | bestanden | 2026-12-22 | locally modified |

## 6. Maintenance

- A new skill is first recorded in `skills-lock.json` and then entered here
  with status `ausstehend`.
- After a review, status, date and the result are added in the `Notes`
  column; details belong in `docs/nachweise/`.
- If a hash changes, the status is reset to `ausstehend`.
- `scripts/skills-review-check.sh` compares the overview with
  `skills-lock.json`: it reports missing entries, mismatched hashes and
  skills with status `abgelehnt`. On a hash mismatch a new review is
  required (section 2).

Back to the [Index](index.md).
