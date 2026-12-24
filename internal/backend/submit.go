// Package backend validates, persists and queues calculation requests. The
// gRPC Calculator service is its only transport.
package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
)

// Calculation is one submitted calculation.
type Calculation struct {
	ID        string    `json:"id"`
	Operator  string    `json:"operator"`
	Left      string    `json:"left"`
	Right     string    `json:"right"`
	Result    string    `json:"result"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	OwnerSub  string    `json:"owner_sub"`
	OwnerName string    `json:"owner_name"`
}

// Store persists accepted calculations.
type Store interface {
	Save(ctx context.Context, c Calculation) error
}

// Publisher queues a persisted calculation for the workers.
type Publisher interface {
	Publish(ctx context.Context, id string, payload []byte) error
}

// Deps are the collaborators the service needs.
type Deps struct {
	Store     Store
	Publisher Publisher
	// Limiter bounds concurrency and waiting requests. Nil means
	// DefaultCapacity.
	Limiter *Limiter
}

// statusPending marks a calculation that is accepted but not yet computed.
const statusPending = "pending"

// job is the queued unit of work: the calculation id plus everything a worker
// needs to compute the result.
type job struct {
	CalculationID string `json:"calculation_id"`
	Operator      string `json:"operator"`
	Left          string `json:"left"`
	Right         string `json:"right"`
}

// submitError reports why a calculation could not be accepted. The code tells
// the transport layer how to classify the failure.
type submitError struct {
	code   submitCode
	detail string
}

// Error implements error.
func (e *submitError) Error() string { return e.detail }

// submitCode classifies a failed submission.
type submitCode int

const (
	codeInvalid submitCode = iota
	codeOverloaded
	codeCancelled
	codeInternal
)

// submitCalculation validates, persists and queues one calculation. On success
// it returns the persisted row; on failure it returns a *submitError.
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

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("backend: read random bytes: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
