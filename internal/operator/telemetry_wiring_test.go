package operator

// Telemetry wiring contract for the operator service (TASK-34.12; FR-034;
// observability.md 11.1-11.2; AC #2/#3). Implemented by smith on top of
// internal/telemetry:
//
//   - New() returns the arithmetic mux wrapped in telemetry.Middleware,
//     so cmd/operator is instrumented without further wiring: an incoming
//     traceparent is continued, the response carries X-Trace-Id and
//     traceparent, and status/body/error codes pass through unchanged.
//
// The test uses an in-memory span recorder; no external collector is
// involved.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	operatorTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	operatorTraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	operatorSpanID      = "00f067aa0ba902b7"
)

func TestNewContinuesTraceAndExposesTraceHeaders(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	stopTraces, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "operator"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	stopMetrics, err := telemetry.SetupMetrics(ctx, telemetry.Config{ServiceName: "operator"}, telemetry.WithManualReader(reader))
	if err != nil {
		t.Fatalf("telemetry.SetupMetrics: %v", err)
	}
	t.Cleanup(func() {
		_ = stopTraces(ctx)
		_ = stopMetrics(ctx)
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})

	req := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(`{"left":"2","right":"3"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", operatorTraceparent)
	resp := httptest.NewRecorder()
	New().ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 unchanged", resp.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["result"] != "5" {
		t.Errorf("result = %q, want 5 (response passes through)", body["result"])
	}
	if got := resp.Header().Get("X-Trace-Id"); got != operatorTraceID {
		t.Errorf("X-Trace-Id = %q, want %s", got, operatorTraceID)
	}
	if resp.Header().Get("traceparent") == "" {
		t.Error("response lacks the traceparent header")
	}

	var found bool
	for _, s := range rec.Ended() {
		if s.Name() != "POST /add" {
			continue
		}
		found = true
		if s.SpanContext().TraceID().String() != operatorTraceID {
			t.Errorf("span trace = %s, want %s", s.SpanContext().TraceID(), operatorTraceID)
		}
		if s.Parent().SpanID().String() != operatorSpanID {
			t.Errorf("span parent = %s, want the incoming span %s", s.Parent().SpanID(), operatorSpanID)
		}
	}
	if !found {
		t.Fatal("operator.New() produced no POST /add span; the handler is not wrapped in telemetry.Middleware")
	}
}

func TestNewPassesErrorResponsesThrough(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	ctx := context.Background()
	stopTraces, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "operator"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = stopTraces(ctx)
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})

	resp := httptest.NewRecorder()
	New().ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/add", nil))
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 unchanged", resp.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	if body["code"] != "METHOD_NOT_ALLOWED" {
		t.Errorf("error code = %q, want METHOD_NOT_ALLOWED verbatim", body["code"])
	}
}
