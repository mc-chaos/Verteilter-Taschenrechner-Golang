package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// fakeDispatcher records the Calculate call and returns scripted values.
// ProcessJob is synchronous, so plain fields are race-free.
type fakeDispatcher struct {
	result                         string
	err                            error
	calls                          int
	gotOperator, gotLeft, gotRight string
}

func (f *fakeDispatcher) Calculate(ctx context.Context, op, left, right string) (string, error) {
	f.calls++
	f.gotOperator, f.gotLeft, f.gotRight = op, left, right
	return f.result, f.err
}

// fakeStore records the UpdateResult call.
type fakeStore struct {
	err                         error
	calls                       int
	gotID, gotResult, gotStatus string
	events                      *[]string
}

func (f *fakeStore) UpdateResult(ctx context.Context, id, result, status string) error {
	f.calls++
	f.gotID, f.gotResult, f.gotStatus = id, result, status
	if f.events != nil {
		*f.events = append(*f.events, "update")
	}
	return f.err
}

// fakePublisher records the Publish call.
type fakePublisher struct {
	err       error
	calls     int
	gotStream string
	gotValues map[string]string
	events    *[]string
}

func (f *fakePublisher) Publish(ctx context.Context, streamName string, values map[string]string) error {
	f.calls++
	f.gotStream = streamName
	f.gotValues = values
	if f.events != nil {
		*f.events = append(*f.events, "publish")
	}
	return f.err
}

func jobEntry(id, payload string) stream.Entry {
	return stream.Entry{
		ID: "9-0",
		Values: map[string]string{
			"calculation_id": id,
			"payload":        payload,
		},
	}
}

// publishedPayload decodes the published payload JSON into a generic map.
func publishedPayload(t *testing.T, p *fakePublisher) map[string]any {
	t.Helper()
	if p.calls != 1 {
		t.Fatalf("Publish calls = %d, want 1", p.calls)
	}
	raw, ok := p.gotValues["payload"]
	if !ok {
		t.Fatalf("published values %v missing payload", p.gotValues)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("published payload %q is not valid JSON: %v", raw, err)
	}
	return m
}

