package frontend

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// Contract for StreamResults.Result's waiting window (US-003):
//
//   - Result polls the result stream until the entry carrying the requested
//     calculation_id appears or the waiting window expires.
//   - The window is read from the environment variable RESULT_WAIT as a Go
//     duration (for example "50ms", "2s"). When RESULT_WAIT is unset or not a
//     valid duration, the window is 5s.
//   - If the entry does not appear within the window, Result returns
//     api.ErrTimeout.
//
// These tests only observe that contract at the interface: how often Read is
// called, when it is called, what Result returns and how long it waits.

// timedStreamReader is a StreamReader that serves one prepared answer per
// Read call (an empty answer once the answers run out) and timestamps every
// call.
type timedStreamReader struct {
	answers [][]stream.Entry
	err     error
	calls   []time.Time
}

func (f *timedStreamReader) Read(ctx context.Context, streamName, lastID string, count int) ([]stream.Entry, error) {
	f.calls = append(f.calls, time.Now())
	if f.err != nil {
		return nil, f.err
	}
	i := len(f.calls) - 1
	if i < len(f.answers) {
		return f.answers[i], nil
	}
	return nil, nil
}

func resultEntry(values map[string]string) stream.Entry {
	return stream.Entry{ID: "3-0", Values: values}
}

// TestStreamResultsPollsUntilEntryAppears proves that Result keeps reading
// while the entry is missing and returns the payload once it shows up (here
// after two empty reads).
func TestStreamResultsPollsUntilEntryAppears(t *testing.T) {
	t.Setenv("RESULT_WAIT", "2s")

	r := &timedStreamReader{answers: [][]stream.Entry{
		{},
		{},
		{resultEntry(map[string]string{
			"calculation_id": "calc-1",
			"payload":        `{"status":"done","result":"42"}`,
		})},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err != nil {
		t.Fatalf("Result() error = %v, want nil once the entry appears", err)
	}
	want := api.Result{CalculationID: "calc-1", Status: "done", Result: "42"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Result() = %+v, want %+v", got, want)
	}
	if len(r.calls) != 3 {
		t.Fatalf("Read calls = %d, want 3 (two empty reads, then the entry)", len(r.calls))
	}
}

// TestStreamResultsTimesOutAfterWaitWindow proves that Result waits for the
// whole window, polling repeatedly, and then reports api.ErrTimeout.
func TestStreamResultsTimesOutAfterWaitWindow(t *testing.T) {
	const window = 50 * time.Millisecond
	t.Setenv("RESULT_WAIT", window.String())

	r := &timedStreamReader{}
	start := time.Now()
	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	elapsed := time.Since(start)

	if !errors.Is(err, api.ErrTimeout) {
		t.Fatalf("Result() error = %v, want api.ErrTimeout", err)
	}
	if len(r.calls) < 2 {
		t.Fatalf("Read calls = %d, want repeated reads within the waiting window", len(r.calls))
	}
	if elapsed < window {
		t.Fatalf("Result() returned after %v, want it to wait at least %v", elapsed, window)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Result() returned after %v, want it to stop close to the %v window", elapsed, window)
	}
	if first, last := r.calls[0], r.calls[len(r.calls)-1]; !last.After(first) {
		t.Fatalf("Read calls at %v and %v, want reads spread over the waiting window", first, last)
	}
}

// TestStreamResultsReadErrorIsNotTimeout proves that a stream error ends the
// wait immediately instead of being masked as a timeout.
func TestStreamResultsReadErrorIsNotTimeout(t *testing.T) {
	t.Setenv("RESULT_WAIT", "2s")

	wantErr := errors.New("redis down")
	r := &timedStreamReader{err: wantErr}

	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("Result() error = %v, want %v", err, wantErr)
	}
	if len(r.calls) != 1 {
		t.Fatalf("Read calls = %d, want 1: a read error must not be retried", len(r.calls))
	}
}
