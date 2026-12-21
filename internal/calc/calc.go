// Package calc is the arithmetic core of the distributed calculator. It
// evaluates the four basic integer operations (+, -, *, /) on decimal string
// operands and returns the canonical decimal result.
//
// Operands are optionally signed decimal integers with at most 100 digits
// (sign excluded). The value zero is not a valid operand; the only exception
// is the divisor of a division, where zero reports ErrDivisionByZero instead
// of ErrInvalidOperand.
//
// Division truncates toward zero (the quotient is rounded toward zero, the
// remainder is discarded).
//
// The package reports failures through sentinel errors that callers match
// with errors.Is: ErrInvalidOperand, ErrDivisionByZero and
// ErrUnsupportedOperator.
package calc

import (
	"errors"
	"math/big"
)

// Sentinel errors returned by Evaluate. They are wrapped nowhere, so callers
// compare them directly or with errors.Is.
var (
	// ErrInvalidOperand reports an operand that is empty, longer than 100
	// digits, not a decimal integer, or the value zero where zero is not
	// allowed.
	ErrInvalidOperand = errors.New("invalid operand")
	// ErrDivisionByZero reports a division whose divisor is zero.
	ErrDivisionByZero = errors.New("division by zero")
	// ErrUnsupportedOperator reports an operator other than +, -, * or /.
	ErrUnsupportedOperator = errors.New("unsupported operator")
)

// maxDigits is the maximal number of digits of an operand, sign excluded.
const maxDigits = 100

// Evaluate applies operator to the integer operands left and right and returns
// the canonical decimal result.
//
// operator is one of "+", "-", "*" or "/". left and right are optionally
// signed decimal integers with at most 100 digits; leading "+" is accepted.
// Except as divisor of "/", an operand must not be zero.
//
// It returns the result as a canonical decimal string (no leading zeros or
// plus sign) and a nil error on success. On failure it returns an empty string
// and one of these sentinel errors:
//
//   - ErrInvalidOperand: an operand is empty, too long, not a decimal integer,
//     or zero where zero is not allowed.
//   - ErrDivisionByZero: "/" was requested with a zero divisor.
//   - ErrUnsupportedOperator: operator is not one of +, -, *, /.
//
// For "/" the quotient is truncated toward zero, e.g.
//
//	got, err := Evaluate("/", "-7", "2") // got == "-3", err == nil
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

// Validate checks operator and operands with the same rules Evaluate applies,
// without computing a result. It reports the same sentinel errors as Evaluate.
func Validate(operator, left, right string) error {
	switch operator {
	case "+", "-", "*", "/":
	default:
		return ErrUnsupportedOperator
	}
	if _, err := parseOperand(left); err != nil {
		return err
	}
	if operator == "/" {
		r, err := parseInteger(right)
		if err != nil {
			return err
		}
		if r.Sign() == 0 {
			return ErrDivisionByZero
		}
		return nil
	}
	_, err := parseOperand(right)
	return err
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
