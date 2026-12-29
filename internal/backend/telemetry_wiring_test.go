package backend

// Telemetry wiring contract for the backend (TASK-34.12; FR-034;
// observability.md 11.2, 11.9; AC #2/#3). Implemented by smith on top of
// internal/telemetry:
//
//   - NewGRPCServer installs telemetry.UnaryServerInterceptor(), so an
//     incoming SubmitCalculation whose gRPC metadata carries a W3C
//     traceparent continues that trace with a server span named after the
//     full method. This closes the frontend->backend gap in 11.2.
//   - NewHealthHandler records telemetry.RecordDependencyHealth for
//     "postgresql" and "redis" (gauge dependency.health.status, 1 healthy,
//     0 unavailable) on every request, without changing the pinned
//     200/503 behavior.
//   - cmd/backend wraps the health handler with telemetry.Middleware and
//     reads OTEL_EXPORTER_OTLP_ENDPOINT at startup (pinned in
//     cmd/backend/telemetry_wiring_test.go).
//
// The tests run an in-process gRPC server on loopback and an in-memory
// span recorder / manual reader; no external collector is involved.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/metadata"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	wiringTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	wiringTraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	wiringSpanID      = "00f067aa0ba902b7"
)

// installBackendTelemetry installs Setup and SetupMetrics with in-memory
// seams and restores the globals on cleanup.
func installBackendTelemetry(t *testing.T) (*tracetest.SpanRecorder, *sdkmetric.ManualReader) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	stopTraces, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "backend"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	stopMetrics, err := telemetry.SetupMetrics(ctx, telemetry.Config{ServiceName: "backend"}, telemetry.WithManualReader(reader))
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
	return rec, reader
}

// captureCalc records the handler context of the call.
type captureCalc struct {
	grpcapi.UnimplementedCalculatorServer
	ctx context.Context
}

func (c *captureCalc) SubmitCalculation(ctx context.Context, _ *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	c.ctx = ctx
	return &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "id-1"}, nil
}

func TestNewGRPCServerExtractsTraceparentFromMetadata(t *testing.T) {
	rec, _ := installBackendTelemetry(t)
	fake := &captureCalc{}
	srv, lis := startInsecureServer(t, fake)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	serveAsync(srv, lis, ctx)
	client := dialInsecure(t, lis.Addr().String())

	// The client sends only the traceparent metadata — no client
	// interceptor is involved, isolating the server-side extraction.
	callCtx, timeout := context.WithTimeout(
		metadata.AppendToOutgoingContext(ctx, "traceparent", wiringTraceparent), 5*time.Second)
	defer timeout()
	if _, err := client.SubmitCalculation(callCtx, submitRequest("+", "2", "3")); err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}

	var serverSpanFound bool
	for _, s := range rec.Ended() {
		if s.Name() != grpcapi.Calculator_SubmitCalculation_FullMethodName {
			continue
		}
		serverSpanFound = true
		if s.SpanContext().TraceID().String() != wiringTraceID {
			t.Errorf("server span trace = %s, want %s from the metadata traceparent", s.SpanContext().TraceID(), wiringTraceID)
		}
		if s.Parent().SpanID().String() != wiringSpanID {
			t.Errorf("server span parent = %s, want the remote span %s", s.Parent().SpanID(), wiringSpanID)
		}
	}
	if !serverSpanFound {
		t.Fatalf("NewGRPCServer produced no span for %s; the unary server interceptor is not wired", grpcapi.Calculator_SubmitCalculation_FullMethodName)
	}
}

func TestNewHealthHandlerRecordsDependencyHealth(t *testing.T) {
	ok := checkerFunc(func(context.Context) error { return nil })
	down := checkerFunc(func(context.Context) error { return errors.New("connection refused") })

	cases := []struct {
		name              string
		postgres, redis   Checker
		wantStatus        int
		wantPG, wantRedis int64
	}{
		{"both healthy", ok, ok, http.StatusOK, 1, 1},
		{"redis down", ok, down, http.StatusServiceUnavailable, 1, 0},
		{"postgres down", down, ok, http.StatusServiceUnavailable, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, reader := installBackendTelemetry(t)
			rec := httptest.NewRecorder()
			NewHealthHandler(tc.postgres, tc.redis).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
			if rec.Code != tc.wantStatus {
				t.Errorf("health status = %d, want %d unchanged", rec.Code, tc.wantStatus)
			}

			var rm metricdata.ResourceMetrics
			if err := reader.Collect(context.Background(), &rm); err != nil {
				t.Fatalf("Collect: %v", err)
			}
			got := map[string]int64{}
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
							t.Fatal("data point lacks the dependency attribute")
						}
						got[v.AsString()] = dp.Value
					}
				}
			}
			if got["postgresql"] != tc.wantPG || got["redis"] != tc.wantRedis {
				t.Errorf("dependency.health.status = %v, want postgresql=%d redis=%d", got, tc.wantPG, tc.wantRedis)
			}
		})
	}
}
