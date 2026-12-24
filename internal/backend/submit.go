package backend

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
)

// submitError reports why a calculation could not be accepted. The code tells
// the transport layer (SOAP fault or gRPC status) how to classify the failure.
type submitError struct {
	code   submitCode
	detail string
}

// Error implements error.
func (e *submitError) Error() string { return e.detail }

// submitCode classifies a failed submission.
type submitCode int

const (
	codeInvalid    submitCode = iota
	codeOverloaded            //
	codeCancelled             //
	codeInternal              //
)

// submitCalculation validates, persists and queues one calculation, reusing the
// exact logic the SOAP endpoint relies on. On success it returns the persisted
// row; on failure it returns a *submitError.
func submitCalculation(ctx context.Context, deps Deps, operator, left, right, ownerSub, ownerName string) (Calculation, error) {
	if err := deps.Limiter.acquire(ctx); err != nil {
		if errors.Is(err, errOverloaded) {
			return Calculation{}, &submitError{code: codeOverloaded, detail: "OVERLOADED: too many requests"}
		}
		return Calculation{}, &submitError{code: codeCancelled, detail: "request cancelled while waiting for capacity"}
	}
	defer deps.Limiter.release()

	if err := calc.Validate(operator, left, right); err != nil {
		return Calculation{}, &submitError{code: codeInvalid, detail: "invalid calculation: " + err.Error()}
	}

	id, err := newUUID()
	if err != nil {
		return Calculation{}, &submitError{code: codeInternal, detail: "cannot create calculation id"}
	}

	c := Calculation{
		ID:        id,
		Operator:  operator,
		Left:      left,
		Right:     right,
		Result:    "",
		Status:    statusPending,
		CreatedAt: time.Now().UTC(),
		OwnerSub:  ownerSub,
		OwnerName: ownerName,
	}

	if err := deps.Store.Save(ctx, c); err != nil {
		return Calculation{}, &submitError{code: codeInternal, detail: "cannot persist calculation"}
	}

	payload, err := json.Marshal(job{
		CalculationID: c.ID,
		Operator:      c.Operator,
		Left:          c.Left,
		Right:         c.Right,
	})
	if err != nil {
		return Calculation{}, &submitError{code: codeInternal, detail: "cannot encode calculation"}
	}
	if err := deps.Publisher.Publish(ctx, c.ID, payload); err != nil {
		return Calculation{}, &submitError{code: codeInternal, detail: "cannot queue calculation"}
	}

	return c, nil
}
