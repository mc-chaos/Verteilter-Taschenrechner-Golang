package backend

import (
	"context"
	"errors"
	"sync"
)

// ErrOverloaded is returned by Limiter.Acquire when both the running and the
// waiting capacity are exhausted. It is matchable with errors.Is.
var ErrOverloaded = errors.New("backend: overloaded")

// Limiter bounds concurrent and queued work. Acquire takes a running slot
// immediately while one is free; otherwise it waits in the queue while a
// waiting slot is free; when both capacities are exhausted it returns
// ErrOverloaded without waiting. A canceled context aborts a queued wait with
// the context error and frees the waiting slot.
type Limiter struct {
	tokens     chan struct{}
	mu         sync.Mutex
	waiting    int
	maxWaiting int
}

// NewLimiter builds a limiter with maxConcurrent running slots and maxWaiting
// queued slots. Both capacities must be positive.
func NewLimiter(maxConcurrent, maxWaiting int) (*Limiter, error) {
	if maxConcurrent <= 0 || maxWaiting <= 0 {
		return nil, errors.New("backend: limits must be positive")
	}
	l := &Limiter{
		tokens:     make(chan struct{}, maxConcurrent),
		maxWaiting: maxWaiting,
	}
	for i := 0; i < maxConcurrent; i++ {
		l.tokens <- struct{}{}
	}
	return l, nil
}

// Acquire reserves a running slot and returns a release function the caller
// must invoke exactly once to free the slot. It returns ErrOverloaded when
// every running and waiting slot is occupied, or ctx.Err() when the context
// is canceled while the call is queued.
func (l *Limiter) Acquire(ctx context.Context) (func(), error) {
	// Fast path: a running slot is free.
	select {
	case <-l.tokens:
		return l.release(), nil
	default:
	}

	l.mu.Lock()
	if l.waiting >= l.maxWaiting {
		l.mu.Unlock()
		return nil, ErrOverloaded
	}
	l.waiting++
	l.mu.Unlock()

	// Queue until a running slot frees or the context is canceled.
	select {
	case <-l.tokens:
		l.mu.Lock()
		l.waiting--
		l.mu.Unlock()
		return l.release(), nil
	case <-ctx.Done():
		l.mu.Lock()
		l.waiting--
		l.mu.Unlock()
		return nil, ctx.Err()
	}
}

// release returns a function that returns one running slot to the pool. It is
// safe to call more than once; only the first call releases the slot.
func (l *Limiter) release() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.tokens <- struct{}{}
		})
	}
}
