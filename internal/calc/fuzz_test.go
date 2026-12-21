package calc

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

// isSentinel reports whether err matches one of the documented sentinel errors.
func isSentinel(err error) bool {
	return errors.Is(err, ErrInvalidOperand) ||
		errors.Is(err, ErrDivisionByZero) ||
		errors.Is(err, ErrUnsupportedOperator)
}

// validOperand reports whether s would be accepted by parseOperand: non-empty,
// at most maxDigits digits (sign excluded), and a nonzero value.
func validOperand(s string) bool {
	digits := s
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		digits = s[1:]
	}
	if digits == "" || len(digits) > maxDigits {
		return false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	v, ok := new(big.Int).SetString(s, 10)
	return ok && v.Sign() != 0
}

// mustInt parses a valid operand; the caller has checked validOperand first.
func mustInt(t *testing.T, s string) *big.Int {
	t.Helper()
	v, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("valid operand %q does not parse", s)
	}
	return v
}

func FuzzEvaluate(f *testing.F) {
	nines := func(n int) string { return strings.Repeat("9", n) }

	// op, left, right combinations; the target concatenates them.
	seeds := [][3]string{
		{"+", "1", "2"},
		{"-", "7", "10"},
		{"*", "6", "7"},
		{"/", "7", "2"},
		{"+", nines(100), "1"}, // exactly 100 digits
		{"*", nines(101), "1"}, // 101 digits: too long
		{"+", "-" + nines(100), "1"},
		{"+", "0", "5"},        // zero operand
		{"+", "0005", "5"},     // leading zeros
		{"+", "+", "5"},        // lone plus
		{"+", "-", "5"},        // lone minus
		{"+", "", "5"},         // empty
		{"+", nines(200), "1"}, // very long
		{"/", "1", "0"},        // division by zero
		{"%", "1", "2"},        // unsupported operator
		{"*", strings.Repeat("9", 50), strings.Repeat("9", 50)},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1], s[2])
	}

	f.Fuzz(func(t *testing.T, op, left, right string) {
		out, err := Evaluate(op, left, right)

		if err != nil {
			if !isSentinel(err) {
				t.Fatalf("Evaluate(%q,%q,%q) error %v is not a sentinel", op, left, right, err)
			}
			return
		}

		// Success: canonical result and valid operands.
		got, ok := new(big.Int).SetString(out, 10)
		if !ok || got.String() != out {
			t.Fatalf("Evaluate(%q,%q,%q) = %q is not canonical", op, left, right, out)
		}

		var a, b *big.Int
		switch op {
		case "/":
			// Dividend must be a valid operand, divisor merely nonzero.
			if !validOperand(left) {
				t.Fatalf("division succeeded with invalid dividend %q", left)
			}
			r, ok := new(big.Int).SetString(right, 10)
			if !ok || r.Sign() == 0 {
				t.Fatalf("division succeeded with invalid divisor %q", right)
			}
			a, b = mustInt(t, left), r
		default:
			if !validOperand(left) || !validOperand(right) {
				t.Fatalf("Evaluate(%q,%q,%q) succeeded with invalid operands", op, left, right)
			}
			a, b = mustInt(t, left), mustInt(t, right)
		}

		if op == "+" {
			swapped, err := Evaluate("+", right, left)
			if err != nil || swapped != out {
				t.Fatalf("addition not commutative: %q vs %q (err %v)", out, swapped, err)
			}
		}
		if op == "-" {
			swapped, err := Evaluate("-", right, left)
			if err != nil {
				t.Fatalf("Evaluate(\"-\",%q,%q) failed: %v", right, left, err)
			}
			sw, ok := new(big.Int).SetString(swapped, 10)
			if !ok {
				t.Fatalf("swap result %q does not parse", swapped)
			}
			if got.Cmp(new(big.Int).Neg(sw)) != 0 {
				t.Fatalf("subtraction not antisymmetric: %q vs -(%q)", out, swapped)
			}
		}

		_ = a
		_ = b
	})
}

func FuzzDivisionTruncatesTowardZero(f *testing.F) {
	seeds := [][2]string{
		{"7", "2"},
		{"-7", "2"},
		{"7", "-2"},
		{"-7", "-2"},
		{"1", "100"},
		{strings.Repeat("9", 100), "3"},
		{strings.Repeat("9", 100), strings.Repeat("9", 99)},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}

	f.Fuzz(func(t *testing.T, left, right string) {
		if !validOperand(left) || !validOperand(right) {
			return
		}
		a := mustInt(t, left)
		b := mustInt(t, right)

		out, err := Evaluate("/", left, right)
		if err != nil {
			t.Fatalf("Evaluate(\"/\",%q,%q) failed for valid operands: %v", left, right, err)
		}
		q, ok := new(big.Int).SetString(out, 10)
		if !ok {
			t.Fatalf("quotient %q does not parse", out)
		}

		// |q*b| <= |a| and |a - q*b| < |b|
		qb := new(big.Int).Mul(q, b)
		if new(big.Int).Abs(qb).Cmp(new(big.Int).Abs(a)) > 0 {
			t.Fatalf("|q*b| > |a| for %q/%q: q=%q", left, right, out)
		}
		rem := new(big.Int).Sub(a, qb)
		if new(big.Int).Abs(rem).Cmp(new(big.Int).Abs(b)) >= 0 {
			t.Fatalf("|a-q*b| >= |b| for %q/%q: q=%q rem=%s", left, right, out, rem)
		}
	})
}
