package backend

// R2 async-trace contract for the backend submission (TASK-34.12 round 2;
// Devil F1; FR-034, AC #2; observability.md 11.1-11.2). Implemented by
// smith on top of internal/telemetry; the pinned behavior is:
//
//   - When the SubmitCalculation context carries a valid span, the service
//     creates two child spans of that span, in this order:
//     "store.save" wrapping Store.Save and "stream.publish" wrapping
//     Publisher.Publish (store.save ends before stream.publish starts).
//   - The job payload JSON then carries exactly one additional key
//     "traceparent": a W3C trace context of the same trace, injected from
//     the submission context. The stream entry fields stay exactly
//     {calculation_id, payload}.
//   - Without a valid span in the context (the legacy path, e.g.
//     context.Background()), nothing changes: the payload is exactly
//     {operator, left, right}, the entry exactly {calculation_id, payload},
//     and no store.save/stream.publish spans are started (no orphan root
//     traces). service_test.go pins these exact shapes and must stay green.
//
// The traceparent carrier is the job payload JSON key "traceparent" —
// worker.ProcessJob extracts it (pinned in internal/worker).

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// jobTraceparentRe matches a version-00 traceparent with the given trace ID.
func jobTraceparentRe(traceID string) *regexp.Regexp {
	return regexp.MustCompile(`^00-` + traceID + `-[0-9a-f]{16}-0[01]$`)
}

// spanByNameBackend returns the single ended span with the given name.
func spanByNameBackend(t *testing.T, rec *tracetest.SpanRecorder, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	var found sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.Name() == name {
			if found != nil {
				t.Fatalf("multiple ended spans named %q", name)
			}
			found = s
		}
	}
	if found == nil {
		t.Fatalf("no ended span named %q; ended %d spans", name, len(rec.Ended()))
	}
	return found
}

func TestSubmitCalculationPropagatesTraceIntoJobPayload(t *testing.T) {
	rec, _ := installBackendTelemetry(t)
	fs, fp := &fakeStore{}, &fakePublisher{}
	svc := NewService(fs, fp, "calculations", nil)

	ctx, span := otel.Tracer("backend-test").Start(context.Background(), "backend-submit")
	resp, err := svc.SubmitCalculation(ctx, submitRequest("+", "2", "3"))
	if err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}
	span.End()
	sc := span.SpanContext()

	_, values := fp.published()
	if len(values) != 1 {
		t.Fatalf("published %d entries, want 1", len(values))
	}
	entry := values[0]
	if len(entry) != 2 || entry["calculation_id"] != resp.GetCalculationId() {
		t.Fatalf("entry fields = %v, want exactly calculation_id and payload", entry)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(entry["payload"]), &payload); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if len(payload) != 4 || payload["operator"] != "+" || payload["left"] != "2" || payload["right"] != "3" {
		t.Fatalf("payload = %v, want exactly operator/left/right plus traceparent", payload)
	}
	tp := payload["traceparent"]
	if !jobTraceparentRe(sc.TraceID().String()).MatchString(tp) {
		t.Fatalf("payload traceparent = %q, want a W3C context of trace %s", tp, sc.TraceID())
	}

	save := spanByNameBackend(t, rec, "store.save")
	pub := spanByNameBackend(t, rec, "stream.publish")
	for _, s := range []sdktrace.ReadOnlySpan{save, pub} {
		if s.SpanContext().TraceID() != sc.TraceID() {
			t.Errorf("%s trace = %s, want the submission trace %s", s.Name(), s.SpanContext().TraceID(), sc.TraceID())
		}
		if s.Parent().SpanID() != sc.SpanID() {
			t.Errorf("%s parent = %s, want the submission span %s", s.Name(), s.Parent().SpanID(), sc.SpanID())
		}
	}
	if save.EndTime().After(pub.StartTime()) {
		t.Error("store.save ends after stream.publish starts; the pinned order is save then publish")
	}
}

func TestSubmitCalculationWithoutSpanKeepsLegacyPayload(t *testing.T) {
	rec, _ := installBackendTelemetry(t)
	fs, fp := &fakeStore{}, &fakePublisher{}
	svc := NewService(fs, fp, "calculations", nil)

	if _, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3")); err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}

	_, values := fp.published()
	var payload map[string]string
	if err := json.Unmarshal([]byte(values[0]["payload"]), &payload); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	want := map[string]string{"operator": "+", "left": "2", "right": "3"}
	if len(payload) != 3 || payload["operator"] != want["operator"] || payload["left"] != want["left"] || payload["right"] != want["right"] {
		t.Fatalf("payload without span = %v, want exactly %v (no traceparent)", payload, want)
	}
	for _, s := range rec.Ended() {
		if s.Name() == "store.save" || s.Name() == "stream.publish" {
			t.Errorf("span %q started without a valid caller span; legacy path must stay span-free", s.Name())
		}
	}
}
