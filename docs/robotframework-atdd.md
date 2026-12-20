# Test automation with Robot Framework (ATDD)

[README](../README.md) → [docs/index.md](index.md) → **robotframework-atdd.md**

Small, runnable example for **Acceptance Test Driven Development (ATDD)**
with [Robot Framework](https://github.com/robotframework/robotframework).

The example lives entirely under `examples/atdd-pricing/` and is optional:
a project that does not need acceptance tests with Robot Framework removes
the directory and this entry from the index.

## Idea (ATDD)

1. Formulate the acceptance criterion in business terms.
2. Write the acceptance test as a readable Robot scenario (red first).
3. Build the minimal implementation until the test is green.
4. Refactor, keep the tests green.

## Structure of the example

- `examples/atdd-pricing/pyproject.toml` — its own project configuration with
  `robotframework` as a development dependency
- `examples/atdd-pricing/uv.lock` — the example's own lock file
- `examples/atdd-pricing/src/pricing_demo/pricing.py` — minimal
  demo test object (discount calculation)
- `examples/atdd-pricing/tests/acceptance/*.robot` — business
  acceptance scenarios (Given/When/Then)
- `examples/atdd-pricing/tests/acceptance/resources/*.resource` —
  reusable keywords and variables
- `examples/atdd-pricing/tests/acceptance/lib/*.py` — small
  glue keyword library for the test object
- `examples/atdd-pricing/reports/` — Robot outputs (`log.html`,
  `report.html`, `output.xml`), not versioned

The example has its own `pyproject.toml` and `uv.lock` so that the
template at the root stays dependency-free: the root `pyproject.toml`
is an optional template and gets no Robot dependency.

## Demo test object

Example domain: discount calculation (`berechne_endpreis`).

Acceptance criterion (example): "As a salesperson I want a 10 % discount for
VIP customers so that the final price is correct."
Implemented in `examples/atdd-pricing/tests/acceptance/rabatt.robot`.

## Running

```bash
cd examples/atdd-pricing
uv sync
uv run robot --pythonpath src -d reports tests/acceptance
```

Note: the demo test object lives under `src/` and is not an installed
package. That is why `--pythonpath src` is passed to the Robot run.

## Editor support

Optional: [robotframework-lsp](https://github.com/robocorp/robotframework-lsp)
is the language server for Robot Framework (autocompletion, navigation,
diagnostics). The example does not install it. A project that needs it
obtains it project-locally in the example directory:

```bash
cd examples/atdd-pricing
uv add --dev robotframework-lsp
uv run robotframework_ls
```

Source and invocation are maintained in [tools.md](tools.md); how a language
server is wired into `opencode.jsonc` is described in [lsp.md](lsp.md).

## Adding a new acceptance scenario

1. Create a new scenario in
    `examples/atdd-pricing/tests/acceptance/<feature>.robot`.
2. Add or reuse business keywords in `resources/*.resource`.
3. Extend the glue keyword in `examples/atdd-pricing/tests/acceptance/lib/*.py`
    only when needed.
4. See the test red, then build the minimal implementation in
    `examples/atdd-pricing/src/pricing_demo/`.
