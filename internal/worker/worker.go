// Package worker runs the background loops shared by the stream and history
// workers: consuming stream entries and pruning stored history.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

const (
	// readCount bounds one XREAD batch.
	readCount = 100
	// idlePause keeps an empty read from spinning the consume loop.
	idlePause = 100 * time.Millisecond
)

// Pruner removes history beyond the newest keep rows.
type Pruner interface {
	Prune(ctx context.Context, keep int) (int64, error)
}

// Reader fetches stream entries newer than lastID.
type Reader interface {
	Read(ctx context.Context, streamName, lastID string, count int) ([]stream.Entry, error)
}

// RetentionLoop prunes repeatedly with keep until ctx is canceled. A prune
// error is reported through onError (when non-nil) and does not stop the loop.
// Cancellation returns nil.
func RetentionLoop(ctx context.Context, p Pruner, keep int, interval time.Duration, onError func(error)) error {
	if keep <= 0 {
		return fmt.Errorf("worker: retention keep must be positive, got %d", keep)
	}
	if interval <= 0 {
		return fmt.Errorf("worker: retention interval must be positive, got %s", interval)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if _, err := p.Prune(ctx, keep); err != nil && onError != nil {
			onError(err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// ConsumeLoop reads streamName from the beginning and hands every entry to fn
// in order, tracking the last processed ID. It returns the first handler error.
// Cancellation returns nil; an empty read pauses briefly instead of spinning.
func ConsumeLoop(ctx context.Context, r Reader, streamName string, fn func(stream.Entry) error) error {
	lastID := ""
	for {
		if ctx.Err() != nil {
			return nil
		}

		entries, err := r.Read(ctx, streamName, lastID, readCount)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		if len(entries) == 0 {
			if !pause(ctx, idlePause) {
				return nil
			}
			continue
		}

		for _, entry := range entries {
			if err := fn(entry); err != nil {
				return err
			}
			lastID = entry.ID
		}
	}
}

// JobDispatcher evaluates one calculation.
type JobDispatcher interface {
	Calculate(ctx context.Context, operator, left, right string) (string, error)
}

// ResultStore persists the outcome of one calculation.
type ResultStore interface {
	UpdateResult(ctx context.Context, id, result, status string) error
}

// ResultPublisher publishes a result entry to a stream.
type ResultPublisher interface {
	Publish(ctx context.Context, streamName string, values map[string]string) error
}

// jobPayload is the JSON document carried in the payload field of a job entry.
type jobPayload struct {
	Operator string `json:"operator"`
	Left     string `json:"left"`
	Right    string `json:"right"`
}

// publishedResult is the JSON document the frontend reader decodes from the
// payload field of a result entry.
type publishedResult struct {
	Status string          `json:"status"`
	Result string          `json:"result,omitempty"`
	Error  *publishedError `json:"error,omitempty"`
}

// publishedError is the error object of a failed calculation.
type publishedError struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// calculationFailed is the error code published when the dispatcher fails.
const calculationFailed = "CALCULATION_FAILED"

// ProcessJob evaluates the calculation in entry, stores the outcome and
// publishes it on resultStream. A failed calculation is stored as error and
// published, and returns nil. A malformed payload or a store error returns an
// error, so the entry stays unacknowledged.
func ProcessJob(ctx context.Context, d JobDispatcher, s ResultStore, p ResultPublisher, resultStream string, entry stream.Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id := entry.Values["calculation_id"]

	var job jobPayload
	if err := json.Unmarshal([]byte(entry.Values["payload"]), &job); err != nil {
		return fmt.Errorf("worker: decode job %q payload: %w", id, err)
	}

	result, calcErr := d.Calculate(ctx, job.Operator, job.Left, job.Right)

	out := publishedResult{Status: "done", Result: result}
	status, stored := "done", result
	if calcErr != nil {
		status, stored = "error", ""
		out = publishedResult{Status: "error", Error: &publishedError{Code: calculationFailed, Detail: calcErr.Error()}}
	}

	if err := s.UpdateResult(ctx, id, stored, status); err != nil {
		return fmt.Errorf("worker: store result %q: %w", id, err)
	}

	payload, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("worker: encode result %q: %w", id, err)
	}
	return p.Publish(ctx, resultStream, map[string]string{
		"calculation_id": id,
		"payload":        string(payload),
	})
}

// pause waits for d or ctx cancellation, reporting false when canceled.
func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
