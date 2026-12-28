package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// eventLog is a race-safe ordered log shared by the fakes.
type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(e string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Cap the log so a sustained-load test cannot grow it without bound.
	// Contract tests assert on early events, far below this limit.
	if len(l.events) >= 4096 {
		return
	}
	l.events = append(l.events, e)
}

func (l *eventLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

// handleAckEvents filters the log down to handle/ack events.
func handleAckEvents(l *eventLog) []string {
	var out []string
	for _, e := range l.snapshot() {
		if strings.HasPrefix(e, "handle:") || strings.HasPrefix(e, "ack:") {
			out = append(out, e)
		}
	}
	return out
}

// fakeGroupReader serves scripted pending and new batches, then empty reads.
// It records read/ack activity in the shared log. All mutable state is
// guarded by mu; scripted fields are fixed before the loop starts.
type fakeGroupReader struct {
	log     *eventLog
	mu      sync.Mutex
	pending [][]stream.Entry
	batches [][]stream.Entry
	// freshForever, when non-nil, is returned by every ReadGroup call so
	// the loop never goes idle (sustained load for the F11 claim test).
	freshForever []stream.Entry
	claims       [][]stream.Entry
	claimNext    []string // cursor returned per AutoClaim call; default "0-0"
	pendingErr   error
	readErr      error
	ackErr       error
	claimErr     error

	pendingReads, reads                 int
	claimCalls                          int
	gotStream, gotGroup, gotConsumer    string
	gotCount                            int
	pGotStream, pGotGroup, pGotConsumer string
	pGotCount                           int
	cGotStream, cGotGroup, cGotConsumer string
	cGotMinIdle                         time.Duration
	cGotStart                           string
	cGotCount                           int
	claimStarts                         []string
	ackStream, ackGroup                 string
}

func (f *fakeGroupReader) ReadGroupPending(ctx context.Context, streamName, group, consumer string, count int) ([]stream.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pendingReads++
	if f.pendingReads == 1 {
		f.pGotStream, f.pGotGroup, f.pGotConsumer, f.pGotCount = streamName, group, consumer, count
	}
	if f.pendingErr != nil {
		return nil, f.pendingErr
	}
	if len(f.pending) > 0 {
		b := f.pending[0]
		f.pending = f.pending[1:]
		return b, nil
	}
	return []stream.Entry{}, nil
}

func (f *fakeGroupReader) ReadGroup(ctx context.Context, streamName, group, consumer string, count int) ([]stream.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if f.reads == 1 {
		f.gotStream, f.gotGroup, f.gotConsumer, f.gotCount = streamName, group, consumer, count
	}
	if f.readErr != nil {
		return nil, f.readErr
	}
	if f.freshForever != nil {
		return f.freshForever, nil
	}
	if len(f.batches) > 0 {
		b := f.batches[0]
		f.batches = f.batches[1:]
		return b, nil
	}
	return []stream.Entry{}, nil
}

func (f *fakeGroupReader) AutoClaim(ctx context.Context, streamName, group, consumer string, minIdle time.Duration, start string, count int) ([]stream.Entry, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claimCalls++
	if f.claimCalls == 1 {
		f.cGotStream, f.cGotGroup, f.cGotConsumer = streamName, group, consumer
		f.cGotMinIdle, f.cGotStart, f.cGotCount = minIdle, start, count
	}
	f.claimStarts = append(f.claimStarts, start)
	if f.claimErr != nil {
		return nil, "", f.claimErr
	}
	next := "0-0"
	if len(f.claimNext) > 0 {
		next = f.claimNext[0]
		f.claimNext = f.claimNext[1:]
	}
	if len(f.claims) > 0 {
		b := f.claims[0]
		f.claims = f.claims[1:]
		return b, next, nil
	}
	return []stream.Entry{}, next, nil
}

func (f *fakeGroupReader) Ack(ctx context.Context, streamName, group string, ids ...string) (int, error) {
	f.mu.Lock()
	f.ackStream, f.ackGroup = streamName, group
	ackErr := f.ackErr
	f.mu.Unlock()
	f.log.add("ack:" + strings.Join(ids, ","))
	if ackErr != nil {
		return 0, ackErr
	}
	return len(ids), nil
}

func (f *fakeGroupReader) readCounts() (pending, fresh int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pendingReads, f.reads
}

// fakeHandler records every handled entry. err fails every entry; onceErr
// fails the first Handle of the IDs in failOnce and the first failTimes[id]
// handles of the IDs in failTimes. release blocks Handle of an entry until
// its channel is closed (for cancel-mid-handler tests).
type fakeHandler struct {
	log       *eventLog
	mu        sync.Mutex
	err       error
	onceErr   error
	failOnce  map[string]bool
	failTimes map[string]int
	release   map[string]chan struct{}
}

func (h *fakeHandler) Handle(ctx context.Context, entry stream.Entry) error {
	h.log.add("handle:" + entry.ID)
	h.mu.Lock()
	release := h.release[entry.ID]
	once := h.failOnce[entry.ID]
	delete(h.failOnce, entry.ID)
	times := h.failTimes[entry.ID]
	if times > 0 {
		h.failTimes[entry.ID] = times - 1
	}
	perm, onceErr := h.err, h.onceErr
	h.mu.Unlock()
	if release != nil {
		<-release
	}
	if once || times > 0 {
		return onceErr
	}
	return perm
}

func startConsume(ctx context.Context, r GroupReader, h Handler, streamName, group, consumer string, count int, onError func(error)) <-chan error {
	done := make(chan error, 1)
	go func() { done <- ConsumeLoop(ctx, r, h, streamName, group, consumer, count, onError) }()
	return done
}

// errorReporter collects onError reports on a buffered channel. collected
// drains the channel into an accumulating buffer, so repeated calls return
// every report seen so far (non-destructive).
type errorReporter struct {
	errs chan error
	mu   sync.Mutex
	seen []error
}

func newErrorReporter() *errorReporter {
	return &errorReporter{errs: make(chan error, 64)}
}

func (r *errorReporter) report(err error) { r.errs <- err }

func (r *errorReporter) collected() []error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		select {
		case err := <-r.errs:
			r.seen = append(r.seen, err)
		default:
			return append([]error(nil), r.seen...)
		}
	}
}

