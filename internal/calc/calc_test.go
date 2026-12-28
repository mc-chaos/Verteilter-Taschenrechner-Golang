// Package calc tests verify the integer arithmetic contract from
// docs/SPECS.md FR-001..FR-008 and NFR-001, fixed by
// docs/adr/ADR-001-integer-arithmetic.md.
//
// Contract under test (implemented by smith, TASK-34.2):
//
//	func Evaluate(operator, left, right string) (string, error)
//
// Sentinel errors: ErrInvalidOperand, ErrDivisionByZero,
// ErrUnsupportedOperator. Results are canonical decimal strings
// (no leading zeros, no '+' prefix, zero as "0").
package calc

import (
	"errors"
	"math/big"
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// Deterministic 100-digit operands (FR-004 boundary).
var (
	big100A = strings.Repeat("1234567890", 10)
	big100B = strings.Repeat("9876543210", 10)
)

// Expected values below are known-good literals computed independently
// (Python integers), not derived from the implementation or math/big.
const (
	wantSumAB  = "11111111101111111110111111111011111111101111111110111111111011111111101111111110111111111011111111100"
	wantProdAB = "12193263113702179522618503273386678859451150739156363359236761164455788599298790108215200135650052123609205801112635258986434993786160646167367779295611949397448712086533622923332237463801111263526900"
	wantDiffBA = "8641975320864197532086419753208641975320864197532086419753208641975320864197532086419753208641975320"
	wantQuotBA = "8"
	wantMax64S = "85070591730234615847396907784232501249"
)

// evalCase is one table row: either an exact expected result (wantErr nil)
// or an expected sentinel error (want empty).
type evalCase struct {
	name    string
	op      string
	left    string
	right   string
	want    string
	wantErr error
}

func runEvalCases(t *testing.T, cases []evalCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Evaluate(tc.op, tc.left, tc.right)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Evaluate(%q, %q, %q) error = %v, want %v",
						tc.op, tc.left, tc.right, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Evaluate(%q, %q, %q) unexpected error: %v",
					tc.op, tc.left, tc.right, err)
			}
			if got != tc.want {
				t.Fatalf("Evaluate(%q, %q, %q) = %q, want %q",
					tc.op, tc.left, tc.right, got, tc.want)
			}
		})
	}
}

// TestEvaluateArithmetic covers FR-001 (all four operators), FR-006
// (truncation toward zero for every sign combination) and FR-007
// (negative and zero results are valid).
func TestEvaluateArithmetic(t *testing.T) {
	runEvalCases(t, []evalCase{
		{name: "add", op: "+", left: "2", right: "3", want: "5"},
		{name: "add_large", op: "+", left: "123", right: "456", want: "579"},
		{name: "sub", op: "-", left: "5", right: "3", want: "2"},
		{name: "negative_result", op: "-", left: "3", right: "5", want: "-2"},
		{name: "zero_result", op: "-", left: "3", right: "3", want: "0"},
		{name: "mul", op: "*", left: "6", right: "7", want: "42"},
		{name: "mul_neg_left", op: "*", left: "-6", right: "7", want: "-42"},
		{name: "mul_both_neg", op: "*", left: "-6", right: "-7", want: "42"},
		{name: "add_both_neg", op: "+", left: "-2", right: "-3", want: "-5"},
		{name: "add_neg_left", op: "+", left: "-2", right: "3", want: "1"},
		{name: "add_neg_right", op: "+", left: "2", right: "-3", want: "-1"},
		{name: "div_exact", op: "/", left: "8", right: "2", want: "4"},
		{name: "div_trunc_pos_pos", op: "/", left: "7", right: "2", want: "3"},
		{name: "div_trunc_neg_pos", op: "/", left: "-7", right: "2", want: "-3"},
		{name: "div_trunc_pos_neg", op: "/", left: "7", right: "-2", want: "-3"},
		{name: "div_trunc_neg_neg", op: "/", left: "-7", right: "-2", want: "3"},
		{name: "div_exact_neg_pos", op: "/", left: "-8", right: "2", want: "-4"},
		{name: "div_exact_pos_neg", op: "/", left: "8", right: "-2", want: "-4"},
		{name: "div_exact_neg_neg", op: "/", left: "-8", right: "-2", want: "4"},
		{name: "div_trunc_big_pos_pos", op: "/", left: "100", right: "3", want: "33"},
		{name: "div_trunc_big_neg_pos", op: "/", left: "-100", right: "3", want: "-33"},
		{name: "div_trunc_big_pos_neg", op: "/", left: "100", right: "-3", want: "-33"},
		{name: "div_trunc_big_neg_neg", op: "/", left: "-100", right: "-3", want: "33"},
		{name: "div_zero_quotient", op: "/", left: "1", right: "2", want: "0"},
		// Discriminates truncation toward zero from floor division:
		// floor(-1/2) would be -1, truncation is 0.
		{name: "div_neg_zero_quotient", op: "/", left: "-1", right: "2", want: "0"},
	})
}

