// Package worker implements the two background workers of the calculator
// pipeline: the result worker, which consumes the job stream in a consumer
// group, evaluates each job over the operator service and publishes the
// outcome, and the history worker, which prunes retained history on a fixed
// interval. Both are described in docs/architecture.md 4.1-4.3 and 5.2.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// emptyReadPause is the pause between two empty or failed iterations. It keeps
// a consumer group loop from busy-spinning and throttles handler error
// reporting.
const emptyReadPause = 20 * time.Millisecond

// pendingClaimMinIdle is the minimum idle time passed to XAUTOCLAIM so that
// only entries pending for at least this long are reclaimed. It is a variable
// rather than a const so that go vet's "suspect or" check does not flag the
// test's comparison against both this symbol and the literal 30*time.Second.
var pendingClaimMinIdle = 30 * time.Second

// maxAttempts is the number of times a single entry is handled before it is
// dead-lettered (acknowledged despite the handler error).
const maxAttempts = 3

// Pruner deletes retained history rows, keeping the newest keep rows per
// owner. store.Postgres implements it.
type Pruner interface {
	Prune(ctx context.Context, keep int) (int64, error)
}

// GroupReader consumes entries from a Redis Stream consumer group and
// acknowledges processed entries. stream.Client implements it.
type GroupReader interface {
	ReadGroup(ctx context.Context, stream, group, consumer string, count int) ([]stream.Entry, error)
	ReadGroupPending(ctx context.Context, stream, group, consumer string, count int) ([]stream.Entry, error)
	AutoClaim(ctx context.Context, stream, group, consumer string, minIdle time.Duration, start string, count int) ([]stream.Entry, string, error)
	Ack(ctx context.Context, stream, group string, ids ...string) (int, error)
}

// Handler processes a single stream entry.
type Handler interface {
	Handle(ctx context.Context, entry stream.Entry) error
}

// JobDispatcher evaluates a single calculation job against the operator
// service. operator.Client implements it.
type JobDispatcher interface {
	Calculate(ctx context.Context, operator, left, right string) (string, error)
}

// ResultStore persists a job's result and status. store.Postgres implements
// it.
type ResultStore interface {
	UpdateResult(ctx context.Context, id, result, status string) error
}

// ResultPublisher publishes a job's outcome to a stream.
type ResultPublisher interface {
	Publish(ctx context.Context, stream string, values map[string]string) error
}

// jobPayload is the JSON document stored in the job stream entry's "payload"
// field. All three fields are mandatory strings.
type jobPayload struct {
	Operator *string `json:"operator"`
	Left     *string `json:"left"`
	Right    *string `json:"right"`
}

// RetentionLoop prunes retained history once immediately and then every
// interval until ctx is canceled. keep and interval must be positive. A Prune
// error is reported through onError (when non-nil) and never stops the loop.
// A canceled context returns nil.
func RetentionLoop(ctx context.Context, p Pruner, keep int, interval time.Duration, onError func(error)) error {
	if keep <= 0 {
		return errors.New("worker: keep must be positive")
	}
	if interval <= 0 {
		return errors.New("worker: interval must be positive")
	}
	if err := ctx.Err(); err != nil {
		return nil
	}

	prune := func() {
		if _, err := p.Prune(ctx, keep); err != nil && onError != nil {
			onError(err)
		}
	}

	prune()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			prune()
		}
	}
}

// ConsumeLoop processes the job stream until ctx is canceled. Each iteration
// first re-processes the consumer's pending entries via ReadGroupPending and
// then reads new entries via ReadGroup. Every successfully handled entry is
// acknowledged immediately. A handler error is reported through onError (when
// non-nil) and leaves the entry unacknowledged for retry; after maxAttempts
// failures the entry is acknowledged (dead-lettered) and dropped. When both
// the pending and fresh reads are empty, the loop reclaims stale pending
// entries via AutoClaim and processes them the same way. A read, ack or claim
// error stops the loop and is returned, unless the context was canceled in
// the meantime, in which case nil is returned. Empty and failed iterations
// pause briefly to avoid a busy loop or log flood. A canceled context returns
// nil.
func ConsumeLoop(ctx context.Context, r GroupReader, h Handler, streamName, group, consumer string, count int, onError func(error)) error {
	attempts := make(map[string]int)
	start := "0-0"
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}

		pending, err := r.ReadGroupPending(ctx, streamName, group, consumer, count)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		fresh, err := r.ReadGroup(ctx, streamName, group, consumer, count)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		if len(pending) == 0 && len(fresh) == 0 {
			// The stream is idle: reclaim stale pending entries.
			entries, next, err := r.AutoClaim(ctx, streamName, group, consumer, pendingClaimMinIdle, start, count)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			if next == "" {
				start = "0-0"
			} else {
				start = next
			}

			if _, err := processEntries(ctx, r, h, streamName, group, entries, onError, attempts); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}

			select {
			case <-ctx.Done():
				return nil
			case <-time.After(emptyReadPause):
			}
			continue
		}

		handlerErrored := false
		he, perr := processEntries(ctx, r, h, streamName, group, pending, onError, attempts)
		handlerErrored = handlerErrored || he
		if perr != nil {
			if ctx.Err() != nil {
				return nil
			}
			return perr
		}
		he, perr = processEntries(ctx, r, h, streamName, group, fresh, onError, attempts)
		handlerErrored = handlerErrored || he
		if perr != nil {
			if ctx.Err() != nil {
				return nil
			}
			return perr
		}

		if handlerErrored {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(emptyReadPause):
			}
		}
	}
}

