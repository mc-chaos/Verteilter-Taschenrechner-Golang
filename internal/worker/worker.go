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
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/codes"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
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

// maxAttempts is the number of times a single permanent job error is handled
// before it is dead-lettered (acknowledged despite the handler error).
const maxAttempts = 3

// retryBackoffInitial is the pause after the first failed iteration; it
// doubles after each consecutive failed iteration up to retryBackoffMax.
const retryBackoffInitial = emptyReadPause

// retryBackoffMax caps the exponential backoff between failed iterations.
const retryBackoffMax = 5 * time.Second

// ErrPermanentJob marks a job that cannot succeed even after retries (for
// example a malformed payload). Such entries are dead-lettered by
// ConsumeLoop after maxAttempts and stored as a terminal error by ProcessJob.
var ErrPermanentJob = errors.New("worker: permanent job error")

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
// field. operator, left and right are mandatory strings; traceparent is the
// optional W3C trace context injected by the backend submission.
type jobPayload struct {
	Operator    *string `json:"operator"`
	Left        *string `json:"left"`
	Right       *string `json:"right"`
	Traceparent *string `json:"traceparent"`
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
// re-processes the consumer's pending entries via ReadGroupPending, reads new
// entries via ReadGroup and reclaims stale pending entries via AutoClaim, then
// handles all of them the same way. Every successfully handled entry is
// acknowledged immediately. A permanent handler error (matching
// ErrPermanentJob) is reported through onError and leaves the entry
// unacknowledged until maxAttempts failures for the same ID, at which point
// the entry is acknowledged (dead-lettered) and dropped. A transient handler
// error is reported and leaves the entry pending without counting toward the
// dead-letter limit. Failed iterations pause with exponential backoff; idle
// iterations pause briefly. A read, ack or claim error stops the loop and is
// returned, unless the context was canceled in the meantime, in which case
// nil is returned. A canceled context returns nil.
func ConsumeLoop(ctx context.Context, r GroupReader, h Handler, streamName, group, consumer string, count int, onError func(error)) error {
	attempts := make(map[string]int)
	start := "0-0"
	backoff := retryBackoffInitial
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

		// Reclaim stale pending entries on every iteration so sustained fresh
		// load cannot starve the reclaim path.
		claimed, next, err := r.AutoClaim(ctx, streamName, group, consumer, pendingClaimMinIdle, start, count)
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
		he, perr = processEntries(ctx, r, h, streamName, group, claimed, onError, attempts)
		handlerErrored = handlerErrored || he
		if perr != nil {
			if ctx.Err() != nil {
				return nil
			}
			return perr
		}

		if handlerErrored {
			if err := waitPause(ctx, backoff); err != nil {
				return nil
			}
			if backoff < retryBackoffMax {
				backoff *= 2
				if backoff > retryBackoffMax {
					backoff = retryBackoffMax
				}
			}
			continue
		}

		backoff = retryBackoffInitial
		if len(pending) == 0 && len(fresh) == 0 && len(claimed) == 0 {
			if err := waitPause(ctx, emptyReadPause); err != nil {
				return nil
			}
		}
	}
}

