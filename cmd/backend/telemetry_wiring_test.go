package main

// Telemetry wiring contract for cmd/backend (TASK-34.12; FR-034, NFR-005;
// observability.md 11.1-11.4; AC #1-#3). Implemented by smith on top of
// internal/telemetry; the pinned seams are:
//
//   - func setupTelemetry(ctx context.Context, getenv func(string) string, opts ...telemetry.Option) (func(context.Context) error, error)
//     // reads OTEL_EXPORTER_OTLP_ENDPOINT via getenv, calls
//     // telemetry.Setup and telemetry.SetupMetrics with
//     // ServiceName "backend" and forwards opts. The returned shutdown
//     // flushes both and is idempotent. An invalid endpoint fails startup.
//     // main() must call it before serving and defer the shutdown.
//   - func newHealthHandler(postgres, redis backend.Checker) http.Handler
//     // returns telemetry.Middleware(backend.NewHealthHandler(postgres, redis));
//     // main() serves it on :8081.
//
// The tests use in-memory recorder/reader seams; no external collector,
// PostgreSQL or Redis is involved.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// resetBackendGlobals restores the no-op telemetry globals.
func resetBackendGlobals() {
	otel.SetTracerProvider(nooptrace.NewTracerProvider())
	otel.SetMeterProvider(noopmetric.NewMeterProvider())
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
}

// telemetryChecker is a scripted backend.Checker.
type telemetryChecker struct{ err error }

func (c telemetryChecker) Check(context.Context) error { return c.err }

// The fake must satisfy the real seam newHealthHandler accepts.
var _ backend.Checker = telemetryChecker{}

func TestSetupTelemetryBackend(t *testing.T) {
	ctx := context.Background()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	shutdown, err := setupTelemetry(ctx, envFrom(map[string]string{"PG_DSN": testDSN}),
		telemetry.WithSpanRecorder(rec), telemetry.WithManualReader(reader))
	if err != nil {
		t.Fatalf("setupTelemetry with empty endpoint = %v, want nil (in-process)", err)
	}
	t.Cleanup(resetBackendGlobals)

	_, span := otel.Tracer("probe").Start(ctx, "probe")
	span.End()
	telemetry.RecordCalculation(ctx, "done")

	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown = %v, want nil (flush, no collector needed)", err)
	}
	var named bool
	for _, s := range rec.Ended() {
		if s.Name() != "probe" {
			continue
		}
		for _, kv := range s.Resource().Attributes() {
			if string(kv.Key) == "service.name" && kv.Value.AsString() == "backend" {
				named = true
			}
		}
	}
	if !named {
		t.Fatal("no flushed probe span with service.name=backend; Setup is not wired")
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	var done int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "calculations.total" {
				if sum, ok := m.Data.(metricdata.Sum[int64]); ok {
					for _, dp := range sum.DataPoints {
						if v, ok := dp.Attributes.Value("status"); ok && v.AsString() == "done" {
							done += dp.Value
						}
					}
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

func TestNewHealthHandlerWrapsWithTelemetry(t *testing.T) {
	ctx := context.Background()
	rec := tracetest.NewSpanRecorder()
	shutdown, err := setupTelemetry(ctx, envFrom(map[string]string{}), telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("setupTelemetry: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		resetBackendGlobals()
	})

	ok := telemetryChecker{}
	down := telemetryChecker{err: errors.New("connection refused")}

	resp := httptest.NewRecorder()
	newHealthHandler(ok, ok).ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/health", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("healthy status = %d, want 200 unchanged", resp.Code)
	}
	if got := resp.Header().Get("X-Trace-Id"); len(got) != 32 {
		t.Errorf("X-Trace-Id = %q, want a 32-hex trace ID", got)
	}
	if resp.Header().Get("traceparent") == "" {
		t.Error("health response lacks the traceparent header")
	}

	resp2 := httptest.NewRecorder()
	newHealthHandler(ok, down).ServeHTTP(resp2, httptest.NewRequest(http.MethodGet, "/health", nil))
	if resp2.Code != http.StatusServiceUnavailable {
		t.Fatalf("degraded status = %d, want 503 unchanged", resp2.Code)
	}
	if resp2.Body.String() != "service unavailable\n" {
		t.Errorf("degraded body = %q, want \"service unavailable\\n\" verbatim", resp2.Body.String())
	}
	var found bool
	for _, s := range rec.Ended() {
		if s.Name() != "GET /health" {
			continue
		}
		var status string
		for _, kv := range s.Attributes() {
			if string(kv.Key) == "http.response.status_code" {
				status = kv.Value.String()
			}
		}
		if status == "503" {
			found = true
			if s.Status().Code != codes.Error {
				t.Errorf("span status for 503 = %v, want error", s.Status().Code)
			}
		}
		if status == "200" && s.Status().Code == codes.Error {
			t.Error("span status for 200 = error, want not-error")
		}
	}
	if !found {
		t.Fatal("newHealthHandler produced no GET /health span; the handler is not wrapped in telemetry.Middleware")
	}
}
