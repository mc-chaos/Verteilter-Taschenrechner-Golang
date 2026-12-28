// Package calc implements integer arithmetic on arbitrarily large operands.
//
// Evaluate performs one of the four basic operations (+ - * /) on two
// signed decimal operands using math/big and returns the result as a
// canonical decimal string (no leading zeros, no '+' prefix, zero as "0").
package calc

import (
	"errors"
	"math/big"
)

// Sentinel errors returned by Evaluate. They are matchable with errors.Is.
var (
	// ErrInvalidOperand reports an operand that is empty, syntactically
	// invalid, exceeds 100 digits or is zero.
	ErrInvalidOperand = errors.New("calc: invalid operand")

	// ErrDivisionByZero reports a division whose divisor is zero while the
	// dividend is a valid non-zero operand.
	ErrDivisionByZero = errors.New("calc: division by zero")

	// ErrUnsupportedOperator reports an operator other than +, -, * or /.
	ErrUnsupportedOperator = errors.New("calc: unsupported operator")
)

// maxDigits is the maximum number of digits an operand may contain,
// excluding an optional leading sign (FR-004).
const maxDigits = 100

// Evaluate applies operator to the two signed decimal operands left and
// right and returns the canonical decimal result. Only the operators +, -,
// * and / are supported; division truncates toward zero.
func Evaluate(operator, left, right string) (string, error) {
	switch operator {
	case "+", "-", "*", "/":
	default:
		return "", ErrUnsupportedOperator
	}

	l, err := parseOperand(left)
	if err != nil {
		return "", err
	}
	r, err := parseOperand(right)
	if err != nil {
		return "", err
	}

	if l.Sign() == 0 {
		return "", ErrInvalidOperand
	}
	if r.Sign() == 0 {
		if operator == "/" {
			return "", ErrDivisionByZero
		}
		return "", ErrInvalidOperand
	}

	result := new(big.Int)
	switch operator {
	case "+":
		result.Add(l, r)
	case "-":
		result.Sub(l, r)
	case "*":
		result.Mul(l, r)
	case "/":
		result.Quo(l, r)
	}
	return result.String(), nil
}

// parseOperand validates s as an optional sign followed by 1..maxDigits
// ASCII digits and returns its big.Int value, or ErrInvalidOperand.
func parseOperand(s string) (*big.Int, error) {
	if !validOperand(s) {
		return nil, ErrInvalidOperand
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, ErrInvalidOperand
	}
	return n, nil
}

// validOperand reports whether s is an optional sign followed by 1..maxDigits
// ASCII digits.
func validOperand(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i = 1
		if len(s) == 1 {
			return false
		}
	}
	if len(s)-i == 0 || len(s)-i > maxDigits {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
