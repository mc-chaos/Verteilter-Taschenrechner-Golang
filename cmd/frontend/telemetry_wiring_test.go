package main

// Telemetry wiring contract for cmd/frontend (TASK-34.12; FR-034,
// NFR-005; observability.md 11.1-11.4, 11.9; AC #1-#3). Implemented by
// smith on top of internal/telemetry; the pinned seams are:
//
//   - func setupTelemetry(ctx context.Context, getenv func(string) string, opts ...telemetry.Option) (func(context.Context) error, error)
//     // reads OTEL_EXPORTER_OTLP_ENDPOINT via getenv, calls
//     // telemetry.Setup and telemetry.SetupMetrics with
//     // ServiceName "frontend" and forwards opts. The returned shutdown
//     // flushes both and is idempotent. An invalid endpoint fails startup.
//     // main() must call it before serving and defer the shutdown.
//   - func newHTTPHandler(d api.Deps) http.Handler
//     // returns telemetry.Middleware(api.NewRouter(d)); main() serves it.
//
// The tests use in-memory recorder/reader seams; no external collector,
// PostgreSQL, Redis or backend is involved.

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
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	feTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	feTraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	feSpanID      = "00f067aa0ba902b7"
)

// resetFrontendGlobals restores the no-op telemetry globals.
func resetFrontendGlobals() {
	otel.SetTracerProvider(nooptrace.NewTracerProvider())
	otel.SetMeterProvider(noopmetric.NewMeterProvider())
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
}

func TestSetupTelemetryFrontend(t *testing.T) {
	ctx := context.Background()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	shutdown, err := setupTelemetry(ctx, envFrom(map[string]string{}),
		telemetry.WithSpanRecorder(rec), telemetry.WithManualReader(reader))
	if err != nil {
		t.Fatalf("setupTelemetry with empty endpoint = %v, want nil (in-process)", err)
	}
	t.Cleanup(resetFrontendGlobals)

	_, span := otel.Tracer("probe").Start(ctx, "probe")
	span.End()
	telemetry.RecordCalculation(ctx, "done")

	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown = %v, want nil (flush, no collector needed)", err)
	}
	var probed bool
	for _, s := range rec.Ended() {
		if s.Name() != "probe" {
			continue
		}
		probed = true
		var named bool
		for _, kv := range s.Resource().Attributes() {
			if string(kv.Key) == "service.name" && kv.Value.AsString() == "frontend" {
				named = true
			}
		}
		if !named {
			t.Error("span resource lacks service.name=frontend")
		}
	}
	if !probed {
		t.Fatal("setupTelemetry did not install a recording tracer provider")
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	var done int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "calculations.total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("calculations.total data = %T, want Sum[int64]", m.Data)
			}
			for _, dp := range sum.DataPoints {
				if v, ok := dp.Attributes.Value("status"); ok && v.AsString() == "done" {
					done += dp.Value
				}
			}
		}
	}
	if done != 1 {
		t.Errorf("calculations.total[done] = %d, want 1 (setupTelemetry must call SetupMetrics)", done)
	}
	for i := 0; i < 2; i++ {
		if err := shutdown(ctx); err != nil {
			t.Fatalf("repeated shutdown #%d = %v, want nil (idempotent)", i+2, err)
		}
	}

	if _, err := setupTelemetry(ctx, envFrom(map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "not a url"})); err == nil {
		t.Error("setupTelemetry with invalid endpoint = nil error, want startup failure")
	}
}

// telemetrySession is a scripted api.Session.
type telemetrySession struct{ err error }

func (s telemetrySession) Identity(*http.Request) (api.Identity, error) {
	if s.err != nil {
		return api.Identity{}, s.err
	}
	return api.Identity{Sub: "sub-1", Name: "Alice", Role: "user"}, nil
}

// telemetrySubmitter accepts every submission with a fixed ID.
type telemetrySubmitter struct{}

func (telemetrySubmitter) Submit(context.Context, frontend.SubmitRequest) (string, error) {
	return "id-1", nil
}

func TestNewHTTPHandlerWrapsRouterWithTelemetry(t *testing.T) {
	ctx := context.Background()
	rec := tracetest.NewSpanRecorder()
	shutdown, err := setupTelemetry(ctx, envFrom(map[string]string{}), telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("setupTelemetry: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		resetFrontendGlobals()
	})

	h := newHTTPHandler(api.Deps{Session: telemetrySession{}, Submitter: telemetrySubmitter{}})

	req := httptest.NewRequest(http.MethodPost, "/api/calculate", strings.NewReader(`{"operator":"+","left":"2","right":"3"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", feTraceparent)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)

	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 unchanged", resp.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["calculation_id"] != "id-1" {
		t.Errorf("calculation_id = %q, want id-1", body["calculation_id"])
	}
	if got := resp.Header().Get("X-Trace-Id"); got != feTraceID {
		t.Errorf("X-Trace-Id = %q, want %s (WebUI data-trace-id adoption)", got, feTraceID)
	}
	if resp.Header().Get("traceparent") == "" {
		t.Error("response lacks the traceparent header")
	}
	var found bool
	for _, s := range rec.Ended() {
		if s.Name() != "POST /api/calculate" {
			continue
		}
		found = true
		if s.Parent().SpanID().String() != feSpanID {
			t.Errorf("span parent = %s, want the incoming span %s", s.Parent().SpanID(), feSpanID)
		}
	}
	if !found {
		t.Fatal("newHTTPHandler produced no POST /api/calculate span; the router is not wrapped in telemetry.Middleware")
	}

	// Error codes pass through unchanged, with trace headers still set.
	unauth := newHTTPHandler(api.Deps{Session: telemetrySession{err: api.ErrNoSession}})
	req2 := httptest.NewRequest(http.MethodPost, "/api/calculate", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	resp2 := httptest.NewRecorder()
	unauth.ServeHTTP(resp2, req2)
	if resp2.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401 unchanged", resp2.Code)
	}
	var errBody map[string]string
	if err := json.Unmarshal(resp2.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	if errBody["code"] != "UNAUTHENTICATED" || errBody["detail"] != "unauthenticated" {
		t.Errorf("error body = %v, want code=UNAUTHENTICATED detail=unauthenticated verbatim", errBody)
	}
	if resp2.Header().Get("X-Trace-Id") == "" {
		t.Error("401 response lacks X-Trace-Id")
	}
}