// waitFor polls cond until it holds or the deadline passes.
func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func hasEvent(l *eventLog, want string) bool {
	for _, e := range l.snapshot() {
		if e == want {
			return true
		}
	}
	return false
}

func countEvents(l *eventLog, want string) int {
	n := 0
	for _, e := range l.snapshot() {
		if e == want {
			n++
		}
	}
	return n
}

func waitConsumeResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("ConsumeLoop did not return")
		return nil
	}
}

func TestConsumeLoopAcksEachEntryRightAfterHandling(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log: log,
		batches: [][]stream.Entry{{
			{ID: "1-0", Values: map[string]string{"calculation_id": "a"}},
			{ID: "2-0", Values: map[string]string{"calculation_id": "b"}},
		}},
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:2-0") }, "entries were never acknowledged")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:1-0", "ack:1-0", "handle:2-0", "ack:2-0"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (one ack per entry, right after handling)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v (per-entry ack, not batch ack)", got, want)
		}
	}
	if errs := rep.collected(); len(errs) != 0 {
		t.Fatalf("onError reports = %v, want none on success", errs)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gotStream != "jobs" || r.gotGroup != "workers" || r.gotConsumer != "c1" || r.gotCount != 10 {
		t.Fatalf("ReadGroup args = (%q,%q,%q,%d), want (jobs,workers,c1,10)",
			r.gotStream, r.gotGroup, r.gotConsumer, r.gotCount)
	}
	if r.pGotStream != "jobs" || r.pGotGroup != "workers" || r.pGotConsumer != "c1" || r.pGotCount != 10 {
		t.Fatalf("ReadGroupPending args = (%q,%q,%q,%d), want (jobs,workers,c1,10)",
			r.pGotStream, r.pGotGroup, r.pGotConsumer, r.pGotCount)
	}
	if r.ackStream != "jobs" || r.ackGroup != "workers" {
		t.Fatalf("Ack args = (%q,%q), want (jobs,workers)", r.ackStream, r.ackGroup)
	}
}

