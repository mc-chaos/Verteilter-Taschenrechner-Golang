package telemetry

// Contract tests for internal/telemetry (TASK-34.12; FR-034, NFR-005,
// US-010; ADR-008; docs/observability.md 11.1-11.9). Implemented by smith;
// the pinned seam is:
//
//   - type Config struct {
//         ServiceName string // resource attribute service.name
//         Endpoint    string // OTEL_EXPORTER_OTLP_ENDPOINT value; "" = in-process
//     }
//   - type Option // opaque, built only by the two constructors below
//   - func WithSpanRecorder(rec sdktrace.SpanRecorder) Option
//     // test seam for Setup: adds a synchronous (simple) span processor
//     // feeding rec, so ended spans are visible in rec immediately.
//   - func WithManualReader(reader *sdkmetric.ManualReader) Option
//     // test seam for SetupMetrics: adds reader to the meter provider so
//     // recorded metrics can be collected on demand.
//   - func Setup(ctx context.Context, cfg Config, opts ...Option) (shutdown func(context.Context) error, err error)
//     // Installs the global tracer provider (SDK, parent-based
//     // always-sample) and propagation.TraceContext{} as the global text
//     // map propagator. The resource carries service.name = cfg.ServiceName.
//   - func SetupMetrics(ctx context.Context, cfg Config, opts ...Option) (shutdown func(context.Context) error, err error)
//     // Installs the global meter provider with the same service.name
//     // resource.
//   - func Middleware(next http.Handler) http.Handler            // see middleware_test.go
//   - func UnaryServerInterceptor() grpc.UnaryServerInterceptor // see grpc_test.go
//   - func UnaryClientInterceptor() grpc.UnaryClientInterceptor // see grpc_test.go
//   - func LogAttrs(ctx context.Context) []slog.Attr             // see logs_test.go
//   - func RecordCalculation(ctx context.Context, status string)
//     // increments the counter calculations.total with attribute
//     // status ("done" or "error") via the global meter provider; a no-op
//     // while no provider is installed.
//   - func RecordDependencyHealth(ctx context.Context, dependency string, healthy bool)
//     // records the gauge dependency.health.status with attribute
//     // dependency ("backend", "postgresql", "redis") and value 1 when
//     // healthy, 0 otherwise; a no-op while no provider is installed.
//
// Endpoint behavior (observability.md 11.4), identical for Setup and
// SetupMetrics:
//
//   - Empty: no exporter is installed. Telemetry stays in-process: spans
//     are recording and metrics collectable; nothing leaves the process,
//     so shutdown succeeds even though no collector listens anywhere.
//   - "host:port" (e.g. "otel-collector:4318") and full http(s) URLs with
//     a host (e.g. "http://otel-collector:4318") are accepted. Setup does
//     not contact the collector; export is lazy over OTLP/HTTP.
//   - Anything else is a configuration error returned at startup — no
//     silent fallback to in-process mode. Invalid shapes include a URL
//     without host ("http://"), a non-http(s) scheme
//     ("ftp://collector:4318"), a bare host without port ("collector"),
//     a non-numeric port ("collector:http") and unparsable values
//     ("://bad", "not a url").
//
// The returned shutdown flushes pending telemetry and is idempotent:
// repeated calls return nil and never panic.
//
// Instruments (observability.md 11.9 plus the dependency health gauge
// required by TASK-34.12 AC #3):
//
//   - calculations.total      counter (monotonic int64), attribute status
//   - http.server.duration    histogram in seconds ("s"), attributes
//     method and route, with explicit bucket bounds so p50/p95/p99 are
//     computable from the buckets
//   - dependency.health.status gauge (int64), attribute dependency,
//     1 = healthy, 0 = unavailable
//
// All tests run without an external collector, using the in-memory
// recorder/reader seams above. No test uses t.Parallel: the SDK globals
// are process-wide state.

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	nooptrace "go.opentelemetry.io/otel/trace/noop"
)

// fixedTraceparent is the W3C trace context example used across the suite.
const fixedTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

const (
	fixedTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	fixedSpanID  = "00f067aa0ba902b7"
)