// waitPause blocks for d or until ctx is canceled. A canceled context returns
// ctx.Err() so the caller can shut down.
func waitPause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// processEntries handles each entry, acknowledging every successfully handled
// entry immediately. A permanent handler error (matching ErrPermanentJob) is
// reported through onError and leaves the entry unacknowledged until
// maxAttempts failures for the same ID, at which point the entry is
// acknowledged (dead-lettered) and its attempt counter removed. A transient
// handler error is reported and leaves the entry pending without counting.
// The first return value reports whether any handler error occurred. A
// non-nil second return value signals that ConsumeLoop should stop: ctx.Err()
// when the context was canceled mid-handler, or an ack error.
func processEntries(ctx context.Context, r GroupReader, h Handler, streamName, group string, entries []stream.Entry, onError func(error), attempts map[string]int) (bool, error) {
	var handlerErrored bool
	for _, e := range entries {
		if err := h.Handle(ctx, e); err != nil {
			if ctx.Err() != nil {
				return handlerErrored, ctx.Err()
			}
			handlerErrored = true
			if !errors.Is(err, ErrPermanentJob) {
				if onError != nil {
					onError(err)
				}
				continue
			}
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
// malformed entry returns an error matching ErrPermanentJob and, when a
// calculation_id is present, writes a best-effort terminal error status. A
// store error (success path) or a publish error (success path) returns an
// error without the permanent sentinel.
func ProcessJob(ctx context.Context, d JobDispatcher, s ResultStore, p ResultPublisher, resultStream string, entry stream.Entry) (retErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}

	id := entry.Values["calculation_id"]
	if id == "" {
		return fmt.Errorf("%w: entry missing calculation_id", ErrPermanentJob)
	}
	raw := entry.Values["payload"]
	if raw == "" {
		return terminalJobError(ctx, s, p, resultStream, id, errors.New("entry missing payload"))
	}

	var payload jobPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return terminalJobError(ctx, s, p, resultStream, id, fmt.Errorf("malformed payload: %w", err))
	}
	// Continue the trace carried in the payload and start the job span. The
	// legacy path (no traceparent) stays span-free.
	traceparent := ""
	if payload.Traceparent != nil {
		traceparent = *payload.Traceparent
	}
	ctx = telemetry.ExtractTraceparent(ctx, traceparent)
	jobCtx, jobSpan := telemetry.StartChildSpan(ctx, "worker.process_job")
	hasSpan := jobSpan.SpanContext().IsValid()
	failureReason := "job processing failed"
	defer func() {
		if retErr != nil && hasSpan {
			jobSpan.RecordError(errors.New(failureReason))
			jobSpan.SetStatus(codes.Error, failureReason)
			slog.Default().LogAttrs(jobCtx, slog.LevelError, failureReason, telemetry.LogAttrs(jobCtx)...)
		}
		jobSpan.End()
	}()

	if payload.Operator == nil || payload.Left == nil || payload.Right == nil {
		failureReason = "invalid job"
		return terminalJobError(jobCtx, s, p, resultStream, id, errors.New("payload missing operator, left or right"))
	}
	op, left, right := *payload.Operator, *payload.Left, *payload.Right

	result, err := d.Calculate(jobCtx, op, left, right)
	if err != nil {
		if errors.Is(err, operator.ErrUnavailable) {
			// A transient operator fault (unreachable, 5xx, read error)
			// leaves the entry unacknowledged so it is retried later.
			failureReason = "operator unavailable"
			return fmt.Errorf("worker: operator unavailable: %w", err)
		}
		// The job was processed: the calculation failed, not the worker.
		// Report the failure (best effort) and return nil so the entry is
		// acknowledged instead of retried forever.
		_ = updateResultWithSpan(jobCtx, s, id, "", "error")
		_ = publishResultWithSpan(jobCtx, p, resultStream, id, errorPayload(err.Error()))
		telemetry.RecordCalculation(jobCtx, "error")
		if hasSpan {
			logJobProcessed(jobCtx, id, "error")
		}
		return nil
	}

	if err := updateResultWithSpan(jobCtx, s, id, result, "done"); err != nil {
		failureReason = "result persistence failed"
		return err
	}
	if err := publishResultWithSpan(jobCtx, p, resultStream, id, successPayload(result)); err != nil {
		failureReason = "result publication failed"
		return err
	}
	telemetry.RecordCalculation(jobCtx, "done")
	if hasSpan {
		logJobProcessed(jobCtx, id, "done")
	}
	return nil
}

// updateResultWithSpan wraps UpdateResult in a store.update child span.
func updateResultWithSpan(ctx context.Context, s ResultStore, id, result, status string) error {
	ctx, span := telemetry.StartChildSpan(ctx, "store.update")
	defer span.End()
	return s.UpdateResult(ctx, id, result, status)
}

// publishResultWithSpan wraps the result Publish in a stream.publish child
// span.
func publishResultWithSpan(ctx context.Context, p ResultPublisher, stream, id string, payload map[string]any) error {
	ctx, span := telemetry.StartChildSpan(ctx, "stream.publish")
	defer span.End()
	return publishResult(ctx, p, stream, id, payload)
}

// logJobProcessed writes one correlated INFO line per terminal job outcome
// through the default logger installed by telemetry.Setup.
func logJobProcessed(ctx context.Context, id, status string) {
	slog.Default().LogAttrs(ctx, slog.LevelInfo, "job processed",
		append(telemetry.LogAttrs(ctx),
			slog.String("calculation_id", id),
			slog.String("status", status))...)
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

// terminalJobError writes a best-effort terminal error status for id (both
// the store update and the result-stream publication, ignoring their errors)
// and returns an error matching ErrPermanentJob.
func terminalJobError(ctx context.Context, s ResultStore, p ResultPublisher, resultStream, id string, cause error) error {
	_ = updateResultWithSpan(ctx, s, id, "", "error")
	_ = publishResultWithSpan(ctx, p, resultStream, id, errorPayload(cause.Error()))
	return fmt.Errorf("%w: %v", ErrPermanentJob, cause)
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
