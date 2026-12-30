package main

// Telemetry wiring contract for cmd/operator (TASK-34.12; FR-034;
// observability.md 11.4; AC #1). Implemented by smith on top of
// internal/telemetry; the pinned seam is:
//
//   - func setupTelemetry(ctx context.Context, getenv func(string) string, opts ...telemetry.Option) (func(context.Context) error, error)
//     // reads OTEL_EXPORTER_OTLP_ENDPOINT via getenv, calls
//     // telemetry.Setup and telemetry.SetupMetrics with
//     // ServiceName "operator" and forwards opts. The returned shutdown
//     // flushes both and is idempotent. An invalid endpoint fails startup.
//     // main() must call it before serving and defer the shutdown.
//
// The HTTP instrumentation itself is pinned at the real constructor
// operator.New() (internal/operator/telemetry_wiring_test.go). The test
// uses in-memory seams; no external collector is involved.

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// telemetryEnv turns a map into a getenv function.
func telemetryEnv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestSetupTelemetryOperator(t *testing.T) {
	ctx := context.Background()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	shutdown, err := setupTelemetry(ctx, telemetryEnv(map[string]string{}),
		telemetry.WithSpanRecorder(rec), telemetry.WithManualReader(reader))
	if err != nil {
		t.Fatalf("setupTelemetry with empty endpoint = %v, want nil (in-process)", err)
	}
	t.Cleanup(func() {
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})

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
			if string(kv.Key) == "service.name" && kv.Value.AsString() == "operator" {
				named = true
			}
		}
	}
	if !named {
		t.Fatal("no flushed probe span with service.name=operator; Setup is not wired")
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

	if _, err := setupTelemetry(ctx, telemetryEnv(map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "not a url"})); err == nil {
		t.Error("setupTelemetry with invalid endpoint = nil error, want startup failure")
	}
}
