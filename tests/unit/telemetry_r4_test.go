package unit_test

// TASK-34.12 R4: failures with a carried trace must be visible as errors
// on the job span and in a correlated structured service log. Terminal jobs
// still update/publish once; transient jobs stay pending without side effects.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

const (
	r4Traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	r4TraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	r4ParentID    = "00f067aa0ba902b7"
	r4Marker      = "private-fixture-value"
)

func setupR4(t *testing.T) (*tracetest.SpanRecorder, *bytes.Buffer) {
	t.Helper()
	oldLogger := slog.Default()
	oldTracer, oldPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	rec, out := tracetest.NewSpanRecorder(), &bytes.Buffer{}
	stop, err := telemetry.Setup(context.Background(), telemetry.Config{ServiceName: "result-worker"},
		telemetry.WithSpanRecorder(rec), telemetry.WithLogWriter(out))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = stop(context.Background())
		slog.SetDefault(oldLogger)
		otel.SetTracerProvider(oldTracer)
		otel.SetTextMapPropagator(oldPropagator)
	})
	return rec, out
}

type retryDispatcher struct{ calls int }

func (d *retryDispatcher) Calculate(context.Context, string, string, string) (string, error) {
	d.calls++
	return "", fmt.Errorf("%w: %s", operator.ErrUnavailable, r4Marker)
}

// verifyR4Failure checks the actual ProcessJob log, not LogAttrs directly.
// The message distinguishes malformed jobs from operator retry failures; no
// raw payload, operands or underlying dependency error may enter telemetry.
func verifyR4Failure(t *testing.T, rec *tracetest.SpanRecorder, out *bytes.Buffer, reason string) map[string][]sdktrace.ReadOnlySpan {
	t.Helper()
	spans := map[string][]sdktrace.ReadOnlySpan{}
	for _, span := range rec.Ended() {
		spans[span.Name()] = append(spans[span.Name()], span)
		if strings.Contains(fmt.Sprint(span.Attributes(), span.Status(), span.Events()), r4Marker) {
			t.Errorf("span %q leaked input or dependency error content", span.Name())
		}
	}
	jobs := spans["worker.process_job"]
	if len(jobs) != 1 {
		t.Errorf("worker.process_job spans = %d, want 1", len(jobs))
	} else {
		job := jobs[0]
		if job.SpanContext().TraceID().String() != r4TraceID || job.Parent().SpanID().String() != r4ParentID {
			t.Errorf("job span is not a child of the carried traceparent")
		}
		if job.Status().Code != codes.Error {
			t.Errorf("worker.process_job status = %s, want Error", job.Status().Code)
		}
	}

	if strings.Contains(out.String(), r4Marker) {
		t.Error("service log leaked input or dependency error content")
	}
	scanner := bufio.NewScanner(bytes.NewReader(out.Bytes()))
	var lines []map[string]any
	for scanner.Scan() {
		var line map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Errorf("service log is not JSON: %v", err)
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		t.Errorf("read logs: %v", err)
	}
	if len(lines) != 1 {
		t.Errorf("service log entries = %d, want one correlated failure log", len(lines))
		return spans
	}
	line := lines[0]
	allowed := map[string]bool{
		"time": true, "level": true, "msg": true, "component": true,
		"trace_id": true, "span_id": true, "calculation_id": true, "status": true,
	}
	for key := range line {
		if !allowed[key] {
			t.Errorf("unexpected potentially sensitive log field %q", key)
		}
	}
	if line["component"] != "result-worker" || line["trace_id"] != r4TraceID || line["level"] != "ERROR" {
		t.Errorf("failure log component/trace_id/level = %v/%v/%v, want result-worker/%s/ERROR",
			line["component"], line["trace_id"], line["level"], r4TraceID)
	}
	if len(jobs) == 1 && line["span_id"] != jobs[0].SpanContext().SpanID().String() {
		t.Errorf("failure log span_id = %v, want the job span ID", line["span_id"])
	}
	msg, ok := line["msg"].(string)
	if !ok || !strings.Contains(strings.ToLower(msg), reason) {
		t.Errorf("failure log message = %v, want a message identifying %q", line["msg"], reason)
	}
	return spans
}