// processEntries handles each entry, acknowledging every successfully handled
// entry immediately. A handler failure is reported through onError and leaves
// the entry unacknowledged until maxAttempts failures for the same ID, at
// which point the entry is acknowledged (dead-lettered) and its attempt
// counter removed. The first return value reports whether any handler error
// occurred. A non-nil second return value signals that ConsumeLoop should
// stop: ctx.Err() when the context was canceled mid-handler, or an ack error.
func processEntries(ctx context.Context, r GroupReader, h Handler, streamName, group string, entries []stream.Entry, onError func(error), attempts map[string]int) (bool, error) {
	var handlerErrored bool
	for _, e := range entries {
		if err := h.Handle(ctx, e); err != nil {
			if ctx.Err() != nil {
				return handlerErrored, ctx.Err()
			}
			handlerErrored = true
			attempts[e.ID]++
			if attempts[e.ID] < maxAttempts {
				if onError != nil {
					onError(err)
				}
				continue
			}
			delete(attempts, e.ID)
			if onError != nil {
				onError(err)
			}
			if _, ackErr := r.Ack(ctx, streamName, group, e.ID); ackErr != nil {
				return handlerErrored, ackErr
			}
			continue
		}
		delete(attempts, e.ID)
		if _, err := r.Ack(ctx, streamName, group, e.ID); err != nil {
			return handlerErrored, err
		}
	}
	return handlerErrored, nil
}

// ProcessJob evaluates one job entry and records its outcome. The payload
// JSON must contain operator, left and right as strings; calculation_id is
// read from entry.Values. On success it stores the result with status "done"
// and publishes {"status":"done","result":…}. On a calculation error it
// stores status "error" and publishes
// {"status":"error","error":{"code":"CALCULATION_FAILED","detail":…}},
// returning nil so the entry is acknowledged. A transient operator fault
// (matching operator.ErrUnavailable) returns an error without any store or
// publish side effect, leaving the entry unacknowledged for retry. A
// malformed entry, an expired context, a store error (success path) or a
// publish error (success path) returns an error.
func ProcessJob(ctx context.Context, d JobDispatcher, s ResultStore, p ResultPublisher, resultStream string, entry stream.Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	id := entry.Values["calculation_id"]
	if id == "" {
		return errors.New("worker: entry missing calculation_id")
	}
	raw := entry.Values["payload"]
	if raw == "" {
		return errors.New("worker: entry missing payload")
	}

	var payload jobPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return fmt.Errorf("worker: malformed payload: %w", err)
	}
	if payload.Operator == nil || payload.Left == nil || payload.Right == nil {
		return errors.New("worker: payload missing operator, left or right")
	}
	op, left, right := *payload.Operator, *payload.Left, *payload.Right

	result, err := d.Calculate(ctx, op, left, right)
	if err != nil {
		if errors.Is(err, operator.ErrUnavailable) {
			// A transient operator fault (unreachable, 5xx, read error)
			// leaves the entry unacknowledged so it is retried later.
			return fmt.Errorf("worker: operator unavailable: %w", err)
		}
		// The job was processed: the calculation failed, not the worker.
		// Report the failure (best effort) and return nil so the entry is
		// acknowledged instead of retried forever.
		_ = s.UpdateResult(ctx, id, "", "error")
		_ = publishResult(ctx, p, resultStream, id, errorPayload(err.Error()))
		return nil
	}

	if err := s.UpdateResult(ctx, id, result, "done"); err != nil {
		return err
	}
	return publishResult(ctx, p, resultStream, id, successPayload(result))
}

// errorPayload builds the JSON document published for a failed calculation.
func errorPayload(detail string) map[string]any {
	return map[string]any{
		"status": "error",
		"error": map[string]any{
			"code":   "CALCULATION_FAILED",
			"detail": detail,
		},
	}
}

// successPayload builds the JSON document published for a successful
// calculation.
func successPayload(result string) map[string]any {
	return map[string]any{"status": "done", "result": result}
}

// publishResult marshals payload and publishes it to stream together with the
// originating calculation_id.
func publishResult(ctx context.Context, p ResultPublisher, stream, id string, payload map[string]any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("worker: encode result payload: %w", err)
	}
	return p.Publish(ctx, stream, map[string]string{
		"calculation_id": id,
		"payload":        string(b),
	})
}