// TestEvaluateExplicitSign covers FR-002: an optional leading '+'/'-' is
// accepted, a lone sign (or doubled sign) is rejected.
func TestEvaluateExplicitSign(t *testing.T) {
	runEvalCases(t, []evalCase{
		{name: "plus_both", op: "+", left: "+7", right: "+3", want: "10"},
		{name: "sub_plus_both", op: "-", left: "+7", right: "+3", want: "4"},
		{name: "mul_plus_minus", op: "*", left: "+7", right: "-3", want: "-21"},
		{name: "div_plus_minus", op: "/", left: "+7", right: "-2", want: "-3"},
		{name: "plus_left_only", op: "+", left: "+7", right: "3", want: "10"},
		{name: "plus_right_only", op: "-", left: "7", right: "+3", want: "4"},
		{name: "lone_plus_left", op: "+", left: "+", right: "3", wantErr: ErrInvalidOperand},
		{name: "lone_minus_left", op: "+", left: "-", right: "3", wantErr: ErrInvalidOperand},
		{name: "lone_plus_right", op: "+", left: "3", right: "+", wantErr: ErrInvalidOperand},
		{name: "lone_minus_right", op: "+", left: "3", right: "-", wantErr: ErrInvalidOperand},
		{name: "double_plus", op: "+", left: "++3", right: "2", wantErr: ErrInvalidOperand},
		{name: "double_minus", op: "+", left: "--3", right: "2", wantErr: ErrInvalidOperand},
		{name: "mixed_signs", op: "+", left: "+-3", right: "2", wantErr: ErrInvalidOperand},
	})
}

// TestEvaluateOperandDigitLimit covers FR-004: at most 100 digits per
// operand excluding the sign; 101 digits are rejected.
func TestEvaluateOperandDigitLimit(t *testing.T) {
	if len(big100A) != 100 || len(big100B) != 100 {
		t.Fatalf("test data broken: len(big100A)=%d len(big100B)=%d, want 100 each",
			len(big100A), len(big100B))
	}
	tooLong := strings.Repeat("9", 101)
	runEvalCases(t, []evalCase{
		{name: "100_digits_accepted", op: "+", left: big100A, right: big100B, want: wantSumAB},
		{name: "100_digits_plus_sign", op: "+", left: "+" + big100A, right: big100B, want: wantSumAB},
		{name: "100_digits_minus_left", op: "+", left: "-" + big100A, right: big100B, want: wantDiffBA},
		{name: "100_digits_minus_right", op: "+", left: big100A, right: "-" + big100B, want: "-" + wantDiffBA},
		{name: "100_digits_sub", op: "-", left: big100B, right: big100A, want: wantDiffBA},
		{name: "100_digits_div", op: "/", left: big100B, right: big100A, want: wantQuotBA},
		{name: "101_digits_left", op: "+", left: tooLong, right: "2", wantErr: ErrInvalidOperand},
		{name: "101_digits_right", op: "+", left: "2", right: tooLong, wantErr: ErrInvalidOperand},
		{name: "101_digits_minus_left", op: "+", left: "-" + strings.Repeat("1", 101), right: "2", wantErr: ErrInvalidOperand},
		{name: "101_digits_plus_right", op: "*", left: "2", right: "+" + tooLong, wantErr: ErrInvalidOperand},
		{name: "101_digits_div", op: "/", left: tooLong, right: "2", wantErr: ErrInvalidOperand},
	})
}