func TestMalformedJobLogsCorrelatedFailure(t *testing.T) {
	rec, logs := setupR4(t)
	dispatch, store, publisher := &terminalDispatcher{}, &terminalStore{}, &terminalPublisher{}
	entry := stream.Entry{ID: "1-0", Values: map[string]string{
		"calculation_id": "calc-1",
		"payload":        `{"traceparent":"` + r4Traceparent + `","left":"` + r4Marker + `"}`,
	}}
	err := worker.ProcessJob(context.Background(), dispatch, store, publisher, "results", entry)
	if !errors.Is(err, worker.ErrPermanentJob) {
		t.Errorf("ProcessJob error = %v, want ErrPermanentJob", err)
	}
	if dispatch.calls != 0 || store.calls != 1 || publisher.calls != 1 || store.status != "error" {
		t.Errorf("dispatcher/store/publisher calls = %d/%d/%d, store status %q; want 0/1/1 and error",
			dispatch.calls, store.calls, publisher.calls, store.status)
	}
	spans := verifyR4Failure(t, rec, logs, "invalid")
	if len(spans["worker.process_job"]) != 1 {
		return
	}
	job := spans["worker.process_job"][0]
	for name, actual := range map[string]struct {
		id string
	}{"store.update": {store.span.SpanID().String()}, "stream.publish": {publisher.span.SpanID().String()}} {
		if len(spans[name]) != 1 {
			t.Errorf("%s spans = %d, want 1", name, len(spans[name]))
			continue
		}
		child := spans[name][0]
		if child.SpanContext().TraceID() != job.SpanContext().TraceID() || child.Parent().SpanID() != job.SpanContext().SpanID() || child.SpanContext().SpanID().String() != actual.id {
			t.Errorf("%s did not wrap the dependency call as a child of the job span", name)
		}
	}
}

type retryReader struct {
	entry stream.Entry
	acks  int
}

func (r *retryReader) ReadGroupPending(context.Context, string, string, string, int) ([]stream.Entry, error) {
	return nil, nil
}
func (r *retryReader) ReadGroup(context.Context, string, string, string, int) ([]stream.Entry, error) {
	return []stream.Entry{r.entry}, nil
}
func (r *retryReader) AutoClaim(context.Context, string, string, string, time.Duration, string, int) ([]stream.Entry, string, error) {
	return nil, "", nil
}
func (r *retryReader) Ack(context.Context, string, string, ...string) (int, error) {
	r.acks++
	return 1, nil
}

type retryHandler struct {
	d *retryDispatcher
	s *terminalStore
	p *terminalPublisher
}

func (h retryHandler) Handle(ctx context.Context, entry stream.Entry) error {
	return worker.ProcessJob(ctx, h.d, h.s, h.p, "results", entry)
}

func TestTransientJobLogsCorrelatedFailureWithoutAck(t *testing.T) {
	rec, logs := setupR4(t)
	dispatch, store, publisher := &retryDispatcher{}, &terminalStore{}, &terminalPublisher{}
	reader := &retryReader{entry: stream.Entry{ID: "2-0", Values: map[string]string{
		"calculation_id": "calc-2",
		"payload":        `{"traceparent":"` + r4Traceparent + `","operator":"+","left":"2","right":"3","extra":"` + r4Marker + `"}`,
	}}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var callbackErr error
	callbacks := 0
	err := worker.ConsumeLoop(ctx, reader, retryHandler{dispatch, store, publisher}, "jobs", "workers", "worker-1", 1, func(err error) {
		callbacks++
		callbackErr = err
		cancel()
	})
	if err != nil || callbacks != 1 || !errors.Is(callbackErr, operator.ErrUnavailable) {
		t.Errorf("ConsumeLoop error/callback count/callback error = %v/%d/%v, want nil/1/ErrUnavailable", err, callbacks, callbackErr)
	}
	if dispatch.calls != 1 || store.calls != 0 || publisher.calls != 0 || reader.acks != 0 {
		t.Errorf("dispatcher/store/publisher/ack calls = %d/%d/%d/%d, want 1/0/0/0",
			dispatch.calls, store.calls, publisher.calls, reader.acks)
	}
	verifyR4Failure(t, rec, logs, "operator")
}
