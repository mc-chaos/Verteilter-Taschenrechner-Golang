// Fuzz test for calc.Evaluate (TASK-34.2, docs/SPECS.md FR-001..FR-008,
// NFR-001). Valid inputs must match the independent math/big reference;
// invalid inputs must be rejected with an error. Sentinel classification
// is asserted only where the specification fixes it unambiguously.
package calc

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

func FuzzEvaluate(f *testing.F) {
	seeds := [][3]string{
		{"+", "2", "3"},
		{"-", "3", "5"},
		{"-", "3", "3"},
		{"*", "6", "7"},
		{"/", "7", "2"},
		{"/", "-7", "2"},
		{"/", "7", "-2"},
		{"/", "-7", "-2"},
		{"/", "-1", "2"},
		{"+", "-2", "-3"},
		{"+", "+7", "+3"},
		{"+", "+" + strings.Repeat("9", 100), "-" + strings.Repeat("1", 100)},
		{"*", strings.Repeat("1234567890", 10), strings.Repeat("9876543210", 10)},
		{"%", "6", "3"},
		{"", "6", "3"},
		{"+", "0", "5"},
		{"+", "5", "0"},
		{"/", "5", "0"},
		{"/", "0", "0"},
		{"/", "5", "-0"},
		{"+", "(1+2)", "3"},
		{"+", "1+2+3", "3"},
		{"+", "1.5", "2"},
		{"+", "1e3", "2"},
		{"+", "one", "two"},
		{"+", "", "1"},
		{"+", " 1", "2"},
		{"+", "-", "3"},
		{"+", strings.Repeat("1", 101), "2"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1], s[2])
	}

	f.Fuzz(func(t *testing.T, operator, left, right string) {
		got, err := Evaluate(operator, left, right)

		leftOK := referenceOperandOK(left)
		rightOK := referenceOperandOK(right)
		opOK := operator == "+" || operator == "-" || operator == "*" || operator == "/"
		var l, r *big.Int
		if leftOK {
			l, _ = new(big.Int).SetString(left, 10)
		}
		if rightOK {
			r, _ = new(big.Int).SetString(right, 10)
		}
		nonZero := leftOK && rightOK && l.Sign() != 0 && r.Sign() != 0

		switch {
		case opOK && nonZero:
			// Fully valid input: exact result from the independent reference.
			if err != nil {
				t.Fatalf("Evaluate(%q, %q, %q) unexpected error: %v", operator, left, right, err)
			}
			want := referenceCompute(operator, l, r).String()
			if got != want {
				t.Fatalf("Evaluate(%q, %q, %q) = %q, want %q", operator, left, right, got, want)
			}
		case !opOK && nonZero:
			// Valid operands, unsupported operator (FR-001).
			if !errors.Is(err, ErrUnsupportedOperator) {
				t.Fatalf("Evaluate(%q, %q, %q) error = %v, want ErrUnsupportedOperator", operator, left, right, err)
			}
		case operator == "/" && leftOK && rightOK && l.Sign() != 0 && r.Sign() == 0:
			// Valid non-zero dividend, zero divisor (FR-005).
			if !errors.Is(err, ErrDivisionByZero) {
				t.Fatalf("Evaluate(%q, %q, %q) error = %v, want ErrDivisionByZero", operator, left, right, err)
			}
		default:
			// Some part of the input is invalid (syntax, length, zero
			// operand or operator): it must be rejected. The spec does not
			// fix the sentinel when several invalid aspects coincide.
			if err == nil {
				t.Fatalf("Evaluate(%q, %q, %q) = %q, want error for invalid input", operator, left, right, got)
			}
		}
	})
}
