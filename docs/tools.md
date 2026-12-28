# Tools and sources

[README](../README.md) → [docs/index.md](index.md) → **tools.md**

## 1. Purpose and scope

This file lists the sources and binary tools of the project. It is the
maintenance point for everything the project obtains from outside or provides
as a binary: agent skills, language servers, container images and tools invoked
by the hooks.

**Deliberately without version numbers.** It states where something comes from
and how it is obtained project-locally — not which version. Version information
in documentation becomes outdated faster than it can be maintained and leads to
outdated versions being installed. Where a version must be recorded, it belongs
in the project's dependency file (`package.json`, `pyproject.toml`) or in
`skills-lock.json`, which pins commits. The hooks pin their container images in
code; this file also names only the source. The project version is kept in
`VERSION`.

## 2. Sources

| Item | Source | License | Location in the project |
| --- | --- | --- | --- |
| Agent skills | per skill in `skills-lock.json` and [suggested_skills.md](suggested_skills.md) | per source, as `LICENSE` in the skill directory | `.agents/skills/<name>/` |
| Language servers | see Section 3 | per tool | `.tools/` or `node_modules/` |
| `protoc` | [Protocol Buffers](https://github.com/protocolbuffers/protobuf) | per upstream project | `.tools/bin/protoc` |
| `protoc-gen-go` | [Go support for Protocol Buffers](https://github.com/protocolbuffers/protobuf-go) | per upstream project | `.tools/bin/protoc-gen-go` |
| `protoc-gen-go-grpc` | [gRPC-Go](https://github.com/grpc/grpc-go) | per upstream project | `.tools/bin/protoc-gen-go-grpc` |
| Container images of the hooks | `ghcr.io/gitleaks/gitleaks`, `docker.io/lycheeverse/lychee` | per image | loaded when needed, not versioned |

## 3. Binary tools

All tools are obtained project-locally; global installations are not permitted
(see [AGENTS.md](../AGENTS.md), Section 5). The Go toolchain itself (Go 1.27.5)
comes from Fedora dnf; `.tools/bin/` holds the project-local binaries such as
`gopls` and `shfmt`.

| Tool | Purpose | Project-local acquisition | Invocation |
| --- | --- | --- | --- |
| `protoc` | Protocol Buffer compiler | Place the upstream compiler binary at `.tools/bin/protoc` | `.tools/bin/protoc` |
| `protoc-gen-go` | Generates Go protobuf message code | Install the upstream Go module into `.tools/bin` using `GOBIN` | Invoked by `protoc` |
| `protoc-gen-go-grpc` | Generates Go gRPC service stubs | Install the upstream Go module into `.tools/bin` using `GOBIN` | Invoked by `protoc` |
| `pyright` | Language server for Python | `npm install --save-dev pyright` | `npx pyright-langserver --stdio` |
| `python-lsp-server` | Alternative for Python | `uv add --dev python-lsp-server` | `uv run pylsp` |
| `typescript-language-server` | Language server for TypeScript and JavaScript | `npm install --save-dev typescript-language-server typescript` | `npx typescript-language-server --stdio` |
| `gopls` | Language server for Go | Project-local binary v0.25.0 in `.tools/bin/` | `.tools/bin/gopls` |
| `shfmt` | Formatter for shell scripts | Project-local binary v3.15.0 in `.tools/bin/` | `.tools/bin/shfmt` |
| `marksman` | Language server for Markdown | Place the release binary at `.tools/marksman` | `.tools/marksman server` |
| `vscode-json-languageserver` | Language server for JSON | `npm install --save-dev vscode-json-languageserver` | `npx vscode-json-languageserver --stdio` |
| `yaml-language-server` | Language server for YAML | `npm install --save-dev yaml-language-server` | `npx yaml-language-server --stdio` |
| `bash-language-server` | Language server for Bash | `npm install --save-dev bash-language-server` | `npx bash-language-server start` |
| `dockerfile-language-server-nodejs` | Language server for Dockerfiles | `npm install --save-dev dockerfile-language-server-nodejs` | `npx docker-langserver --stdio` |
| `robotframework-lsp` | Language server for Robot Framework | `uv add --dev robotframework-lsp` | `uv run robotframework_ls` |
| `rust-analyzer`, `jdtls`, `clangd` | Language servers without a package manager | Place the binary in `.tools/` | Path in `opencode.jsonc` |
| `gitleaks` | Secret scan in the `pre-commit` hook | locally or as a Podman image | invoked by the hook |
| `lychee` | Markdown link check in the `pre-commit` hook | locally or as a Podman image | invoked by the hook |
| `markdownlint-cli` | Markdown lint in the `pre-commit` hook, notice only | `npm install --save-dev markdownlint-cli` | `node_modules/.bin/markdownlint` |

Regenerate the gRPC contract stubs from the repository root with:

```bash
.tools/bin/protoc \
  --plugin=protoc-gen-go=.tools/bin/protoc-gen-go \
  --plugin=protoc-gen-go-grpc=.tools/bin/protoc-gen-go-grpc \
  -I internal/grpcapi \
  --go_out=internal/grpcapi --go_opt=paths=source_relative \
  --go-grpc_out=internal/grpcapi --go-grpc_opt=paths=source_relative \
  calculator.proto
```

### Marksman

Marksman is a standalone binary; the releases provide ready-made binaries for
Linux, macOS and Windows. After downloading, rename it, make it executable and
place it at `.tools/marksman`. `.tools/` is excluded in `.gitignore`. On macOS,
quarantine blocks the binary; in that case `xattr -d com.apple.quarantine
.tools/marksman` helps.

Marksman needs a project root folder: either a Git repository or a
`.marksman.toml` in the root directory. Without it, the server works in
single-file mode and finds no references across file boundaries.

### robotframework-lsp

The PyPI package is called `robotframework-lsp`, while the command is
`robotframework_ls` — with `ls`, not `lsp`. The server starts over stdio without
a flag; `--tcp`, `--host` and `--port` are intended only for TCP operation.
License: Apache-2.0. The package pulls in `robotframework` as a dependency.

The project description on PyPI notes that the server is primarily maintained
for Robocorp's and Sema4.ai's customers and that support for the latest Robot
Framework versions is not guaranteed. A project therefore checks the start
with a test call before relying on it.

### Known gap in the hook tools

`markdownlint` is resolved project-locally by the hook. `ruff`, `yamllint`,
`typos` and `megalinter`, however, are still invoked via `PATH`: a
project-local installation of these four tools is only recognized by the hook
once it is in `PATH`. The rule from [AGENTS.md](../AGENTS.md) Section 5 is
therefore not yet fulfilled for them; closing the gap is an open task.

They can be obtained project-locally as follows:

| Tool | Project-local acquisition | Invocation |
| --- | --- | --- |
| `ruff` | `uv add --dev ruff` | `uv run ruff` |
| `yamllint` | `uv add --dev yamllint` | `uv run yamllint` |
| `typos` | Place the release binary at `.tools/typos` | `.tools/typos` |
| `megalinter` | `uv add --dev megalinter` | `uv run megalinter run --runtimes auto` |

### `uvx` as the fallback path of two hooks

Two hooks use `uvx` as a fallback path: `commit-msg/010` for
`conventional-pre-commit` and `pre-push/040` for `commitizen`, each with a
pinned version. Both prefer the locally installed tool and fall back to `uvx`
only then. `uvx` runs a tool in an isolated cache environment and does not
create a project dependency: it is therefore not a project-local acquisition,
but it is also not a global installation.

## 4. Maintenance

- Every new tool and every new source gets a line in Section 2 or 3 — without a
  version number.
- If a version is needed, it belongs in the dependency file or in
  `skills-lock.json`, not here.
- If a tool's acquisition changes, the line is adjusted and the invocation in
  `opencode.jsonc` or in the hook is checked.
- Language server configuration is in [lsp.md](lsp.md); this file only covers
  acquisition.

## 5. Relation to other documents

- [lsp.md](lsp.md) — how language servers are configured
- [suggested_skills.md](suggested_skills.md) — agent skills and their sources
- `skills-lock.json` — pinned commits of the skills
- [quality.md](quality.md) — hooks and check tools
