package backend

import (
	"context"
	"errors"
	"sync"
)

// errOverloaded is returned by Limiter.acquire when neither a free execution
// slot nor a waiting slot is left.
var errOverloaded = errors.New("backend: overloaded")

// Limiter bounds the number of concurrent requests and the number of requests
// waiting for a slot. It is safe for concurrent use.
type Limiter struct {
	MaxConcurrent int
	MaxWaiting    int

	mu      sync.Mutex
	active  int
	waiting int
	waiters []chan struct{}
}

// DefaultCapacity is the capacity used when Deps.Limiter is nil.
var DefaultCapacity = Limiter{MaxConcurrent: 16, MaxWaiting: 128}

// Stats reports how many requests hold a slot and how many wait for one.
func (l *Limiter) Stats() (active, waiting int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active, l.waiting
}

// acquire takes a slot, waits for one up to the waiting limit, or fails. It
// returns errOverloaded when the request is rejected and ctx.Err() when the
// context is cancelled while waiting.
//
// A MaxConcurrent of zero or below disables capacity entirely: every request
// is rejected immediately with errOverloaded, without waiting.
func (l *Limiter) acquire(ctx context.Context) error {
	l.mu.Lock()
	if l.MaxConcurrent <= 0 {
		l.mu.Unlock()
		return errOverloaded
	}
	if l.active < l.MaxConcurrent {
		l.active++
		l.mu.Unlock()
		return nil
	}
	if l.waiting >= l.MaxWaiting {
		l.mu.Unlock()
		return errOverloaded
	}
	ch := make(chan struct{})
	l.waiters = append(l.waiters, ch)
	l.waiting++
	l.mu.Unlock()

	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		l.mu.Lock()
		idx := -1
		for i, c := range l.waiters {
			if c == ch {
				idx = i
				break
			}
		}
		if idx >= 0 {
			l.waiters = append(l.waiters[:idx], l.waiters[idx+1:]...)
			l.waiting--
			l.mu.Unlock()
			return ctx.Err()
		}
		l.mu.Unlock()
		// A releaser already handed us the slot; pass it on.
		l.release()
		return ctx.Err()
	}
}

// release frees a slot, handing it directly to the oldest waiter if any.
func (l *Limiter) release() {
	l.mu.Lock()
	if len(l.waiters) > 0 {
		ch := l.waiters[0]
		l.waiters = l.waiters[1:]
		l.waiting--
		l.mu.Unlock()
		close(ch)
		return
	}
	l.active--
	l.mu.Unlock()
}
