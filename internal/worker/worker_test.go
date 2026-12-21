package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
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

// fakeDispatcher records Calculate calls and returns a scripted answer.
type fakeDispatcher struct {
	calls    int
	operands [][3]string
	result   string
	err      error
}

func (d *fakeDispatcher) Calculate(_ context.Context, operator, left, right string) (string, error) {
	d.calls++
	d.operands = append(d.operands, [3]string{operator, left, right})
	return d.result, d.err
}

// updateCall is one recorded UpdateResult call.
type updateCall struct{ id, result, status string }

// fakeResultStore records UpdateResult calls and optionally fails.
type fakeResultStore struct {
	calls []updateCall
	err   error
}

func (s *fakeResultStore) UpdateResult(_ context.Context, id, result, status string) error {
	s.calls = append(s.calls, updateCall{id: id, result: result, status: status})
	return s.err
}

// publishCall is one recorded Publish call.
type publishCall struct {
	stream string
	values map[string]string
}

// fakePublisher records Publish calls.
type fakePublisher struct{ calls []publishCall }

func (p *fakePublisher) Publish(_ context.Context, streamName string, values map[string]string) error {
	p.calls = append(p.calls, publishCall{stream: streamName, values: values})
	return nil
}

// jobEntry builds a stream entry for one calculation job.
func jobEntry(id, payload string) stream.Entry {
	return stream.Entry{ID: "1-0", Values: map[string]string{
		"calculation_id": id,
		"payload":        payload,
	}}
}

// publishedPayload mirrors the payload the frontend reader decodes.
type publishedPayload struct {
	Status string `json:"status"`
	Result string `json:"result"`
	Error  *struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	} `json:"error"`
}

// decodePublished decodes the payload field of a published entry.
func decodePublished(t *testing.T, values map[string]string) publishedPayload {
	t.Helper()
	raw, ok := values["payload"]
	if !ok {
		t.Fatalf("published entry has no payload field: %#v", values)
	}
	var p publishedPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("published payload is not valid JSON (%q): %v", raw, err)
	}
	return p
}

func TestProcessJobDispatchesStoresAndPublishesResult(t *testing.T) {
	d := &fakeDispatcher{result: "5"}
	s := &fakeResultStore{}
	p := &fakePublisher{}

	err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`))
	if err != nil {
		t.Fatalf("ProcessJob: unexpected error: %v", err)
	}
	if d.calls != 1 {
		t.Fatalf("Calculate calls = %d, want exactly 1", d.calls)
	}
	if d.operands[0] != [3]string{"+", "2", "3"} {
		t.Fatalf("Calculate operands = %v, want [+ 2 3]", d.operands[0])
	}
	if len(s.calls) != 1 || s.calls[0] != (updateCall{id: "calc-1", result: "5", status: "done"}) {
		t.Fatalf("UpdateResult calls = %#v, want one call with (calc-1, 5, done)", s.calls)
	}
	if len(p.calls) != 1 {
		t.Fatalf("Publish calls = %d, want exactly 1", len(p.calls))
	}
	if p.calls[0].stream != "results" {
		t.Fatalf("Publish stream = %q, want %q", p.calls[0].stream, "results")
	}
	if got := p.calls[0].values["calculation_id"]; got != "calc-1" {
		t.Fatalf("published calculation_id = %q, want %q", got, "calc-1")
	}
	payload := decodePublished(t, p.calls[0].values)
	if payload.Status != "done" {
		t.Fatalf("published status = %q, want %q", payload.Status, "done")
	}
	if payload.Result != "5" {
		t.Fatalf("published result = %q, want %q", payload.Result, "5")
	}
}

func TestProcessJobPublishesErrorWhenCalculationFails(t *testing.T) {
	calcErr := errors.New("division by zero")
	d := &fakeDispatcher{err: calcErr}
	s := &fakeResultStore{}
	p := &fakePublisher{}

	err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("calc-1", `{"operator":"/","left":"1","right":"0"}`))
	if err != nil {
		t.Fatalf("ProcessJob must acknowledge a failed calculation, got %v", err)
	}
	if len(s.calls) != 1 || s.calls[0] != (updateCall{id: "calc-1", result: "", status: "error"}) {
		t.Fatalf("UpdateResult calls = %#v, want one call with (calc-1, \"\", error)", s.calls)
	}
	if len(p.calls) != 1 {
		t.Fatalf("Publish calls = %d, want exactly 1", len(p.calls))
	}
	payload := decodePublished(t, p.calls[0].values)
	if payload.Status != "error" {
		t.Fatalf("published status = %q, want %q", payload.Status, "error")
	}
	if payload.Error == nil {
		t.Fatalf("error payload must carry an error object, got %#v", payload)
	}
	if !strings.Contains(payload.Error.Detail, calcErr.Error()) {
		t.Fatalf("error detail = %q, want it to mention %q", payload.Error.Detail, calcErr.Error())
	}
}

func TestProcessJobReturnsStoreErrorWithoutPublishing(t *testing.T) {
	storeErr := errors.New("store: connection lost")
	d := &fakeDispatcher{result: "5"}
	s := &fakeResultStore{err: storeErr}
	p := &fakePublisher{}

	err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`))
	if !errors.Is(err, storeErr) {
		t.Fatalf("ProcessJob = %v, want the store error %v", err, storeErr)
	}
	if len(p.calls) != 0 {
		t.Fatalf("Publish calls = %d, want none when the store fails", len(p.calls))
	}
}

// A malformed payload is reported as an error, so ConsumeLoop leaves the entry
// unacknowledged and it stays visible for inspection instead of being dropped.
func TestProcessJobRejectsMalformedPayload(t *testing.T) {
	d := &fakeDispatcher{result: "5"}
	s := &fakeResultStore{}
	p := &fakePublisher{}

	err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("calc-1", `{"operator":`))
	if err == nil {
		t.Fatalf("ProcessJob must return an error for malformed payload JSON")
	}
	if d.calls != 0 {
		t.Fatalf("Calculate calls = %d, want none without a valid payload", d.calls)
	}
}

func TestProcessJobReturnsErrorOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &fakeDispatcher{result: "5"}

	err := ProcessJob(ctx, d, &fakeResultStore{}, &fakePublisher{}, "results", jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`))
	if err == nil {
		t.Fatalf("ProcessJob must return an error when the context is already canceled")
	}
}
