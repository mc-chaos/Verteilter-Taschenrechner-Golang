package calc

import (
	"errors"
	"strings"
	"testing"
)

// exactNinetyNineSquare is (10^50 - 1)^2: 49 nines, one eight, 49 zeros, one one.
var exactNinetyNineSquare = strings.Repeat("9", 49) + "8" + strings.Repeat("0", 49) + "1"

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name    string
		op      string
		left    string
		right   string
		want    string
		wantErr error
	}{
		// valid expressions
		{name: "addition", op: "+", left: "1", right: "2", want: "3"},
		{name: "negative result", op: "-", left: "7", right: "10", want: "-3"},
		{name: "multiplication", op: "*", left: "6", right: "7", want: "42"},
		{name: "division truncates toward zero", op: "/", left: "7", right: "2", want: "3"},
		{name: "division truncates negative dividend", op: "/", left: "-7", right: "2", want: "-3"},
		{name: "division truncates negative divisor", op: "/", left: "7", right: "-2", want: "-3"},
		{name: "division truncates both negative", op: "/", left: "-7", right: "-2", want: "3"},
		{name: "explicit plus sign", op: "+", left: "+5", right: "5", want: "10"},
		{name: "two negative factors", op: "*", left: "-5", right: "-2", want: "10"},
		{name: "zero result is valid", op: "-", left: "5", right: "5", want: "0"},
		{name: "product beyond 64 bit", op: "*", left: strings.Repeat("9", 50), right: strings.Repeat("9", 50), want: exactNinetyNineSquare},
		{name: "hundred digit operand is valid", op: "*", left: strings.Repeat("9", 100), right: "1", want: strings.Repeat("9", 100)},
		{name: "sign does not count as digit", op: "*", left: "-" + strings.Repeat("9", 100), right: "1", want: "-" + strings.Repeat("9", 100)},

		// invalid operands
		{name: "zero left operand", op: "+", left: "0", right: "5", wantErr: ErrInvalidOperand},
		{name: "zero right operand", op: "+", left: "5", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero factors", op: "*", left: "0", right: "0", wantErr: ErrInvalidOperand},
		{name: "zero operand wins over division", op: "/", left: "0", right: "0", wantErr: ErrInvalidOperand},
		{name: "operand too long", op: "+", left: "1" + strings.Repeat("0", 100), right: "1", wantErr: ErrInvalidOperand},
		{name: "empty left operand", op: "+", left: "", right: "5", wantErr: ErrInvalidOperand},
		{name: "empty right operand", op: "+", left: "5", right: "", wantErr: ErrInvalidOperand},
		{name: "lone plus sign", op: "+", left: "+", right: "5", wantErr: ErrInvalidOperand},
		{name: "lone minus sign", op: "+", left: "-", right: "5", wantErr: ErrInvalidOperand},
		{name: "letters", op: "+", left: "abc", right: "1", wantErr: ErrInvalidOperand},
		{name: "decimal operand", op: "+", left: "1.5", right: "1", wantErr: ErrInvalidOperand},

		// operators and division
		{name: "unsupported operator", op: "%", left: "1", right: "2", wantErr: ErrUnsupportedOperator},
		{name: "division by zero", op: "/", left: "1", right: "0", wantErr: ErrDivisionByZero},
		{name: "division by zero nonzero dividend", op: "/", left: "5", right: "0", wantErr: ErrDivisionByZero},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Evaluate(tt.op, tt.left, tt.right)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Evaluate(%q, %q, %q) error = %v, want error matching %v", tt.op, tt.left, tt.right, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Evaluate(%q, %q, %q) unexpected error: %v", tt.op, tt.left, tt.right, err)
			}
			if got != tt.want {
				t.Fatalf("Evaluate(%q, %q, %q) = %q, want %q", tt.op, tt.left, tt.right, got, tt.want)
			}
		})
	}
}
