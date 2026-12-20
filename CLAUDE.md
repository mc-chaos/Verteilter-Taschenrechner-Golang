# CLAUDE.md

This project is governed by a central instruction file:
**[AGENTS.md](AGENTS.md)**.

Please read `AGENTS.md` first and follow all rules defined there. Especially
important:

- Every piece of work in its own feature branch; merge exclusively via a
  pull request to `main`.
- Direct pushes to `main` are not allowed (additionally blocked by the
  `pre-push` hook).
- Place agents and agent skills only under `.agents/` (see `AGENTS.md`,
  section 3).
- LLM-specific configuration (`.claude/`, `.opencode/`) stays local and is
  listed in `.gitignore`.

`AGENTS.md` is the **Single Source of Truth**. This file is deliberately a
lean entry point for Claude and does not duplicate any rules.