// startTelemetry installs Setup and SetupMetrics with the in-memory seams
// and restores the globals on cleanup.
func startTelemetry(t *testing.T, service string) (*tracetest.SpanRecorder, *sdkmetric.ManualReader) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	stopTraces, err := Setup(ctx, Config{ServiceName: service}, WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("Setup(%q) = %v, want nil", service, err)
	}
	stopMetrics, err := SetupMetrics(ctx, Config{ServiceName: service}, WithManualReader(reader))
	if err != nil {
		t.Fatalf("SetupMetrics(%q) = %v, want nil", service, err)
	}
	t.Cleanup(func() {
		_ = stopTraces(ctx)
		_ = stopMetrics(ctx)
		resetGlobals()
	})
	return rec, reader
}

// resetGlobals restores the no-op globals so a test cannot leak SDK state
// into the next one.
func resetGlobals() {
	otel.SetTracerProvider(nooptrace.NewTracerProvider())
	otel.SetMeterProvider(noopmetric.NewMeterProvider())
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
}

// collect reads the manual reader.
func collect(t *testing.T, reader *sdkmetric.ManualReader) metricdata.ResourceMetrics {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	return rm
}

// calculationCounts sums calculations.total data points per status.
func calculationCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	rm := collect(t, reader)
	counts := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "calculations.total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("calculations.total data = %T, want metricdata.Sum[int64]", m.Data)
			}
			if !sum.IsMonotonic {
				t.Error("calculations.total is not monotonic, want a counter")
			}
			for _, dp := range sum.DataPoints {
				v, ok := dp.Attributes.Value("status")
				if !ok {
					t.Fatal("calculations.total data point lacks the status attribute")
				}
				counts[v.AsString()] += dp.Value
			}
		}
	}
	return counts
}

// gaugeValues reads dependency.health.status data points per dependency.
func gaugeValues(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	rm := collect(t, reader)
	values := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "dependency.health.status" {
				continue
			}
			g, ok := m.Data.(metricdata.Gauge[int64])
			if !ok {
				t.Fatalf("dependency.health.status data = %T, want metricdata.Gauge[int64]", m.Data)
			}
			for _, dp := range g.DataPoints {
				v, ok := dp.Attributes.Value("dependency")
				if !ok {
					t.Fatal("dependency.health.status data point lacks the dependency attribute")
				}
				values[v.AsString()] = dp.Value
			}
		}
	}
	return values
}

// hasServiceName reports whether res carries service.name == want.
func hasServiceName(res interface{ Attributes() []attribute.KeyValue }, want string) bool {
	for _, kv := range res.Attributes() {
		if string(kv.Key) == "service.name" && kv.Value.AsString() == want {
			return true
		}
	}
	return false
}

// spanByName returns the single ended span with the given name.
func spanByName(t *testing.T, rec *tracetest.SpanRecorder, name string) sdktrace.ReadOnlySpan {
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

func TestSetupEmptyEndpointKeepsTelemetryInProcess(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	ctx := context.Background()
	shutdown, err := Setup(ctx, Config{ServiceName: "frontend"}, WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("Setup with empty endpoint = %v, want nil (in-process mode)", err)
	}
	t.Cleanup(resetGlobals)

	_, span := otel.Tracer("telemetry-test").Start(ctx, "in-process")
	if !span.IsRecording() {
		t.Error("span.IsRecording() = false with empty endpoint, want in-process recording")
	}
	sc := span.SpanContext()
	if !sc.IsValid() {
		t.Fatal("span context is invalid, want a sampled in-process span")
	}

	// The global propagator must be W3C TraceContext (observability.md 11.2).
	carrier := propagation.HeaderCarrier(http.Header{})
	otel.GetTextMapPropagator().Inject(trace.ContextWithSpan(ctx, span), carrier)
	tp := carrier.Get("traceparent")
	if !strings.Contains(tp, sc.TraceID().String()) {
		t.Errorf("injected traceparent %q does not carry trace ID %s", tp, sc.TraceID())
	}
	span.End()

	// No collector listens anywhere: shutdown must still succeed, proving
	// nothing was exported (observability.md 11.4, empty endpoint).
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown with empty endpoint = %v, want nil (no export attempted)", err)
	}
	ended := rec.Ended()
	if len(ended) != 1 || ended[0].Name() != "in-process" {
		t.Fatalf("ended spans = %d, want the flushed in-process span", len(ended))
	}
	if !hasServiceName(ended[0].Resource(), "frontend") {
		t.Error("span resource lacks service.name=frontend")
	}
	for i := 0; i < 2; i++ {
		if err := shutdown(ctx); err != nil {
			t.Fatalf("repeated shutdown #%d = %v, want nil (idempotent)", i+2, err)
		}
	}
}

