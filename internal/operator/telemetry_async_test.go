package operator

// R2 send-path contract for the operator HTTP client (TASK-34.12 round 2;
// Devil F1/F3; FR-034, AC #2). Implemented by smith; the pinned behavior is:
//
//   - Client.Calculate injects the caller's W3C traceparent into the
//     outgoing HTTP request headers when ctx carries a valid span, so the
//     operator server span (operator.New() is Middleware-wrapped) joins
//     the caller's trace. This is the SEND side of the worker->operator
//     hop; the receive side is pinned in telemetry_wiring_test.go.
//   - Without a valid span in ctx no traceparent header is sent (the
//     legacy path stays unchanged).
//
// The test runs a loopback httptest server with the real operator.New()
// handler and an in-memory span recorder; no external collector is used.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// installClientTelemetry installs Setup with an in-memory span recorder and
// restores the globals on cleanup.
func installClientTelemetry(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	ctx := context.Background()
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "result-worker"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
	return rec
}

func TestCalculateInjectsCallerTraceparent(t *testing.T) {
	rec := installClientTelemetry(t)

	var gotTraceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		New().ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL, srv.Client())

	ctx, span := otel.Tracer("worker-test").Start(context.Background(), "worker.process_job")
	result, err := c.Calculate(ctx, "+", "2", "3")
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	span.End()
	if result != "5" {
		t.Fatalf("result = %q, want 5", result)
	}
	sc := span.SpanContext()

	if len(gotTraceparent) < 35 || gotTraceparent[3:35] != sc.TraceID().String() {
		t.Fatalf("outgoing traceparent = %q, want the caller trace %s (the client must SEND the context)", gotTraceparent, sc.TraceID())
	}
	// The operator server span continues the injected context.
	var found bool
	for _, s := range rec.Ended() {
		if s.Name() != "POST /add" {
			continue
		}
		found = true
		if s.SpanContext().TraceID() != sc.TraceID() {
			t.Errorf("operator span trace = %s, want the caller trace %s", s.SpanContext().TraceID(), sc.TraceID())
		}
		if len(gotTraceparent) >= 55 && s.Parent().SpanID().String() != gotTraceparent[36:52] {
			t.Errorf("operator span parent = %s, want the injected span %s", s.Parent().SpanID(), gotTraceparent[36:52])
		}
	}
	if !found {
		t.Fatal("no POST /add server span recorded")
	}
}

func TestCalculateWithoutSpanSendsNoTraceparent(t *testing.T) {
	installClientTelemetry(t)

	var gotTraceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		New().ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL, srv.Client())

	if _, err := c.Calculate(context.Background(), "+", "2", "3"); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if gotTraceparent != "" {
		t.Errorf("traceparent = %q without a caller span, want no header (legacy path)", gotTraceparent)
	}
}
