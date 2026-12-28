package worker

import (
	"context"
	"errors"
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
	l.events = append(l.events, e)
}

func (l *eventLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

// fakeGroupReader serves scripted batches, then empty reads. It records
// read/ack activity in the shared log.
type fakeGroupReader struct {
	log     *eventLog
	mu      sync.Mutex
	batches [][]stream.Entry
	reads   int
	readErr error

	gotStream, gotGroup, gotConsumer string
	gotCount                         int
	ackStream, ackGroup              string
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
	if len(f.batches) > 0 {
		b := f.batches[0]
		f.batches = f.batches[1:]
		return b, nil
	}
	return []stream.Entry{}, nil
}

func (f *fakeGroupReader) Ack(ctx context.Context, streamName, group string, ids ...string) (int, error) {
	f.mu.Lock()
	f.ackStream, f.ackGroup = streamName, group
	f.mu.Unlock()
	f.log.add("ack:" + strings.Join(ids, ","))
	return len(ids), nil
}

func (f *fakeGroupReader) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

// fakeHandler records every handled entry and fails with err when set.
type fakeHandler struct {
	log *eventLog
	err error
}

func (h *fakeHandler) Handle(ctx context.Context, entry stream.Entry) error {
	h.log.add("handle:" + entry.ID)
	return h.err
}

func startConsume(ctx context.Context, r GroupReader, h Handler, streamName, group, consumer string, count int) <-chan error {
	done := make(chan error, 1)
	go func() { done <- ConsumeLoop(ctx, r, h, streamName, group, consumer, count) }()
	return done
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

func TestConsumeLoopHandlesBatchThenAcks(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log: log,
		batches: [][]stream.Entry{{
			{ID: "1-0", Values: map[string]string{"calculation_id": "a"}},
			{ID: "2-0", Values: map[string]string{"calculation_id": "b"}},
		}},
	}
	h := &fakeHandler{log: log}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10)

	waitFor(t, func() bool {
		for _, e := range log.snapshot() {
			if e == "ack:1-0,2-0" {
				return true
			}
		}
		return false
	}, "entries were never acknowledged")

	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}

	events := log.snapshot()
	wantOrder := []string{"handle:1-0", "handle:2-0", "ack:1-0,2-0"}
	var got []string
	for _, e := range events {
		if strings.HasPrefix(e, "handle:") || strings.HasPrefix(e, "ack:") {
			got = append(got, e)
		}
	}
	if len(got) < len(wantOrder) {
		t.Fatalf("events = %v, want at least %v in order", got, wantOrder)
	}
	for i, w := range wantOrder {
		if got[i] != w {
			t.Fatalf("event order = %v, want prefix %v (handle before ack)", got, wantOrder)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gotStream != "jobs" || r.gotGroup != "workers" || r.gotConsumer != "c1" || r.gotCount != 10 {
		t.Fatalf("ReadGroup args = (%q,%q,%q,%d), want (jobs,workers,c1,10)",
			r.gotStream, r.gotGroup, r.gotConsumer, r.gotCount)
	}
	if r.ackStream != "jobs" || r.ackGroup != "workers" {
		t.Fatalf("Ack args = (%q,%q), want (jobs,workers)", r.ackStream, r.ackGroup)
	}
}

func TestConsumeLoopHandlerErrorLeavesEntryUnacknowledged(t *testing.T) {
	log := &eventLog{}
	handlerErr := errors.New("handler failed")
	r := &fakeGroupReader{
		log:     log,
		batches: [][]stream.Entry{{{ID: "1-0", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log, err: handlerErr}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10)

	err := waitConsumeResult(t, done)
	if !errors.Is(err, handlerErr) {
		t.Fatalf("ConsumeLoop = %v, want the handler error %v", err, handlerErr)
	}
	for _, e := range log.snapshot() {
		if strings.HasPrefix(e, "ack:") {
			t.Fatalf("failed entry was acknowledged: %v", log.snapshot())
		}
	}
}

func TestConsumeLoopReadErrorReturnsError(t *testing.T) {
	log := &eventLog{}
	readErr := errors.New("read failed")
	r := &fakeGroupReader{log: log, readErr: readErr}
	h := &fakeHandler{log: log}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10)

	if err := waitConsumeResult(t, done); !errors.Is(err, readErr) {
		t.Fatalf("ConsumeLoop = %v, want the read error %v", err, readErr)
	}
}

func TestConsumeLoopEmptyReadsDoNotSpin(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{log: log}
	h := &fakeHandler{log: log}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10)

	time.Sleep(150 * time.Millisecond)
	cancel()
	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop after cancel = %v, want nil", err)
	}
	// A busy loop performs thousands of reads in 150ms; any short pause
	// keeps the count far below this bound.
	if n := r.readCount(); n > 200 {
		t.Fatalf("empty reads spun: %d reads in 150ms, want a pause between reads", n)
	}
}

func TestConsumeLoopCanceledContextReturnsNilWithoutProcessing(t *testing.T) {
	log := &eventLog{}
	r := &fakeGroupReader{
		log:     log,
		batches: [][]stream.Entry{{{ID: "1-0", Values: map[string]string{}}}},
	}
	h := &fakeHandler{log: log}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := startConsume(ctx, r, h, "jobs", "workers", "c1", 10)

	if err := waitConsumeResult(t, done); err != nil {
		t.Fatalf("ConsumeLoop with canceled context = %v, want nil", err)
	}
	for _, e := range log.snapshot() {
		if strings.HasPrefix(e, "handle:") || strings.HasPrefix(e, "ack:") {
			t.Fatalf("canceled loop processed entries: %v", log.snapshot())
		}
	}
}