// TestEvaluateArbitraryPrecision covers FR-003: results beyond the 64-bit
// range are exact, including the product of two 100-digit numbers.
func TestEvaluateArbitraryPrecision(t *testing.T) {
	if len(wantProdAB) != 200 {
		t.Fatalf("test data broken: len(wantProdAB)=%d, want 200", len(wantProdAB))
	}
	runEvalCases(t, []evalCase{
		{name: "product_100x100_digits", op: "*", left: big100A, right: big100B, want: wantProdAB},
		{name: "product_100x100_negative", op: "*", left: "-" + big100A, right: big100B, want: "-" + wantProdAB},
		{name: "max_int64_squared", op: "*", left: "9223372036854775807", right: "9223372036854775807", want: wantMax64S},
		{name: "beyond_int64_add", op: "+", left: "9223372036854775807", right: "1", want: "9223372036854775808"},
		{name: "beyond_int64_sub", op: "-", left: "1", right: "9223372036854775808", want: "-9223372036854775807"},
	})
}

// TestEvaluateZeroOperands covers FR-005: 0 is invalid as an operand.
// A zero divisor with a valid non-zero dividend is ErrDivisionByZero;
// a zero left operand is ErrInvalidOperand even for "0/0".
func TestEvaluateZeroOperands(t *testing.T) {
	runEvalCases(t, []evalCase{
		{name: "zero_left_add", op: "+", left: "0", right: "5", wantErr: ErrInvalidOperand},
		{name: "zero_right_add", op: "+", left: "5", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero_left_sub", op: "-", left: "0", right: "5", wantErr: ErrInvalidOperand},
		{name: "zero_right_sub", op: "-", left: "5", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero_both_mul", op: "*", left: "0", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero_right_mul", op: "*", left: "5", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero_left_div", op: "/", left: "0", right: "5", wantErr: ErrInvalidOperand},
		{name: "division_by_zero", op: "/", left: "5", right: "0", wantErr: ErrDivisionByZero},
		{name: "zero_over_zero", op: "/", left: "0", right: "0", wantErr: ErrInvalidOperand},
		{name: "signed_zero_left", op: "+", left: "+0", right: "5", wantErr: ErrInvalidOperand},
		{name: "neg_zero_left", op: "+", left: "-0", right: "5", wantErr: ErrInvalidOperand},
		{name: "neg_zero_right", op: "+", left: "5", right: "-0", wantErr: ErrInvalidOperand},
		{name: "neg_zero_divisor", op: "/", left: "5", right: "-0", wantErr: ErrDivisionByZero},
		{name: "plus_zero_divisor", op: "/", left: "5", right: "+0", wantErr: ErrDivisionByZero},
	})
}

// TestEvaluateInvalidSyntax covers FR-008: parentheses, precedence chains,
// decimals, scientific notation, free text, empty strings and whitespace
// are rejected as operands.
func TestEvaluateInvalidSyntax(t *testing.T) {
	badOperands := []string{
		"(1+2)", "1+2+3", "1.5", "1e3", "1E3", "one", "", " ",
		" 1", "1 ", "1 2", "0x10", "1_000", "3+", "3-", "Infinity",
	}
	var cases []evalCase
	for _, bad := range badOperands {
		cases = append(cases,
			evalCase{name: "left_" + bad, op: "+", left: bad, right: "2", wantErr: ErrInvalidOperand},
			evalCase{name: "right_" + bad, op: "+", left: "3", right: bad, wantErr: ErrInvalidOperand},
		)
	}
	cases = append(cases,
		evalCase{name: "decimal_div", op: "/", left: "1.5", right: "2", wantErr: ErrInvalidOperand},
		evalCase{name: "chain_mul", op: "*", left: "2", right: "1+2+3", wantErr: ErrInvalidOperand},
		evalCase{name: "parens_div", op: "/", left: "(1+2)", right: "3", wantErr: ErrInvalidOperand},
	)
	runEvalCases(t, cases)
}

// TestEvaluateUnsupportedOperator covers FR-001: only + - * / are
// supported; anything else is ErrUnsupportedOperator.
func TestEvaluateUnsupportedOperator(t *testing.T) {
	var cases []evalCase
	for _, op := range []string{"%", "^", "**", "//", "", "x", "add", " ", "++", "==="} {
		cases = append(cases, evalCase{
			name: "op_" + op, op: op, left: "6", right: "3", wantErr: ErrUnsupportedOperator,
		})
	}
	runEvalCases(t, cases)
}

// operandSyntax is the independent reference grammar for one operand:
// optional sign, 1..100 ASCII digits (FR-002, FR-004).
var operandSyntax = regexp.MustCompile(`^[+-]?[0-9]{1,100}$`)

func referenceOperandOK(s string) bool {
	return operandSyntax.MatchString(s)
}

// referenceCompute is the independent math/big reference required by
// NFR-001. big.Int.Quo truncates toward zero (FR-006).
func referenceCompute(operator string, left, right *big.Int) *big.Int {
	switch operator {
	case "+":
		return new(big.Int).Add(left, right)
	case "-":
		return new(big.Int).Sub(left, right)
	case "*":
		return new(big.Int).Mul(left, right)
	case "/":
		return new(big.Int).Quo(left, right)
	default:
		panic("reference: unsupported operator " + operator)
	}
}

// randomOperand builds a signed non-zero operand with 1..100 digits.
// The leading digit is 1..9, so the value is never zero.
func randomOperand(rng *rand.Rand) string {
	digits := 1 + rng.Intn(100)
	var b strings.Builder
	if rng.Intn(2) == 0 {
		b.WriteByte('-')
	}
	b.WriteByte(byte('1' + rng.Intn(9)))
	for i := 1; i < digits; i++ {
		b.WriteByte(byte('0' + rng.Intn(10)))
	}
	return b.String()
}

// TestEvaluatePropertyBigReference covers NFR-001: for deterministic
// random signed non-zero operands up to 100 digits, Evaluate must match
// the independent math/big reference exactly for all four operators.
func TestEvaluatePropertyBigReference(t *testing.T) {
	rng := rand.New(rand.NewSource(20261228))
	operators := []string{"+", "-", "*", "/"}
	for i := 0; i < 500; i++ {
		op := operators[rng.Intn(len(operators))]
		left := randomOperand(rng)
		right := randomOperand(rng)
		l, ok := new(big.Int).SetString(left, 10)
		if !ok {
			t.Fatalf("test data broken: left operand %q not parseable", left)
		}
		r, ok := new(big.Int).SetString(right, 10)
		if !ok {
			t.Fatalf("test data broken: right operand %q not parseable", right)
		}
		want := referenceCompute(op, l, r).String()
		got, err := Evaluate(op, left, right)
		if err != nil {
			t.Fatalf("case %d: Evaluate(%q, %q, %q) unexpected error: %v", i, op, left, right, err)
		}
		if got != want {
			t.Fatalf("case %d: Evaluate(%q, %q, %q) = %q, want %q", i, op, left, right, got, want)
		}
	}
}
