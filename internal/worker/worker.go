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

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// emptyReadPause is the pause between two empty ReadGroup batches. It keeps a
// consumer group loop from busy-spinning when the stream is temporarily idle.
const emptyReadPause = 20 * time.Millisecond

// Pruner deletes retained history rows, keeping the newest keep rows per
// owner. store.Postgres implements it.
type Pruner interface {
	Prune(ctx context.Context, keep int) (int64, error)
}

// GroupReader consumes entries from a Redis Stream consumer group and
// acknowledges processed entries. stream.Client implements it.
type GroupReader interface {
	ReadGroup(ctx context.Context, stream, group, consumer string, count int) ([]stream.Entry, error)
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

// ConsumeLoop reads entries from streamName as consumer in the consumer group
// group, handles each entry and acknowledges the successfully handled IDs. A
// handler error stops the loop with that error and leaves the failed entry
// unacknowledged. Errors from ReadGroup are returned unless the context was
// canceled. A canceled context returns nil.
func ConsumeLoop(ctx context.Context, r GroupReader, h Handler, streamName, group, consumer string, count int) error {
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		entries, err := r.ReadGroup(ctx, streamName, group, consumer, count)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if len(entries) == 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(emptyReadPause):
			}
			continue
		}

		ids := make([]string, 0, len(entries))
		for _, e := range entries {
			if err := h.Handle(ctx, e); err != nil {
				return err
			}
			ids = append(ids, e.ID)
		}
		if _, err := r.Ack(ctx, streamName, group, ids...); err != nil {
			return err
		}
	}
}

// ProcessJob evaluates one job entry and records its outcome. The payload
// JSON must contain operator, left and right as strings; calculation_id is
// read from entry.Values. On success it stores the result with status "done"
// and publishes {"status":"done","result":…}. On a calculation error it
// stores status "error" and publishes
// {"status":"error","error":{"code":"CALCULATION_FAILED","detail":…}},
// returning nil so the entry is acknowledged. A malformed entry, an expired
// context, a store error (success path) or a publish error (success path)
// returns an error.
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
	operator, left, right := *payload.Operator, *payload.Left, *payload.Right

	result, err := d.Calculate(ctx, operator, left, right)
	if err != nil {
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
