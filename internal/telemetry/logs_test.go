package telemetry

// Contract tests for telemetry.LogAttrs (TASK-34.12; observability.md 5,
// 11.3; FR-034). The pinned seam is:
//
//   - func LogAttrs(ctx context.Context) []slog.Attr
//     // returns exactly the two slog attributes trace_id and span_id
//     // (lowercase hex) for the span in ctx, and nil when no valid span
//     // exists. It contributes no other attributes, so it cannot leak
//     // secrets into a log line.
//
// Services write structured logs as
// logger.LogAttrs(ctx, slog.LevelInfo, msg, telemetry.LogAttrs(ctx)...) on
// an slog logger carrying a base component attribute; the resulting JSON
// line then correlates with the trace (observability.md 11.3, US-010).

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

func TestLogAttrsReturnsTraceAndSpanID(t *testing.T) {
	startTelemetry(t, "backend")

	ctx, span := otel.Tracer("telemetry-test").Start(context.Background(), "job")
	defer span.End()
	sc := span.SpanContext()

	attrs := LogAttrs(ctx)
	if len(attrs) != 2 {
		t.Fatalf("LogAttrs returned %d attributes, want exactly trace_id and span_id (no secret-bearing extras)", len(attrs))
	}
	got := map[string]string{}
	for _, a := range attrs {
		got[a.Key] = a.Value.String()
	}
	if got["trace_id"] != sc.TraceID().String() {
		t.Errorf("trace_id = %q, want %s", got["trace_id"], sc.TraceID())
	}
	if got["span_id"] != sc.SpanID().String() {
		t.Errorf("span_id = %q, want %s", got["span_id"], sc.SpanID())
	}
}

func TestLogAttrsNilWithoutValidSpan(t *testing.T) {
	startTelemetry(t, "backend")

	if attrs := LogAttrs(context.Background()); attrs != nil {
		t.Errorf("LogAttrs(background) = %v, want nil", attrs)
	}
	empty := trace.ContextWithSpanContext(context.Background(), trace.SpanContext{})
	if attrs := LogAttrs(empty); attrs != nil {
		t.Errorf("LogAttrs(invalid span context) = %v, want nil", attrs)
	}
}

func TestStructuredLogCarriesCorrelationWithoutSecrets(t *testing.T) {
	startTelemetry(t, "result-worker")

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil)).With("component", "result-worker")
	ctx, span := otel.Tracer("telemetry-test").Start(context.Background(), "job")
	logger.LogAttrs(ctx, slog.LevelInfo, "job done", LogAttrs(ctx)...)
	span.End()
	sc := span.SpanContext()

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log line is not JSON: %v (%q)", err, buf.String())
	}
	wantKeys := map[string]bool{"time": true, "level": true, "msg": true, "component": true, "trace_id": true, "span_id": true}
	for k := range line {
		if !wantKeys[k] {
			t.Errorf("log line carries unexpected key %q; only time/level/msg/component/trace_id/span_id are allowed", k)
		}
	}
	for k := range wantKeys {
		if _, ok := line[k]; !ok {
			t.Errorf("log line lacks key %q", k)
		}
	}
	if line["trace_id"] != sc.TraceID().String() || line["span_id"] != sc.SpanID().String() {
		t.Errorf("log correlation = %v/%v, want %s/%s", line["trace_id"], line["span_id"], sc.TraceID(), sc.SpanID())
	}
	if line["component"] != "result-worker" || line["msg"] != "job done" || line["level"] != "INFO" {
		t.Errorf("log line = %v, want component=result-worker msg=job done level=INFO", line)
	}
}
