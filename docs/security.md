# Security

[README](../README.md) → [docs/index.md](index.md) → **security.md**

Security rules for all agents and contributors.
Back-reference: [AGENTS.md](../AGENTS.md)

## 1. Secrets

- **No secrets** (passwords, tokens, API keys, IP addresses) in the repository.
- Sensitive values only in the local configuration file that is listed in
  `.gitignore` — never in Markdown, code or the commit history.
- Use placeholders (for example `{{api-key}}`).

## 2. Commands

- No destructive commands (recursive deletion, global permission changes,
  `sudo` without need) without an explicit request.

## 3. Third-party code and skills

- Put new skills through a security review before use.
- `.agents/` is excluded from the project linters (vendored third-party skills
  are not checked with our configuration).
- For the same reason, the Markdown link check (`pre-commit/050-markdown-links`)
  skips staged files under `.agents/` (vendored skills whose links, for
  example, point to LICENSE files that are not shipped).

## 4. Local LLM configuration

- `.claude/` and `.opencode/` are machine-bound and listed in `.gitignore`.
  They are not versioned so that no LLM-specific paths enter the repository.
- **Exception:** `.opencode/plugins/` and `.opencode/commands/` are portable
  and are versioned. For this, `.gitignore` uses the content pattern
  `.opencode/*` with negations; an ignored directory itself would make the
  exceptions ineffective.
- **Third exception:** `.opencode/omoslim-free-model-config/` is also
  versioned. The skill maintains the free preset of oh-my-opencode-slim and
  reads and writes the model configuration of the respective machine. It
  contains no credentials; a project without this setup removes it. The
  bundled copy lives under `.agents/skills/omoslim-free-model-config/`; the
  path under `.opencode/` is reserved for projects that install the skill
  there.
- Consequence: protection rules in the ignored configuration (for example deny
  rules for environment files or the `block-env` plugin) do not exist
  automatically after a fresh clone.
- Recreate it locally when setting up. The rules themselves belong in this
  file, not only in the local configuration.
- `.agents/` remains the place for portable agent knowledge; `.opencode/plugins/`,
  `.opencode/commands/` and `.opencode/omoslim-free-model-config/` are the
  versioned exceptions under `.opencode/`.

## 5. Reporting channels

How vulnerabilities are reported (privately, not publicly) and what information
a report should contain is described in [SECURITY.md](../SECURITY.md).

## 6. Threat model

The threat model with a STRIDE view per component is in
[threat-model.md](threat-model.md).

## 7. Proxy and client address

- An edge proxy sets `X-Forwarded-For` itself and **overwrites** the header
  instead of passing it through:
  `proxy_set_header X-Forwarded-For $remote_addr;` in every forwarding
  location (API and OTLP). A header supplied by the client is never accepted.
- The frontend obtains the client address only from this header and only if
  the request comes from its own proxy.
- As long as the proxy does not set the header, the client address is not
  trustworthy; evaluating it in the frontend is safe only after the proxy
  change.
- Spoofing tests are mandatory: a header set by the client is ignored.
- The implementation is test-driven (TDD) across nginx configuration,
  frontend and tests.

## 8. Logout CSRF

`GET /auth/logout` remains supported alongside `POST /auth/logout` by the
authentication contract. A cross-site top-level GET navigation can include a
`SameSite=Lax` cookie, so an attacker may cause a user to be logged out. This is
a low-impact logout-CSRF residual risk: the endpoint only ends the
authentication session and does not change calculation or other application
data.