func TestSetupAcceptsHostPortAndFullURL(t *testing.T) {
	cases := []struct{ name, endpoint string }{
		{"host:port", "otel-collector:4318"},
		{"full http URL", "http://otel-collector:4318"},
		{"full https URL", "https://otel-collector:4318"},
		{"loopback host:port", "127.0.0.1:4318"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			stopTraces, err := Setup(ctx, Config{ServiceName: "frontend", Endpoint: tc.endpoint})
			if err != nil {
				t.Fatalf("Setup(%q) = %v, want nil (no collector contact at startup)", tc.endpoint, err)
			}
			stopMetrics, err := SetupMetrics(ctx, Config{ServiceName: "frontend", Endpoint: tc.endpoint})
			if err != nil {
				t.Fatalf("SetupMetrics(%q) = %v, want nil", tc.endpoint, err)
			}
			// Nothing was recorded, so flushing has no payload; shutdown
			// must not panic. Export errors against the absent collector
			// are tolerated here — only startup validation is pinned.
			_ = stopTraces(ctx)
			_ = stopMetrics(ctx)
			resetGlobals()
		})
	}
}

func TestSetupRejectsInvalidEndpoint(t *testing.T) {
	cases := []struct{ name, endpoint string }{
		{"URL without host", "http://"},
		{"unsupported scheme", "ftp://collector:4318"},
		{"bare host without port", "collector"},
		{"non-numeric port", "collector:http"},
		{"unparsable scheme", "://bad"},
		{"spaces", "not a url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if _, err := Setup(ctx, Config{ServiceName: "frontend", Endpoint: tc.endpoint}); err == nil {
				t.Errorf("Setup(%q) = nil error, want a startup configuration error (no silent fallback)", tc.endpoint)
			}
			if _, err := SetupMetrics(ctx, Config{ServiceName: "frontend", Endpoint: tc.endpoint}); err == nil {
				t.Errorf("SetupMetrics(%q) = nil error, want a startup configuration error", tc.endpoint)
			}
			resetGlobals()
		})
	}
}

func TestSetupMetricsRecordsCalculationsInProcess(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	shutdown, err := SetupMetrics(ctx, Config{ServiceName: "result-worker"}, WithManualReader(reader))
	if err != nil {
		t.Fatalf("SetupMetrics with empty endpoint = %v, want nil", err)
	}
	t.Cleanup(resetGlobals)

	RecordCalculation(ctx, "done")
	RecordCalculation(ctx, "done")
	RecordCalculation(ctx, "error")

	counts := calculationCounts(t, reader)
	if counts["done"] != 2 || counts["error"] != 1 {
		t.Errorf("calculations.total = %v, want done=2 error=1", counts)
	}
	rm := collect(t, reader)
	if !hasServiceName(rm.Resource, "result-worker") {
		t.Error("metric resource lacks service.name=result-worker")
	}

	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown with empty endpoint = %v, want nil (no export attempted)", err)
	}
	for i := 0; i < 2; i++ {
		if err := shutdown(ctx); err != nil {
			t.Fatalf("repeated shutdown #%d = %v, want nil (idempotent)", i+2, err)
		}
	}
}

func TestRecordCalculationWithoutProviderIsNoOp(t *testing.T) {
	resetGlobals()
	// Must not panic and must not install anything by itself.
	RecordCalculation(context.Background(), "done")
	RecordDependencyHealth(context.Background(), "redis", true)
}
