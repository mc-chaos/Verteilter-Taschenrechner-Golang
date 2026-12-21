# Test concept

[README](../README.md) → [docs/index.md](index.md) → **testing.md**

## 1. Purpose and scope

This document bindingly defines how tests are selected, designed and evidenced
before a merge. It complements the [documentation index](index.md) and the
[principles](principles.md), in particular the principle "spec before code".

The test levels are means of reducing risk, not a mandatory list for every
project. If a level is missing, the project decision must justify why it does
not fit the risk and scope of the system.

## 2. Test levels

### Unit tests

- **Check:** A small unit in isolation, for example a function or component
  logic, including its relevant edge cases.
- **Explicitly do not check:** Interaction with real external systems or the
  complete user-relevant flow.
- **Useful:** For deterministic logic, validations, calculations and error
  handling. They provide fast, targeted feedback.

### Integration tests

- **Check:** The interaction of several components or a concrete boundary to an
  external system based on the agreed contract.
- **Explicitly do not check:** All flows and environments of the overall system
  or all user-side interactions.
- **Useful:** When errors at interfaces, in configuration or in interaction are
  likely. External dependencies can be checked with controlled test instances
  or suitable test doubles.

### End-to-end tests

- **Check:** A user-relevant flow through the essential components via the
  intended interfaces.
- **Explicitly do not check:** Every internal branch or all error combinations
  in detail.
- **Useful:** For critical flows whose success depends on several components
  working together. The selection should remain limited to a few meaningful
  flows.

Not every project needs all three levels. A missing level and the reason for it
are documented in the project-specific test convention or a traceable
architecture decision.

## 3. Selecting the test level

Choose the smallest level that reliably checks the risk of the change:

- **Pure logic:** Unit test; integration test only if the contract or the
  interaction is affected.
- **Boundary to an external system:** Integration test for the contract and
  relevant error cases. Unit tests can complement the internal decision logic.
- **User-relevant flow:** End-to-end test for the critical path; additional
  tests check individual rules more specifically.

New non-trivial logic needs at least one test that fails without the
corresponding change. The test must check the expected behavior, not mirror the
concrete implementation.

## 4. The red test

A **red test** is a reproducible test that is run before the implementation and
fails because of the still missing or faulty behavior. It proves that the
requirement is actually checked.

Before the implementation, the executed command and the meaningful output are
recorded:

```text
Command: go test ./internal/<paket> -run <Testname>
Expected state: failed
Output: --- FAIL: TestEvaluate (0.00s)
```