func TestConsumeLoopHandlerErrorReportsAndContinues(t *testing.T) {
	log := &eventLog{}
	handlerErr := errors.New("handler failed")
	r := &fakeGroupReader{
		log: log,
		batches: [][]stream.Entry{
			{
				{ID: "1-0", Values: map[string]string{}},
				{ID: "2-0", Values: map[string]string{}},
			},
			{{ID: "3-0", Values: map[string]string{}}},
		},
	}
	h := &fakeHandler{log: log, onceErr: handlerErr, failOnce: map[string]bool{"1-0": true}}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	// Entry 3-0 lives in the second batch: reaching its ack proves the loop
	// survived the handler error and kept reading.
	waitFor(t, func() bool { return hasEvent(log, "ack:3-0") }, "loop stopped after the handler error")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:1-0", "handle:2-0", "ack:2-0", "handle:3-0", "ack:3-0"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (failed entry unacknowledged, rest processed)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	errs := rep.collected()
	if len(errs) != 1 || !errors.Is(errs[0], handlerErr) {
		t.Fatalf("onError reports = %v, want exactly the handler error %v", errs, handlerErr)
	}
}

func TestConsumeLoopNilOnErrorIsSafe(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log: log,
		// The poison entry is redelivered until the retry limit acks it.
		pending: [][]stream.Entry{
			{{ID: "1-0", Values: map[string]string{}}},
			{{ID: "1-0", Values: map[string]string{}}},
			{{ID: "1-0", Values: map[string]string{}}},
		},
	}
	h := &fakeHandler{log: log, err: fmt.Errorf("permanent: %w", ErrPermanentJob)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, nil)

	// The dead-letter ack after three attempts proves the loop survived
	// every handler error without an onError callback.
	waitFor(t, func() bool { return hasEvent(log, "ack:1-0") }, "loop stopped before the dead-letter ack with nil onError")
	// Further iterations prove the loop keeps running afterwards.
	waitFor(t, func() bool {
		pending, fresh := r.readCounts()
		return pending+fresh >= 6
	}, "loop stopped after the dead-letter ack with nil onError")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop with nil onError after cancel = %v, want nil", err)
	}
	if n := countEvents(log, "handle:1-0"); n != 3 {
		t.Fatalf("handle attempts = %d, want exactly 3 before the dead-letter ack", n)
	}
}

func TestConsumeLoopAckErrorEndsLoop(t *testing.T) {
	log := &eventLog{}
	ackErr := errors.New("ack failed")
	r := &fakeGroupReader{
		log:     log,
		batches: [][]stream.Entry{{{ID: "1-0", Values: map[string]string{}}}},
		ackErr:  ackErr,
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); !errors.Is(err, ackErr) {
		t.Fatalf("ConsumeLoop = %v, want the ack error %v", err, ackErr)
	}
}

func TestConsumeLoopReadErrorReturnsError(t *testing.T) {
	log := &eventLog{}
	readErr := errors.New("read failed")
	r := &fakeGroupReader{log: log, readErr: readErr}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); !errors.Is(err, readErr) {
		t.Fatalf("ConsumeLoop = %v, want the read error %v", err, readErr)
	}
}

func TestConsumeLoopPendingReadErrorReturnsError(t *testing.T) {
	log := &eventLog{}
	pendingErr := errors.New("pending read failed")
	r := &fakeGroupReader{log: log, pendingErr: pendingErr}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); !errors.Is(err, pendingErr) {
		t.Fatalf("ConsumeLoop = %v, want the pending read error %v", err, pendingErr)
	}
}

func TestConsumeLoopEmptyReadsDoNotSpin(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{log: log}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	time.Sleep(150 * time.Millisecond)
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}
	// A busy loop performs thousands of reads in 150ms; any short pause
	// keeps the count far below this bound.
	pending, fresh := r.readCounts()
	if pending+fresh > 200 {
		t.Fatalf("empty reads spun: %d reads in 150ms, want a pause between reads", pending+fresh)
	}
}

