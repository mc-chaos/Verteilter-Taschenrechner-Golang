package telemetry

// Ablage-Hinweis: Go-Tests liegen neben dem Code. Die Rolle prover darf
// `internal/*_test.go` schreiben (docs/agents.md, Rollentabelle), aber keinen
// Produktcode unter `internal/`.

import (
	"context"
	"math"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// Vertrag:
//
//	func SetupMetrics(ctx context.Context, serviceName, otlpEndpoint string) (shutdown func(context.Context) error, meter metric.Meter, err error)
//	type Metrics struct {
//	    Calculations    metric.Int64Counter
//	    RequestDuration metric.Float64Histogram
//	}
//	func NewMetrics(meter metric.Meter) (*Metrics, error)
//	func (m *Metrics) RecordCalculation(ctx context.Context, status string)
//	func (m *Metrics) RecordRequest(ctx context.Context, method, route string, seconds float64)
//
// Festgelegtes Verhalten für einen kaputten Endpoint (Fall 4): SetupMetrics
// gibt einen Fehler zurück – wie telemetry.Setup, das einen ungültigen
// OTLP-Endpoint nicht still in "kein Export" verwandelt. Ein noop-Meter wäre
// die zweite mögliche Wahl; hier ist bewusst die Fehler-Variante fixiert.

func findMetric(t *testing.T, rm metricdata.ResourceMetrics, name string) metricdata.Metrics {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				return m
			}
		}
	}
	t.Fatalf("metric %q not found in collected data", name)
	return metricdata.Metrics{}
}

func attrString(t *testing.T, set attribute.Set, key string) string {
	t.Helper()
	v, ok := set.Value(attribute.Key(key))
	if !ok {
		t.Fatalf("attribute %q missing in %v", key, set.ToSlice())
	}
	return v.AsString()
}

func TestSetupMetricsWithEmptyEndpoint(t *testing.T) {
	shutdown, meter, err := SetupMetrics(context.Background(), "calc-api", "")
	if err != nil {
		t.Fatalf("SetupMetrics with empty endpoint: unexpected error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("SetupMetrics with empty endpoint returned a nil shutdown function")
	}
	if meter == nil {
		t.Fatal("SetupMetrics with empty endpoint returned a nil Meter")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("first shutdown: unexpected error: %v", err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("second shutdown: unexpected error: %v", err)
	}
}

func TestRecordCalculationCountsByStatus(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	m, err := NewMetrics(provider.Meter("telemetry-test"))
	if err != nil {
		t.Fatalf("NewMetrics: unexpected error: %v", err)
	}
	m.RecordCalculation(context.Background(), "done")

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	sum, ok := findMetric(t, rm, "calculations.total").Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("calculations.total: got %T, want metricdata.Sum[int64]", findMetric(t, rm, "calculations.total").Data)
	}
	if len(sum.DataPoints) != 1 {
		t.Fatalf("calculations.total: got %d data points, want 1", len(sum.DataPoints))
	}
	dp := sum.DataPoints[0]
	if got := attrString(t, dp.Attributes, "status"); got != "done" {
		t.Fatalf("calculations.total status = %q, want %q", got, "done")
	}
	if dp.Value != 1 {
		t.Fatalf("calculations.total value = %d, want 1", dp.Value)
	}
}

func TestRecordRequestObservesHistogram(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	m, err := NewMetrics(provider.Meter("telemetry-test"))
	if err != nil {
		t.Fatalf("NewMetrics: unexpected error: %v", err)
	}
	m.RecordRequest(context.Background(), "GET", "/api/health", 0.02)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	data := findMetric(t, rm, "http.server.duration").Data
	hist, ok := data.(metricdata.Histogram[float64])
	if !ok {
		t.Fatalf("http.server.duration: got %T, want metricdata.Histogram[float64]", data)
	}
	if len(hist.DataPoints) != 1 {
		t.Fatalf("http.server.duration: got %d data points, want 1", len(hist.DataPoints))
	}
	dp := hist.DataPoints[0]
	if got := attrString(t, dp.Attributes, "method"); got != "GET" {
		t.Fatalf("http.server.duration method = %q, want %q", got, "GET")
	}
	if got := attrString(t, dp.Attributes, "route"); got != "/api/health" {
		t.Fatalf("http.server.duration route = %q, want %q", got, "/api/health")
	}
	if dp.Count != 1 {
		t.Fatalf("http.server.duration count = %d, want 1", dp.Count)
	}
	if math.Abs(dp.Sum-0.02) > 1e-9 {
		t.Fatalf("http.server.duration sum = %v, want 0.02", dp.Sum)
	}
}

func TestSetupMetricsRejectsInvalidEndpoint(t *testing.T) {
	// Festgelegtes Verhalten: ein ungültiger Endpoint ist ein Fehler, kein
	// stiller Fallback auf einen noop-Meter.
	shutdown, _, err := SetupMetrics(context.Background(), "calc-api", "not-a-host-port")
	if err == nil {
		t.Fatal("SetupMetrics with invalid endpoint: got nil error, want a configuration error")
	}
	if shutdown != nil {
		_ = shutdown(context.Background())
	}
}