The red test must exist before the implementation; it must not be adapted
afterwards to behavior that is already built. The evidence belongs to the gate
evidence in
[Project start, Section 6](project-start.md#6-task-completion-and-evidence).

### Red test for newly created packages

Section 4 requires a test that exists **before** the implementation and fails
without it. That presupposes a codebase against which the test can run. For a
Go package that does not yet exist on the base, the condition cannot be met in
this form: there can be no test there that compiles against the base.

For a newly created package, the equivalent evidence therefore applies:

1. The tests are written and run **first**. The run fails, usually at compile
   time, because the library is still missing.
2. Command, exit code and the concrete compiler output are recorded.
3. The evidence is stored under version control, not under `tmp/`.

Reconstructing it afterwards — copying the suite onto the base and running it —
confirms that the suite does not compile against the base. It does **not**
replace the statement "the test existed before the implementation"; that can
only be shown by the sequence, not by an artifact.

A reviewer should not derive a defect from this if the library is demonstrably
missing on the base. Otherwise the defect would be a demand that no subagent
can fulfill.

## 5. Test location and naming convention

Project-specific convention:

- **Location:** Go unit and integration tests as `*_test.go` next to the code
  (`internal/<pkg>/`); Robot acceptance tests under `tests/acceptance/`; hook
  tests under `tests/unit/`.
- **File name:** `<name>_test.go` (Go), `<suite>.robot` (Robot Framework).
- **Deviations or additional rules:** none.

## 6. Tools and commands

The project documents the concretely chosen tools and commands:

- **Test framework:** Go `testing`; Robot Framework with Browser Library
  (Playwright) for acceptance tests.
- **Assertion library:** the Go standard library `testing` (table-driven
  tests); Robot Framework built-in assertions.
- **Runner command:** `go test ./...`; acceptance: `scripts/acceptance.sh`
  or `uv run --project config/robot robot -d .tmp/robot tests/acceptance`.
- **Command for hook or CI:** `go vet ./...`,
  `go test ./... -race -count=1` and
  `golangci-lint run -c config/golangci.yml ./...` in
  `.github/workflows/ci.yml`.

The gate configuration must execute the same documented check. Tool and
command names are project-specific; this concept does not prescribe a
language, runtime or implementation.

## 7. Test data and mocking

- Test data is deterministic, traceable and limited to the test case.
- Real secrets, credentials and personal data belong neither in test files nor
  in test output. Use only suitable placeholders or synthetic data.
- Mocks and other test doubles are used at system boundaries, not arbitrarily
  for internal collaboration. This keeps tests meaningful without
  unnecessarily fixing implementation details.
- Tests must control their required data and preconditions themselves; they
  must not silently depend on a random local state.

## 8. Coverage

Project specification: **no minimum threshold is defined yet**. A threshold
requires a documented decision; until then, coverage gaps are handled as
findings with a documented decision (see below).

Falling below it requires a documented decision with justification and scope.
Coverage is an indication of checked code, not proof that the checked
expectations are professionally correct. According to the
[principles](principles.md#gate-manipulation), coverage exceptions without a
documented decision already count as a rule violation.

## 9. Tests in the gate and evidence

Before a merge, the tests relevant to the change must run successfully. The
project defines which unit, integration and end-to-end tests are mandatory in
the hook or in CI; an omitted level is justified according to Section 2.

At minimum, the following is recorded for the gate evidence:

- the command actually executed,
- the exit code,
- the meaningful log output or a permanent reference to it,
- the revision on which the run was executed.

The evidence must belong to the checked revision of the change. An earlier run
or a result from another revision does not replace it.

### Bind evidence to an invariant, not to a revision

Evidence that names the current HEAD becomes stale with every commit that only
adds votes, evidence or documentation. The evidence then becomes the reason for
another gate round, even though nothing about the checked code has changed.

Evidence therefore names:

- the revision that last changed the checked files,
- the command that proves they are unchanged, including its output,
- the rule that it must be regenerated as soon as one of the checked files
  changes.

A reviewing agent that names a revision instead of an invariant delivers
evidence that becomes invalid with the next commit. That is a finding.

### Evidence must be versioned

A log that exists only under `tmp/`, `/tmp` or another ignored directory is
**not** a permanent reference. The reviewer cannot cite it, and after a clone
it no longer exists. Evidence therefore belongs in the repository under
version control, at `docs/nachweise/<task-id>.md`. The vote itself is a comment
in the backlog task.

Evidence that names a revision becomes stale with every further commit. It is
better to bind it to an invariant: name the revision that last changed the
checked files, the command that proves they are unchanged, and the rule that
the evidence must be regenerated as soon as one of the checked files changes.

```text
Letzte Aenderung der geprueften Dateien: <revision>
Befehl: git diff --name-only <revision>..HEAD -- <gepruefte Pfade>
Ausgabe: (leer)
Regel: Aendert ein Commit eine der geprueften Dateien, ist dieser
        Nachweis neu zu erzeugen.
```

Content in code blocks must also be indented evenly. The normalization script
deliberately leaves code blocks untouched because shifting them by one space
would destroy ASCII diagrams.

The general gate evidence is described in
[Project start](project-start.md#6-task-completion-and-evidence).

The project-wide acceptance with its run and evidence criteria is in the
[acceptance catalog](abnahme.md).