func TestConsumeLoopCanceledContextReturnsNilWithoutProcessing(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log:     log,
		pending: [][]stream.Entry{{{ID: "p-1", Values: map[string]string{}}}},
		batches: [][]stream.Entry{{{ID: "1-0", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop with canceled context = %v, want nil", err)
	}
	if events := handleAckEvents(log); len(events) != 0 {
		t.Fatalf("canceled loop processed entries: %v", events)
	}
	if errs := rep.collected(); len(errs) != 0 {
		t.Fatalf("canceled loop reported errors: %v", errs)
	}
}

func TestConsumeLoopCancelDuringHandlerReturnsNilWithoutOnError(t *testing.T) {
	log := &eventLog{}
	release := make(chan struct{})
	r := &fakeGroupReader{
		log:     log,
		batches: [][]stream.Entry{{{ID: "1-0", Values: map[string]string{}}}},
	}
	h := &fakeHandler{
		log:      log,
		onceErr:  errors.New("handler failed during shutdown"),
		failOnce: map[string]bool{"1-0": true},
		release:  map[string]chan struct{}{"1-0": release},
	}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "handle:1-0") }, "handler was never entered")
	cancel()
	close(release) // the handler now fails while ctx is already canceled

	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop canceled mid-handler = %v, want nil (shutdown)", err)
	}
	if errs := rep.collected(); len(errs) != 0 {
		t.Fatalf("onError during shutdown = %v, want none", errs)
	}
	for _, e := range handleAckEvents(log) {
		if strings.HasPrefix(e, "ack:") {
			t.Fatalf("entry acknowledged during shutdown: %v", handleAckEvents(log))
		}
	}
}

func TestConsumeLoopPendingBatchProcessedBeforeNew(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log:     log,
		pending: [][]stream.Entry{{{ID: "p-1", Values: map[string]string{}}}},
		batches: [][]stream.Entry{{{ID: "n-1", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:n-1") }, "new entry was never acknowledged")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:p-1", "ack:p-1", "handle:n-1", "ack:n-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (pending before new)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v (pending before new)", got, want)
		}
	}
}