func TestProcessJobSuccessStoresDoneAndPublishesResult(t *testing.T) {
	var events []string
	d := &fakeDispatcher{result: "5"}
	s := &fakeStore{events: &events}
	p := &fakePublisher{events: &events}
	entry := jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`)

	if err := ProcessJob(context.Background(), d, s, p, "results", entry); err != nil {
		t.Fatalf("ProcessJob = %v, want nil", err)
	}

	if d.calls != 1 || d.gotOperator != "+" || d.gotLeft != "2" || d.gotRight != "3" {
		t.Fatalf("Calculate calls=%d args=(%q,%q,%q), want 1 call with (+,2,3)",
			d.calls, d.gotOperator, d.gotLeft, d.gotRight)
	}
	if s.calls != 1 || s.gotID != "calc-1" || s.gotResult != "5" || s.gotStatus != "done" {
		t.Fatalf("UpdateResult calls=%d args=(%q,%q,%q), want 1 call with (calc-1,5,done)",
			s.calls, s.gotID, s.gotResult, s.gotStatus)
	}
	if p.gotStream != "results" {
		t.Fatalf("Publish stream = %q, want results", p.gotStream)
	}
	if len(p.gotValues) != 2 || p.gotValues["calculation_id"] != "calc-1" {
		t.Fatalf("published values = %v, want exactly calculation_id and payload", p.gotValues)
	}
	want := map[string]any{"status": "done", "result": "5"}
	if got := publishedPayload(t, p); !reflect.DeepEqual(got, want) {
		t.Fatalf("published payload = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(events, []string{"update", "publish"}) {
		t.Fatalf("order = %v, want [update publish] (store before publish)", events)
	}
}

func TestProcessJobCalculationErrorStoresErrorAndPublishesCalculationFailed(t *testing.T) {
	var events []string
	d := &fakeDispatcher{err: errors.New("division by zero")}
	s := &fakeStore{events: &events}
	p := &fakePublisher{events: &events}
	entry := jobEntry("calc-1", `{"operator":"/","left":"1","right":"0"}`)

	if err := ProcessJob(context.Background(), d, s, p, "results", entry); err != nil {
		t.Fatalf("ProcessJob on calculation error = %v, want nil", err)
	}
	if s.calls != 1 || s.gotID != "calc-1" || s.gotResult != "" || s.gotStatus != "error" {
		t.Fatalf("UpdateResult calls=%d args=(%q,%q,%q), want 1 call with (calc-1,\"\",error)",
			s.calls, s.gotID, s.gotResult, s.gotStatus)
	}
	if p.gotStream != "results" || p.gotValues["calculation_id"] != "calc-1" {
		t.Fatalf("Publish stream/values = %q/%v, want results/calc-1", p.gotStream, p.gotValues)
	}
	m := publishedPayload(t, p)
	if len(m) != 2 || m["status"] != "error" {
		t.Fatalf("published payload = %v, want status error plus error object only", m)
	}
	errObj, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("published payload error = %v, want an object", m["error"])
	}
	if errObj["code"] != "CALCULATION_FAILED" {
		t.Fatalf("error code = %v, want CALCULATION_FAILED", errObj["code"])
	}
	detail, _ := errObj["detail"].(string)
	if !strings.Contains(detail, "division by zero") {
		t.Fatalf("error detail = %q, want it to carry the calculation error text", detail)
	}
	if !reflect.DeepEqual(events, []string{"update", "publish"}) {
		t.Fatalf("order = %v, want [update publish]", events)
	}
}

func TestProcessJobRemoteErrorPublishesCalculationFailed(t *testing.T) {
	d := &fakeDispatcher{err: &operator.RemoteError{
		StatusCode: 400, Code: "DIVISION_BY_ZERO", Detail: "Operand must not be zero.",
	}}
	s := &fakeStore{}
	p := &fakePublisher{}
	entry := jobEntry("calc-2", `{"operator":"/","left":"7","right":"0"}`)

	if err := ProcessJob(context.Background(), d, s, p, "results", entry); err != nil {
		t.Fatalf("ProcessJob on RemoteError = %v, want nil", err)
	}
	if s.gotStatus != "error" || s.gotResult != "" {
		t.Fatalf("UpdateResult = (%q,%q), want (\"\",error)", s.gotResult, s.gotStatus)
	}
	m := publishedPayload(t, p)
	errObj, ok := m["error"].(map[string]any)
	if !ok || errObj["code"] != "CALCULATION_FAILED" {
		t.Fatalf("published error = %v, want code CALCULATION_FAILED", m["error"])
	}
	if detail, _ := errObj["detail"].(string); detail == "" {
		t.Fatal("published error detail is empty, want a description")
	}
}

func TestProcessJobUnavailableOperatorFailsWithoutSideEffects(t *testing.T) {
	// Transient operator faults (unreachable, 5xx, read error) must leave
	// the entry unacknowledged for retry: no store write, no publish.
	cases := []struct {
		name string
		err  error
	}{
		{"bare ErrUnavailable", operator.ErrUnavailable},
		{"wrapped ErrUnavailable", fmt.Errorf("wrap: %w", operator.ErrUnavailable)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeDispatcher{err: tc.err}
			s := &fakeStore{}
			p := &fakePublisher{}
			entry := jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`)

			err := ProcessJob(context.Background(), d, s, p, "results", entry)
			if !errors.Is(err, operator.ErrUnavailable) {
				t.Fatalf("ProcessJob = %v, want an error matching operator.ErrUnavailable", err)
			}
			if errors.Is(err, ErrPermanentJob) {
				t.Fatalf("ProcessJob = %v, transient fault must not be classified as ErrPermanentJob", err)
			}
			if d.calls != 1 {
				t.Fatalf("Calculate calls = %d, want 1", d.calls)
			}
			if s.calls != 0 || p.calls != 0 {
				t.Fatalf("side effects on transient fault: update=%d publish=%d, want both 0",
					s.calls, p.calls)
			}
		})
	}
}

func TestProcessJobMalformedWithoutIDIsPermanentWithoutSideEffects(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
	}{
		{"missing calculation_id", map[string]string{"payload": `{"operator":"+","left":"2","right":"3"}`}},
		{"empty values", map[string]string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeDispatcher{result: "5"}
			s := &fakeStore{}
			p := &fakePublisher{}
			entry := stream.Entry{ID: "9-0", Values: tc.values}

			err := ProcessJob(context.Background(), d, s, p, "results", entry)
			if !errors.Is(err, ErrPermanentJob) {
				t.Fatalf("ProcessJob = %v, want an error matching ErrPermanentJob", err)
			}
			if d.calls != 0 || s.calls != 0 || p.calls != 0 {
				t.Fatalf("side effects without calculation_id: calculate=%d update=%d publish=%d, want all 0",
					d.calls, s.calls, p.calls)
			}
		})
	}
}

