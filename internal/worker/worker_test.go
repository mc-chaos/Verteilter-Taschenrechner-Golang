package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// testTimeout bounds every wait so a broken loop fails instead of hanging.
const testTimeout = 2 * time.Second

// countingPruner records every Prune call and optionally fails.
type countingPruner struct {
	mu    sync.Mutex
	calls int
	keeps []int
	err   error
}

func (p *countingPruner) Prune(_ context.Context, keep int) (int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.keeps = append(p.keeps, keep)
	if p.err != nil {
		return 0, p.err
	}
	return 0, nil
}

func (p *countingPruner) snapshot() (int, []int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	keeps := append([]int(nil), p.keeps...)
	return p.calls, keeps
}

// scriptedReader returns scripted results per call, records lastID, and blocks
// on later calls until ctx is done (then returns nothing).
type scriptedReader struct {
	mu       sync.Mutex
	results  [][]stream.Entry
	lastIDs  []string
	streams  []string
	callBack chan struct{}
}

func newScriptedReader(results ...[]stream.Entry) *scriptedReader {
	return &scriptedReader{results: results, callBack: make(chan struct{}, 16)}
}

func (r *scriptedReader) Read(ctx context.Context, streamName, lastID string, _ int) ([]stream.Entry, error) {
	r.mu.Lock()
	idx := len(r.lastIDs)
	r.lastIDs = append(r.lastIDs, lastID)
	r.streams = append(r.streams, streamName)
	var result []stream.Entry
	if idx < len(r.results) {
		result = r.results[idx]
	}
	r.mu.Unlock()

	select {
	case r.callBack <- struct{}{}:
	default:
	}

	if idx < len(r.results) {
		return result, nil
	}
	// Later calls wait for cancellation so the loop does not spin.
	<-ctx.Done()
	return nil, nil
}

func (r *scriptedReader) recorded() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lastIDs...), append([]string(nil), r.streams...)
}

// waitFor polls cond until it is true or the timeout expires.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

// waitErr waits for the loop result, failing the test on timeout.
func waitErr(t *testing.T, what string, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(testTimeout):
		t.Fatalf("timeout waiting for %s to return", what)
		return nil
	}
}

func TestRetentionLoopPrunesRepeatedlyWithKeep(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &countingPruner{}
	done := make(chan error, 1)
	go func() { done <- RetentionLoop(ctx, p, 7, 10*time.Millisecond, nil) }()

	waitFor(t, "at least two Prune calls", func() bool {
		n, _ := p.snapshot()
		return n >= 2
	})
	cancel()

	if err := waitErr(t, "RetentionLoop", done); err != nil {
		t.Fatalf("RetentionLoop after cancel = %v, want nil", err)
	}
	_, keeps := p.snapshot()
	for i, keep := range keeps {
		if keep != 7 {
			t.Fatalf("Prune call %d got keep=%d, want 7", i, keep)
		}
	}
}

func TestRetentionLoopReportsErrorsAndContinues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	pruneErr := errors.New("prune failed")
	p := &countingPruner{err: pruneErr}

	var mu sync.Mutex
	var got []error
	done := make(chan error, 1)
	go func() {
		done <- RetentionLoop(ctx, p, 5, 10*time.Millisecond, func(err error) {
			mu.Lock()
			got = append(got, err)
			mu.Unlock()
		})
	}()

	waitFor(t, "at least two reported errors", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) >= 2
	})
	cancel()

	if err := waitErr(t, "RetentionLoop", done); err != nil {
		t.Fatalf("RetentionLoop after cancel = %v, want nil", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, err := range got {
		if !errors.Is(err, pruneErr) {
			t.Fatalf("onError call %d got %v, want %v", i, err, pruneErr)
		}
	}
	if n, _ := p.snapshot(); n < 2 {
		t.Fatalf("Prune calls = %d, want at least 2", n)
	}
}

func TestRetentionLoopRejectsNonPositiveKeep(t *testing.T) {
	for _, keep := range []int{0, -3} {
		p := &countingPruner{}
		done := make(chan error, 1)
		go func() { done <- RetentionLoop(context.Background(), p, keep, time.Hour, nil) }()

		if err := waitErr(t, "RetentionLoop", done); err == nil {
			t.Fatalf("RetentionLoop(keep=%d) = nil, want error", keep)
		}
		if n, _ := p.snapshot(); n != 0 {
			t.Fatalf("RetentionLoop(keep=%d) called Prune %d times, want 0", keep, n)
		}
	}
}

func TestConsumeLoopProcessesEntriesInOrderAndTracksLastID(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := newScriptedReader(
		[]stream.Entry{{ID: "1-0", Values: map[string]string{"v": "a"}}, {ID: "2-0", Values: map[string]string{"v": "b"}}},
	)

	var mu sync.Mutex
	var seen []string
	done := make(chan error, 1)
	go func() {
		done <- ConsumeLoop(ctx, r, "calc", func(e stream.Entry) error {
			mu.Lock()
			seen = append(seen, e.ID)
			mu.Unlock()
			return nil
		})
	}()

	waitFor(t, "second Read with lastID 2-0", func() bool {
		ids, _ := r.recorded()
		return len(ids) >= 2 && ids[1] == "2-0"
	})
	cancel()
	if err := waitErr(t, "ConsumeLoop", done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "1-0" || seen[1] != "2-0" {
		t.Fatalf("entries seen = %v, want [1-0 2-0]", seen)
	}
	ids, streams := r.recorded()
	if len(ids) < 2 || ids[0] != "" {
		t.Fatalf("first Read lastID = %v, want \"\"", ids)
	}
	for i, s := range streams {
		if s != "calc" {
			t.Fatalf("Read call %d stream = %q, want %q", i, s, "calc")
		}
	}
}

func TestConsumeLoopReturnsHandlerError(t *testing.T) {
	r := newScriptedReader([]stream.Entry{{ID: "1-0"}})
	handlerErr := errors.New("handler failed")
	done := make(chan error, 1)
	go func() {
		done <- ConsumeLoop(context.Background(), r, "calc", func(stream.Entry) error {
			return handlerErr
		})
	}()

	err := waitErr(t, "ConsumeLoop", done)
	if !errors.Is(err, handlerErr) {
		t.Fatalf("ConsumeLoop = %v, want %v", err, handlerErr)
	}
}

func TestConsumeLoopStopsOnContextCancelWithoutError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := newScriptedReader()
	done := make(chan error, 1)
	go func() {
		done <- ConsumeLoop(ctx, r, "calc", func(stream.Entry) error { return nil })
	}()

	waitFor(t, "first Read", func() bool {
		ids, _ := r.recorded()
		return len(ids) >= 1
	})
	cancel()

	if err := waitErr(t, "ConsumeLoop", done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}
}
