# Best Practices for Source-Code Documentation (Code-Level Docs)

[README](../README.md) → [docs/index.md](index.md) → **best-practices-code-dokumentation.md**

Documentation directly at the code — in Go the doc comment (`//`) on packages,
types, functions and methods — serves primarily as an **API reference and
developer guide right in the IDE**. It builds the bridge between the raw source
text and the knowledgeable third party who has to call or maintain a package,
type or function.

Tools such as `go doc` or pkg.go.dev render these comments into reference
pages, but developers mostly read them directly through **hover (gopls)** while
programming. That makes the doc comment part of the interface, not a decoration.

---

## 1. The pointed questions at code level

A function `CalculateDiscount(user, cart)` reveals through its signature only
the types, not the business rules. Code documentation has to answer:

* **"What has to be true beforehand for this to work?"** (preconditions: e.g.
  *"`cart` must not be empty and must contain validated prices."*)
* **"What does this method change behind the scenes?"** (side effects: e.g.
  *"Writes an audit log entry and clears the cache."*)
* **"How do I react to errors?"** (Go returns `error` values instead of
  exceptions: document *when* the returned error is non-nil and *how* the caller
  handles it — `errors.Is` against a sentinel, or `errors.As` on a typed error.)
* **"Is this safe for concurrent use / idempotent / expensive?"** (runtime
  behavior: e.g. *"Issues an external HTTP call — do not call in a loop"* or
  *"Not safe for concurrent use."*)
* **"Why is this strange code here?"** (inline comments for maintenance: e.g.
  *"Workaround for bug #412 in the payment API; can be removed once v2 is
  live."*)

```go
// CalculateDiscount returns the order total after applying the discount rules
// for user. It returns ErrEmptyCart if cart is empty.
//
// Preconditions: cart must contain validated prices.
// Side effects: writes an audit log entry and invalidates the price cache.
// Not safe for concurrent use.
//
//	discounted, err := CalculateDiscount(user, cart)
//	if errors.Is(err, ErrEmptyCart) {
//		return 0, err
//	}
func CalculateDiscount(user User, cart Cart) (int64, error)
```

---

## 2. Best practices for use (public API / interfaces)

For the third party who calls your packages and functions from another
application (black-box view):

* **The contract instead of implementation details:** Describe *what* the
  function guarantees, not *how* it computes it internally. If you switch from
  a slice to a map internally, the documentation must not become stale. The Go
  convention is one doc comment directly above the declaration, starting with
  the name of the declared element.
* **Runnable examples:** Short usage examples in the doc comment (`//` block
  after the description) or as an `Example` function in `example_test.go`.
  `go test ./...` executes examples that carry an `// Output:` comment and
  compares their output, so an example that drifts from the code fails the
  test run. Examples show immediately how a value is constructed and how calls
  chain.
* **Clear limits on parameters and return values:** Document units (seconds
  vs. milliseconds), allowed ranges (e.g. `0.0` to `1.0`) and the behavior for
  `nil` values, the zero value and empty input (is `nil` returned or an error?).
* **Package overviews:** Use the package comment (in `doc.go` or above the
  `package` clause) for a short overview: *"This package computes the results
  of a calculation. Start with `Calculate`."* That is the entry point that
  `go doc <package>` shows first.
* **Error values as part of the contract:** Document exported sentinel errors
  and typed errors where they are declared, and name in the doc comment of the
  returning function which of them can occur and what the caller should do.
* **Deprecation notices with a migration path:** With `// Deprecated:`, do not
  write only "outdated"; always name the replacement, e.g.
  `// Deprecated: use NewClient. Removal after v2.0.0.`

---

## 3. Best practices for maintenance (private functions and inline comments)

For the third party who has to open, understand and change the code
(white-box view):

* **No repetition of the signature:** Avoid comment noise such as
  `// setName sets the name.` above `func (u *User) SetName(name string)`.
  That trains developers to ignore comments. The doc comment adds what the
  signature cannot say.
* **Document invariants:** For complex types or algorithms, state which
  conditions hold at all times (e.g. *"`startIndex` is always less than or
  equal to `endIndex`"*).
* **Explain regular expressions, bit operations and complex SQL:** Anything
  not readable at a glance gets a short comment above it stating the business
  goal of the expression, for a regular expression ideally with an example
  match.
* **Enable doc linters in the pipeline:** `go vet` and `golangci-lint` run in
  CI (`.github/workflows/ci.yml`). The project configuration
  `config/golangci.yml` currently enables `errcheck`, `govet`, `ineffassign`,
  `staticcheck` and `unused`, plus the `gofmt` formatter; documentation
  linters such as `revive` can be added there. Locally the same run is
  `golangci-lint run -c config/golangci.yml ./...`; no hook executes it, so it
  is a manual check before the merge ([Quality](quality.md)). That way every
  new exported identifier is documented and no dead parameter descriptions
  remain.

---

## Comparison: what matters depending on the audience

| Aspect | Focus: use (other application) | Focus: maintenance (code change) |
| :--- | :--- | :--- |
| **Where?** | Exported types, interfaces, functions, packages | Unexported helpers, complex logic blocks |
| **What?** | Preconditions and postconditions, error cases, units, examples | Why an algorithm was chosen, edge cases, workarounds |
| **Taboo** | Revealing internal implementation details | Translating obvious code into prose |
