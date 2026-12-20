// Package calc evaluates simple integer arithmetic on string operands.
package calc

import (
	"errors"
	"math/big"
)

// Sentinel errors returned by Evaluate.
var (
	ErrInvalidOperand      = errors.New("invalid operand")
	ErrDivisionByZero      = errors.New("division by zero")
	ErrUnsupportedOperator = errors.New("unsupported operator")
)

// maxDigits is the maximal number of digits of an operand, sign excluded.
const maxDigits = 100

// Evaluate applies operator to the integer operands left and right and returns
// the canonical decimal result. Operands are integers with an optional leading
// sign; the value zero is not a valid operand.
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

	if operator == "/" {
		r, err := parseInteger(right)
		if err != nil {
			return "", err
		}
		if r.Sign() == 0 {
			return "", ErrDivisionByZero
		}
		return new(big.Int).Quo(l, r).String(), nil
	}

	r, err := parseOperand(right)
	if err != nil {
		return "", err
	}

	result := new(big.Int)
	switch operator {
	case "+":
		result.Add(l, r)
	case "-":
		result.Sub(l, r)
	case "*":
		result.Mul(l, r)
	}
	return result.String(), nil
}

// parseOperand parses s and rejects the value zero.
func parseOperand(s string) (*big.Int, error) {
	v, err := parseInteger(s)
	if err != nil {
		return nil, err
	}
	if v.Sign() == 0 {
		return nil, ErrInvalidOperand
	}
	return v, nil
}

// parseInteger parses a signed decimal integer with at most maxDigits digits.
func parseInteger(s string) (*big.Int, error) {
	if s == "" {
		return nil, ErrInvalidOperand
	}
	digits := s
	if s[0] == '+' || s[0] == '-' {
		digits = s[1:]
	}
	if digits == "" || len(digits) > maxDigits {
		return nil, ErrInvalidOperand
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return nil, ErrInvalidOperand
		}
	}
	v, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, ErrInvalidOperand
	}
	return v, nil
}
