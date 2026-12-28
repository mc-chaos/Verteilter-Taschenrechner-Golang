package backend

// Contract tests for the backpressure limiter (TASK-34.8; SPECS 7.3, FR-018;
// architecture 5.2: 16 concurrently processed and 128 waiting jobs, further
// requests are rejected). Implemented by smith; the pinned seam is:
//
//   - var ErrOverloaded (sentinel, matchable with errors.Is)
//   - func NewLimiter(maxConcurrent, maxWaiting int) (*Limiter, error)
//     rejects non-positive limits.
//   - func (l *Limiter) Acquire(ctx context.Context) (release func(), err error)
//     takes a running slot immediately while one is free; otherwise it waits
//     (queued) while a waiting slot is free; when both capacities are exhausted
//     it returns ErrOverloaded immediately. A canceled context aborts the wait
//     with the context error and frees the waiting slot. release frees the
//     running slot so a waiter can proceed.
//
// Synchronisation contract (pinned for smith): Acquire must occupy the waiting
// slot BEFORE it first observes ctx.Done() on the queued path, and must not
// call ctx.Done() on the fast/overflow paths. Tests therefore observe queue
// entry deterministically with a context wrapper whose Done() signals a ready
// channel on first call — no sleep heuristics.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type acquireResult struct {
	release func()
	err     error
}

// acquireAsync runs Acquire in a goroutine so tests can observe blocking.
func acquireAsync(l *Limiter, ctx context.Context) <-chan acquireResult {
	ch := make(chan acquireResult, 1)
	go func() {
		release, err := l.Acquire(ctx)
		ch <- acquireResult{release: release, err: err}
	}()
	return ch
}

// mustAcquire acquires a slot that must be available immediately; a blocking
// Acquire hits the 2s deadline and fails the test.
func mustAcquire(t *testing.T, l *Limiter) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	release, err := l.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire = %v, want immediate success", err)
	}
	return release
}

func waitResult(t *testing.T, ch <-chan acquireResult) acquireResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("Acquire did not return within 2s")
		return acquireResult{}
	}
}

// queuedContext wraps a context so the test can observe when Acquire enters
// the queued wait: per the pinned contract the waiting slot is occupied before
// Acquire first observes ctx.Done(), so the first Done() call marks the waiter
// as queued. Done() is safe for concurrent use.
type queuedContext struct {
	context.Context
	ready chan struct{}
	once  sync.Once
}

func (c *queuedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.ready) })
	return c.Context.Done()
}

// acquireQueued starts Acquire in a goroutine and blocks until the waiter is
// provably queued (holding a waiting slot). An Acquire that returns before
// queueing fails the test immediately.
func acquireQueued(t *testing.T, l *Limiter, ctx context.Context) <-chan acquireResult {
	t.Helper()
	qc := &queuedContext{Context: ctx, ready: make(chan struct{})}
	ch := acquireAsync(l, qc)
	select {
	case <-qc.ready:
		return ch
	case r := <-ch:
		t.Fatalf("Acquire returned before queueing (err=%v), want a queued wait", r.err)
		return nil
	case <-time.After(2 * time.Second):
		t.Fatal("Acquire did not enter the queued wait within 2s")
		return nil
	}
}

// assertOverloaded verifies that Acquire reports ErrOverloaded immediately
// while all running and waiting slots are occupied.
func assertOverloaded(t *testing.T, l *Limiter) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := l.Acquire(ctx); !errors.Is(err, ErrOverloaded) {
		t.Fatalf("Acquire on full limiter = %v, want immediate ErrOverloaded", err)
	}
}

// newTestLimiter builds a limiter with the documented defaults (FR-018).
func newTestLimiter(t *testing.T) *Limiter {
	t.Helper()
	lim, err := NewLimiter(16, 128)
	if err != nil {
		t.Fatalf("NewLimiter(16, 128) = %v, want success", err)
	}
	return lim
}

func TestNewLimiterRejectsNonPositiveLimits(t *testing.T) {
	cases := [][2]int{{0, 1}, {1, 0}, {-1, 1}, {1, -1}, {0, 0}}
	for _, c := range cases {
		if _, err := NewLimiter(c[0], c[1]); err == nil {
			t.Fatalf("NewLimiter(%d, %d) = nil error, want an error", c[0], c[1])
		}
	}
}

func TestLimiterAllowsMaxConcurrentImmediately(t *testing.T) {
	lim, err := NewLimiter(2, 1)
	if err != nil {
		t.Fatalf("NewLimiter = %v", err)
	}
	rel1 := mustAcquire(t, lim)
	rel2 := mustAcquire(t, lim)
	rel1()
	rel2()
	rel3 := mustAcquire(t, lim)
	rel3()
}

func TestLimiterOverflowAndRelease(t *testing.T) {
	lim, err := NewLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewLimiter = %v", err)
	}
	release := mustAcquire(t, lim) // the only running slot
	waiter := acquireQueued(t, lim, context.Background())
	assertOverloaded(t, lim) // the waiter holds the only waiting slot

	// The waiter is still queued, not rejected.
	select {
	case r := <-waiter:
		t.Fatalf("waiting Acquire returned early: %v, want it to keep waiting", r.err)
	case <-time.After(50 * time.Millisecond):
	}

	release() // freeing the running slot lets the waiter proceed
	wr := waitResult(t, waiter)
	if wr.err != nil {
		t.Fatalf("waiting Acquire after release = %v, want success", wr.err)
	}
	wr.release()

	rel := mustAcquire(t, lim) // capacity is available again
	rel()
}

func TestLimiterWaitCancelFreesWaitingSlot(t *testing.T) {
	lim, err := NewLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewLimiter = %v", err)
	}
	release := mustAcquire(t, lim)
	defer release()

	wctx, wcancel := context.WithCancel(context.Background())
	waiter := acquireQueued(t, lim, wctx) // the waiter is provably queued

	wcancel()
	wr := waitResult(t, waiter)
	if !errors.Is(wr.err, context.Canceled) {
		t.Fatalf("canceled wait = %v, want context.Canceled", wr.err)
	}

	// The canceled waiter must have freed its waiting slot: the next Acquire
	// queues (deadline exceeded) instead of overflowing.
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = lim.Acquire(ctx)
	if errors.Is(err, ErrOverloaded) {
		t.Fatal("Acquire after canceled wait = ErrOverloaded, want the freed waiting slot to be reusable")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Acquire after canceled wait = %v, want context.DeadlineExceeded (queued behind the running slot)", err)
	}
}
