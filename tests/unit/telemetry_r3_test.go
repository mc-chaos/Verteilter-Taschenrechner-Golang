package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"reflect"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

// Setup without test-only options must produce the same correlated JSON
// service logs as the production commands (TASK-34.12 R3 F1).
func TestProductionSetupInstallsCorrelatedJSONLogger(t *testing.T) {
	oldLogger, oldStderr := slog.Default(), os.Stderr
	oldTracer, oldPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Stderr = oldStderr
		slog.SetDefault(oldLogger)
		otel.SetTracerProvider(oldTracer)
		otel.SetTextMapPropagator(oldPropagator)
		_ = writer.Close()
		_ = reader.Close()
	})

	// A known non-JSON prior logger ensures this tests Setup, not the logger
	// that happened to be installed by a test runner or another test.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Stderr = writer
	ctx := context.Background()
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "frontend"})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	ctx, span := otel.Tracer("r3-test").Start(ctx, "request")
	sc := span.SpanContext()
	if !sc.IsValid() {
		t.Fatal("Setup did not install a recording tracer")
	}
	slog.Default().LogAttrs(ctx, slog.LevelInfo, "request complete", telemetry.LogAttrs(ctx)...)
	span.End()

	os.Stderr = oldStderr
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(output, &got); err != nil {
		t.Fatalf("default logger did not emit a JSON object to stderr: %v", err)
	}
	wantKeys := map[string]bool{"time": true, "level": true, "msg": true, "component": true, "trace_id": true, "span_id": true}
	for key := range got {
		if !wantKeys[key] {
			t.Errorf("unexpected log key %q", key)
		}
	}
	for key := range wantKeys {
		if _, ok := got[key]; !ok {
			t.Errorf("missing log key %q", key)
		}
	}
	for key, want := range map[string]string{
		"component": "frontend", "msg": "request complete", "level": "INFO",
		"trace_id": sc.TraceID().String(), "span_id": sc.SpanID().String(),
	} {
		if got[key] != want {
			t.Errorf("%s = %v, want %q", key, got[key], want)
		}
	}
}

type terminalDispatcher struct{ calls int }

func (d *terminalDispatcher) Calculate(context.Context, string, string, string) (string, error) {
	d.calls++
	return "", nil
}

type terminalStore struct {
	calls              int
	id, result, status string
	span               trace.SpanContext
}

func (s *terminalStore) UpdateResult(ctx context.Context, id, result, status string) error {
	s.calls++
	s.id, s.result, s.status = id, result, status
	s.span = trace.SpanContextFromContext(ctx)
	return nil
}

type terminalPublisher struct {
	calls  int
	stream string
	values map[string]string
	span   trace.SpanContext
}

func (p *terminalPublisher) Publish(ctx context.Context, streamName string, values map[string]string) error {
	p.calls++
	p.stream, p.values = streamName, values
	p.span = trace.SpanContextFromContext(ctx)
	return nil
}

// A syntactically valid job missing required fields must still continue the
// carried trace through terminal persistence and publication (R3 F2).
func TestTracedTerminalJobConnectsStoreAndPublish(t *testing.T) {
	oldLogger := slog.Default()
	oldTracer, oldPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	t.Cleanup(func() {
		slog.SetDefault(oldLogger)
		otel.SetTracerProvider(oldTracer)
		otel.SetTextMapPropagator(oldPropagator)
	})
	recorder := tracetest.NewSpanRecorder()
	shutdown, err := telemetry.Setup(context.Background(), telemetry.Config{ServiceName: "result-worker"}, telemetry.WithSpanRecorder(recorder))
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const parentID = "00f067aa0ba902b7"
	entry := stream.Entry{ID: "1-0", Values: map[string]string{
		"calculation_id": "calc-1",
		"payload":        `{"traceparent":"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}`,
	}}
	d, s, p := &terminalDispatcher{}, &terminalStore{}, &terminalPublisher{}
	err = worker.ProcessJob(context.Background(), d, s, p, "results", entry)
	if !errors.Is(err, worker.ErrPermanentJob) {
		t.Errorf("ProcessJob error = %v, want ErrPermanentJob", err)
	}
	if d.calls != 0 {
		t.Errorf("dispatcher calls = %d, want 0", d.calls)
	}
	if s.calls != 1 || s.id != "calc-1" || s.result != "" || s.status != "error" {
		t.Errorf("store = %+v, want one error update for calc-1", s)
	}
	if p.calls != 1 || p.stream != "results" || p.values["calculation_id"] != "calc-1" {
		t.Errorf("publish = %+v, want one result publication for calc-1", p)
	}
	var result struct {
		Status string `json:"status"`
		Error  struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(p.values["payload"]), &result); err != nil || result.Status != "error" || result.Error.Code != "CALCULATION_FAILED" {
		t.Errorf("terminal result = %+v, decode error %v", result, err)
	}

	byName := make(map[string][]sdktrace.ReadOnlySpan)
	for _, span := range recorder.Ended() {
		byName[span.Name()] = append(byName[span.Name()], span)
	}
	for _, name := range []string{"worker.process_job", "store.update", "stream.publish"} {
		if len(byName[name]) != 1 {
			t.Errorf("%s spans = %d, want exactly 1", name, len(byName[name]))
		}
	}
	if len(byName["worker.process_job"]) != 1 {
		return
	}
	job := byName["worker.process_job"][0]
	if job.SpanContext().TraceID().String() != traceID || job.Parent().SpanID().String() != parentID || !job.Parent().IsRemote() {
		t.Errorf("job trace/parent = %s/%s, want trace %s and remote parent %s", job.SpanContext().TraceID(), job.Parent().SpanID(), traceID, parentID)
	}
	for name, actualContext := range map[string]trace.SpanContext{"store.update": s.span, "stream.publish": p.span} {
		if len(byName[name]) != 1 {
			continue
		}
		child := byName[name][0]
		if child.SpanContext().TraceID() != job.SpanContext().TraceID() || child.Parent().SpanID() != job.SpanContext().SpanID() {
			t.Errorf("%s is not a child of the job span in the carried trace", name)
		}
		if !reflect.DeepEqual(actualContext, child.SpanContext()) {
			t.Errorf("%s did not wrap the corresponding dependency call", name)
		}
	}
}