func TestConsumeLoopPendingHandlerErrorDoesNotBlockNewEntries(t *testing.T) {
	log := &eventLog{}
	handlerErr := errors.New("pending handler failed")
	r := &fakeGroupReader{
		log:     log,
		pending: [][]stream.Entry{{{ID: "p-1", Values: map[string]string{}}}},
		batches: [][]stream.Entry{{{ID: "n-1", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log, onceErr: handlerErr, failOnce: map[string]bool{"p-1": true}}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:n-1") }, "pending failure blocked new entries")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:p-1", "handle:n-1", "ack:n-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (failed pending entry unacknowledged)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	errs := rep.collected()
	if len(errs) != 1 || !errors.Is(errs[0], handlerErr) {
		t.Fatalf("onError reports = %v, want exactly the handler error %v", errs, handlerErr)
	}
}

func TestConsumeLoopPendingEntryRetriedNextIteration(t *testing.T) {
	log := &eventLog{}
	handlerErr := errors.New("transient handler failure")
	r := &fakeGroupReader{
		log: log,
		// The same pending entry is redelivered on the next iteration.
		pending: [][]stream.Entry{
			{{ID: "p-1", Values: map[string]string{}}},
			{{ID: "p-1", Values: map[string]string{}}},
		},
	}
	h := &fakeHandler{log: log, onceErr: handlerErr, failOnce: map[string]bool{"p-1": true}}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:p-1") }, "redelivered pending entry was never acknowledged")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:p-1", "handle:p-1", "ack:p-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (first attempt unacknowledged, retry acked)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	if pending, _ := r.readCounts(); pending < 2 {
		t.Fatalf("ReadGroupPending calls = %d, want at least 2 (retry)", pending)
	}
	errs := rep.collected()
	if len(errs) != 1 || !errors.Is(errs[0], handlerErr) {
		t.Fatalf("onError reports = %v, want exactly the first handler error %v", errs, handlerErr)
	}
}

func TestConsumeLoopPoisonPendingEntryDeadLetteredAfterThreeAttempts(t *testing.T) {
	log := &eventLog{}
	handlerErr := fmt.Errorf("permanent handler failure: %w", ErrPermanentJob)
	r := &fakeGroupReader{
		log: log,
		// The poison entry is redelivered on every iteration until the
		// retry limit dead-letters it.
		pending: [][]stream.Entry{
			{{ID: "p-1", Values: map[string]string{}}},
			{{ID: "p-1", Values: map[string]string{}}},
			{{ID: "p-1", Values: map[string]string{}}},
		},
	}
	h := &fakeHandler{log: log, err: handlerErr}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:p-1") }, "poison entry was never dead-lettered")
	elapsed := time.Since(start)
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:p-1", "handle:p-1", "handle:p-1", "ack:p-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (3 attempts, then dead-letter ack)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	errs := rep.collected()
	if len(errs) != 3 {
		t.Fatalf("onError reports = %d, want exactly 3 (attempts 1-3, then silence)", len(errs))
	}
	for i, err := range errs {
		if err == nil {
			t.Fatalf("onError report %d is nil, want an error", i)
		}
	}
	if !errors.Is(errs[0], handlerErr) || !errors.Is(errs[1], handlerErr) {
		t.Fatalf("onError reports 1-2 = %v, want the handler error", errs[:2])
	}
	// Backoff: two pauses of emptyReadPause (20ms) separate the three
	// attempts. A hot loop would finish in microseconds.
	if elapsed < 15*time.Millisecond {
		t.Fatalf("three attempts took %v, want backoff pauses between failed iterations", elapsed)
	}
	if pending, _ := r.readCounts(); pending > 8 {
		t.Fatalf("ReadGroupPending calls = %d, want bounded reads until the dead-letter ack", pending)
	}
	// After the dead-letter ack the entry must not be redelivered again.
	time.Sleep(30 * time.Millisecond)
	if n := countEvents(log, "handle:p-1"); n != 3 {
		t.Fatalf("handle attempts after dead-letter = %d, want still 3", n)
	}
	if errs := rep.collected(); len(errs) != 3 {
		t.Fatalf("onError reports after dead-letter = %d, want still 3 (no log flood)", len(errs))
	}
}

func TestConsumeLoopIdleClaimHandlesAndAcksEntry(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log:    log,
		claims: [][]stream.Entry{{{ID: "c-1", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:c-1") }, "claimed entry was never acknowledged")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:c-1", "ack:c-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	if errs := rep.collected(); len(errs) != 0 {
		t.Fatalf("onError reports = %v, want none", errs)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.claimCalls == 0 {
		t.Fatal("AutoClaim was never called on idle reads")
	}
	if r.cGotStream != "jobs" || r.cGotGroup != "workers" || r.cGotConsumer != "c1" || r.cGotCount != 10 {
		t.Fatalf("AutoClaim args = (%q,%q,%q,count %d), want (jobs,workers,c1,10)",
			r.cGotStream, r.cGotGroup, r.cGotConsumer, r.cGotCount)
	}
	if r.cGotMinIdle != pendingClaimMinIdle || r.cGotMinIdle != 30*time.Second {
		t.Fatalf("AutoClaim minIdle = %v, want pendingClaimMinIdle (30s)", r.cGotMinIdle)
	}
	if r.cGotStart != "0-0" {
		t.Fatalf("AutoClaim start = %q, want 0-0", r.cGotStart)
	}
}

func TestConsumeLoopClaimCursorAdvances(t *testing.T) {
	log := &eventLog{}
	handlerErr := errors.New("transient claim handler failure")
	r := &fakeGroupReader{
		log:       log,
		claims:    [][]stream.Entry{{{ID: "c-1", Values: map[string]string{}}}, {{ID: "c-1", Values: map[string]string{}}}},
		claimNext: []string{"5-0", "9-0"},
	}
	h := &fakeHandler{log: log, onceErr: handlerErr, failOnce: map[string]bool{"c-1": true}}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:c-1") }, "redelivered claimed entry was never acknowledged")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	r.mu.Lock()
	starts := append([]string(nil), r.claimStarts...)
	r.mu.Unlock()
	if len(starts) < 2 {
		t.Fatalf("AutoClaim calls = %d, want at least 2", len(starts))
	}
	if starts[0] != "0-0" || starts[1] != "5-0" {
		t.Fatalf("AutoClaim starts = %v, want first 0-0 then the returned cursor 5-0", starts)
	}
	want := []string{"handle:c-1", "handle:c-1", "ack:c-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
}

func TestConsumeLoopClaimErrorReturnsError(t *testing.T) {
	log := &eventLog{}
	claimErr := errors.New("autoclaim failed")
	r := &fakeGroupReader{log: log, claimErr: claimErr}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); !errors.Is(err, claimErr) {
		t.Fatalf("ConsumeLoop = %v, want the AutoClaim error %v", err, claimErr)
	}
}

func TestConsumeLoopClaimErrorOnCancelReturnsNil(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{log: log, claimErr: errors.New("autoclaim failed")}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop with canceled context = %v, want nil", err)
	}
}

func TestConsumeLoopTransientErrorBacksOffAndNeverDeadLetters(t *testing.T) {
	log := &eventLog{}
	transientErr := errors.New("operator unavailable")
	pending := make([][]stream.Entry, 40)
	for i := range pending {
		pending[i] = []stream.Entry{{ID: "p-1", Values: map[string]string{}}}
	}
	r := &fakeGroupReader{log: log, pending: pending}
	h := &fakeHandler{log: log, err: transientErr}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	time.Sleep(300 * time.Millisecond)
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	for _, e := range handleAckEvents(log) {
		if strings.HasPrefix(e, "ack:") {
			t.Fatalf("transient failure was dead-lettered: %v", e)
		}
	}
	handles := countEvents(log, "handle:p-1")
	if handles < 3 {
		t.Fatalf("handle attempts = %d, want at least 3 (retries must continue past the permanent limit)", handles)
	}
	errs := rep.collected()
	// Exponential backoff (20ms start, doubling) yields ~5 attempts in
	// 300ms; a fixed 20ms pause would yield ~15. Bound well above the
	// exponential expectation and well below the fixed-pause flood.
	if len(errs) < 2 || len(errs) > 8 {
		t.Fatalf("onError reports in 300ms = %d, want 2..8 (exponential backoff, no log flood)", len(errs))
	}
	if len(errs) != handles {
		t.Fatalf("onError reports = %d, handle attempts = %d, want one report per failure", len(errs), handles)
	}
	for _, err := range errs {
		if !errors.Is(err, transientErr) {
			t.Fatalf("onError report = %v, want the transient handler error", err)
		}
	}
}

func TestConsumeLoopTransientEntryAckedOnceHandlerSucceeds(t *testing.T) {
	log := &eventLog{}
	transientErr := errors.New("operator unavailable")
	r := &fakeGroupReader{
		log: log,
		pending: [][]stream.Entry{
			{{ID: "p-1", Values: map[string]string{}}},
			{{ID: "p-1", Values: map[string]string{}}},
			{{ID: "p-1", Values: map[string]string{}}},
		},
	}
	h := &fakeHandler{log: log, onceErr: transientErr, failTimes: map[string]int{"p-1": 2}}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	waitFor(t, func() bool { return hasEvent(log, "ack:p-1") }, "entry was never acknowledged after the handler recovered")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	want := []string{"handle:p-1", "handle:p-1", "handle:p-1", "ack:p-1"}
	got := handleAckEvents(log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want exactly %v (two transient failures, then success ack)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	errs := rep.collected()
	if len(errs) != 2 {
		t.Fatalf("onError reports = %d, want exactly 2 (the transient failures)", len(errs))
	}
	for _, err := range errs {
		if !errors.Is(err, transientErr) {
			t.Fatalf("onError report = %v, want the transient handler error", err)
		}
	}
}

func TestConsumeLoopClaimsEvenUnderLoad(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log:          log,
		freshForever: []stream.Entry{{ID: "n-1", Values: map[string]string{}}},
		claims:       [][]stream.Entry{{{ID: "c-1", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log}
	rep := newErrorReporter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10, rep.report)

	// Fresh entries never stop, so the loop never goes idle: the claimed
	// entry can only be processed if AutoClaim also runs under load.
	waitFor(t, func() bool { return hasEvent(log, "ack:c-1") }, "AutoClaim starved under sustained fresh load")
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}
	if !hasEvent(log, "handle:c-1") {
		t.Fatal("claimed entry was never handled")
	}
	r.mu.Lock()
	claims := r.claimCalls
	r.mu.Unlock()
	if claims < 1 {
		t.Fatalf("AutoClaim calls = %d, want at least 1 under load", claims)
	}
	if errs := rep.collected(); len(errs) != 0 {
		t.Fatalf("onError reports = %v, want none", errs)
	}
}
