// Package worker runs the background loops shared by the stream and history
// workers: consuming stream entries and pruning stored history.
package worker

import (
	"context"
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
