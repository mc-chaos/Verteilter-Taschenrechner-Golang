package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakePruner reports every Prune call on a buffered channel and fails with
// err when set. err is fixed before the loop starts, so no lock is needed.
type fakePruner struct {
	calls chan int
	err   error
}

func newFakePruner(err error) *fakePruner {
	return &fakePruner{calls: make(chan int, 1024), err: err}
}

func (f *fakePruner) Prune(ctx context.Context, keep int) (int64, error) {
	f.calls <- keep
	if f.err != nil {
		return 0, f.err
	}
	return 0, nil
}

// startRetention runs RetentionLoop in a goroutine and delivers its return
// value on a channel.
func startRetention(ctx context.Context, p Pruner, keep int, interval time.Duration, onError func(error)) <-chan error {
	done := make(chan error, 1)
	go func() { done <- RetentionLoop(ctx, p, keep, interval, onError) }()
	return done
}

// waitKeeps collects n Prune calls, failing the test on a timeout instead of
// hanging.
func waitKeeps(t *testing.T, ch <-chan int, n int) []int {
	t.Helper()
	var got []int
	deadline := time.After(3 * time.Second)
	for len(got) < n {
		select {
		case k := <-ch:
			got = append(got, k)
		case <-deadline:
			t.Fatalf("timed out waiting for Prune call %d (got %d)", len(got)+1, len(got))
		}
	}
	return got
}

// waitLoopResult receives the loop's return value, failing on a timeout.
func waitLoopResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("RetentionLoop did not return after context cancel")
		return nil
	}
}

func TestRetentionLoopRejectsNonPositiveKeepOrInterval(t *testing.T) {
	cases := []struct {
		name     string
		keep     int
		interval time.Duration
	}{
		{"zero keep", 0, time.Second},
		{"negative keep", -1, time.Second},
		{"zero interval", 10, 0},
		{"negative interval", 10, -time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newFakePruner(nil)
			err := RetentionLoop(context.Background(), p, tc.keep, tc.interval, nil)
			if err == nil {
				t.Fatal("expected an error for invalid arguments, got nil")
			}
			if len(p.calls) != 0 {
				t.Fatalf("Prune must not run with invalid arguments, got %d calls", len(p.calls))
			}
		})
	}
}

func TestRetentionLoopPrunesImmediately(t *testing.T) {
	// A one-hour interval proves the first Prune does not wait for a tick.
	p := newFakePruner(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRetention(ctx, p, 7, time.Hour, nil)

	keeps := waitKeeps(t, p.calls, 1)
	if keeps[0] != 7 {
		t.Fatalf("Prune keep = %d, want 7", keeps[0])
	}
	cancel()
	if err := waitLoopResult(t, done); err != nil {
		t.Fatalf("RetentionLoop after cancel = %v, want nil", err)
	}
}

func TestRetentionLoopPrunesPeriodicallyUntilCancel(t *testing.T) {
	p := newFakePruner(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRetention(ctx, p, 10, 5*time.Millisecond, nil)

	keeps := waitKeeps(t, p.calls, 3)
	for i, k := range keeps {
		if k != 10 {
			t.Fatalf("Prune call %d keep = %d, want 10", i, k)
		}
	}
	cancel()
	if err := waitLoopResult(t, done); err != nil {
		t.Fatalf("RetentionLoop after cancel = %v, want nil", err)
	}
}

func TestRetentionLoopReportsPruneErrorsAndContinues(t *testing.T) {
	pruneErr := errors.New("prune failed")
	p := newFakePruner(pruneErr)
	errs := make(chan error, 1024)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRetention(ctx, p, 10, 5*time.Millisecond, func(err error) { errs <- err })

	// Two onError reports prove the loop survives the first Prune error.
	deadline := time.After(3 * time.Second)
	for i := 0; i < 2; i++ {
		select {
		case err := <-errs:
			if !errors.Is(err, pruneErr) {
				t.Fatalf("onError got %v, want the Prune error %v", err, pruneErr)
			}
		case <-deadline:
			t.Fatalf("timed out waiting for onError report %d", i+1)
		}
	}
	cancel()
	if err := waitLoopResult(t, done); err != nil {
		t.Fatalf("RetentionLoop after cancel = %v, want nil", err)
	}
}

func TestRetentionLoopToleratesNilOnError(t *testing.T) {
	p := newFakePruner(errors.New("prune failed"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRetention(ctx, p, 10, 5*time.Millisecond, nil)

	waitKeeps(t, p.calls, 2)
	cancel()
	if err := waitLoopResult(t, done); err != nil {
		t.Fatalf("RetentionLoop with nil onError after cancel = %v, want nil", err)
	}
}

func TestRetentionLoopCanceledContextReturnsNil(t *testing.T) {
	p := newFakePruner(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := startRetention(ctx, p, 10, time.Millisecond, nil)
	if err := waitLoopResult(t, done); err != nil {
		t.Fatalf("RetentionLoop with canceled context = %v, want nil", err)
	}
}