func TestProcessJobMalformedWithIDIsPermanentAndWritesTerminalStatus(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
	}{
		{"missing payload", map[string]string{"calculation_id": "calc-1"}},
		{"broken JSON", map[string]string{"calculation_id": "calc-1", "payload": "{"}},
		{"empty payload object", map[string]string{"calculation_id": "calc-1", "payload": "{}"}},
		{"missing operator", map[string]string{"calculation_id": "calc-1", "payload": `{"left":"2","right":"3"}`}},
		{"non-string operands", map[string]string{"calculation_id": "calc-1", "payload": `{"operator":"+","left":2,"right":3}`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeDispatcher{result: "5"}
			s := &fakeStore{}
			p := &fakePublisher{}
			entry := stream.Entry{ID: "9-0", Values: tc.values}

			err := ProcessJob(context.Background(), d, s, p, "results", entry)
			if !errors.Is(err, ErrPermanentJob) {
				t.Fatalf("ProcessJob = %v, want an error matching ErrPermanentJob", err)
			}
			if d.calls != 0 {
				t.Fatalf("Calculate calls = %d, want 0 for a malformed job", d.calls)
			}
			// Best-effort terminal status so the row does not stay pending.
			if s.calls != 1 || s.gotID != "calc-1" || s.gotResult != "" || s.gotStatus != "error" {
				t.Fatalf("UpdateResult calls=%d args=(%q,%q,%q), want 1 call with (calc-1,\"\",error)",
					s.calls, s.gotID, s.gotResult, s.gotStatus)
			}
			if p.calls != 1 || p.gotStream != "results" || p.gotValues["calculation_id"] != "calc-1" {
				t.Fatalf("Publish calls=%d stream=%q values=%v, want 1 publish of calc-1 to results",
					p.calls, p.gotStream, p.gotValues)
			}
			m := publishedPayload(t, p)
			if m["status"] != "error" {
				t.Fatalf("published payload = %v, want status error", m)
			}
			errObj, ok := m["error"].(map[string]any)
			if !ok || errObj["code"] != "CALCULATION_FAILED" {
				t.Fatalf("published error = %v, want code CALCULATION_FAILED", m["error"])
			}
		})
	}
}

func TestProcessJobMalformedTerminalStatusIgnoresStoreAndPublishErrors(t *testing.T) {
	d := &fakeDispatcher{result: "5"}
	s := &fakeStore{err: errors.New("store down")}
	p := &fakePublisher{err: errors.New("stream down")}
	entry := stream.Entry{ID: "9-0", Values: map[string]string{"calculation_id": "calc-1"}}

	err := ProcessJob(context.Background(), d, s, p, "results", entry)
	if !errors.Is(err, ErrPermanentJob) {
		t.Fatalf("ProcessJob = %v, want ErrPermanentJob even when the terminal write fails", err)
	}
	if s.calls != 1 || p.calls != 1 {
		t.Fatalf("terminal status attempts: update=%d publish=%d, want both attempted (best effort)",
			s.calls, p.calls)
	}
}

func TestProcessJobStoreErrorFailsWithoutPublish(t *testing.T) {
	storeErr := errors.New("store down")
	d := &fakeDispatcher{result: "5"}
	s := &fakeStore{err: storeErr}
	p := &fakePublisher{}
	entry := jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`)

	err := ProcessJob(context.Background(), d, s, p, "results", entry)
	if !errors.Is(err, storeErr) {
		t.Fatalf("ProcessJob = %v, want the store error %v", err, storeErr)
	}
	if errors.Is(err, ErrPermanentJob) {
		t.Fatalf("ProcessJob = %v, a store error must not be classified as ErrPermanentJob", err)
	}
	if p.calls != 0 {
		t.Fatalf("Publish calls = %d, want 0 after a store error", p.calls)
	}
}

func TestProcessJobPublishErrorFails(t *testing.T) {
	pubErr := errors.New("stream down")
	d := &fakeDispatcher{result: "5"}
	s := &fakeStore{}
	p := &fakePublisher{err: pubErr}
	entry := jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`)

	err := ProcessJob(context.Background(), d, s, p, "results", entry)
	if !errors.Is(err, pubErr) {
		t.Fatalf("ProcessJob = %v, want the publish error %v", err, pubErr)
	}
	if errors.Is(err, ErrPermanentJob) {
		t.Fatalf("ProcessJob = %v, a publish error must not be classified as ErrPermanentJob", err)
	}
	if s.calls != 1 {
		t.Fatalf("UpdateResult calls = %d, want 1 before the publish attempt", s.calls)
	}
}

func TestProcessJobExpiredContextFailsWithoutSideEffects(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &fakeDispatcher{result: "5"}
	s := &fakeStore{}
	p := &fakePublisher{}
	entry := jobEntry("calc-1", `{"operator":"+","left":"2","right":"3"}`)

	if err := ProcessJob(ctx, d, s, p, "results", entry); err == nil {
		t.Fatal("ProcessJob with expired context = nil, want an error")
	}
	if d.calls != 0 || s.calls != 0 || p.calls != 0 {
		t.Fatalf("side effects with expired context: calculate=%d update=%d publish=%d, want all 0",
			d.calls, s.calls, p.calls)
	}
}
