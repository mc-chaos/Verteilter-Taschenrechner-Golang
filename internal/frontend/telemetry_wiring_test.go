package frontend

// Telemetry wiring contract for the frontend gRPC client (TASK-34.12;
// FR-034; observability.md 11.2; AC #2). Implemented by smith on top of
// internal/telemetry:
//
//   - DialBackend installs telemetry.UnaryClientInterceptor() on the
//     connection, so Submit inside a caller span starts a client span
//     named "/grpcapi.Calculator/SubmitCalculation" and injects the W3C
//     traceparent into the outgoing gRPC metadata. Together with the
//     backend server interceptor this connects the frontend and backend
//     hops into one trace per calculation.
//
// The test runs a real in-process TLS gRPC server (certificates from
// backend.GenerateCertificates, as in grpc_test.go) and an in-memory span
// recorder; no external collector is involved.

import (
	"context"
	"net"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	nooptrace "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// telemetryCaptureCalc records the incoming metadata of the call.
type telemetryCaptureCalc struct {
	grpcapi.UnimplementedCalculatorServer
	md metadata.MD
}

func (c *telemetryCaptureCalc) SubmitCalculation(ctx context.Context, _ *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	c.md, _ = metadata.FromIncomingContext(ctx)
	return &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: testCalcID}, nil
}

// startTelemetryBackend serves fake over TLS on loopback without any
// interceptor, isolating the client-side injection.
func startTelemetryBackend(t *testing.T, fake *telemetryCaptureCalc) (addr, caPath string) {
	t.Helper()
	certPath, keyPath, caPath := generateTLS(t, "backend")
	tlsCfg, err := backend.LoadServerTLS(certPath, keyPath)
	if err != nil {
		t.Fatalf("LoadServerTLS: %v", err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(tlsCfg)))
	grpcapi.RegisterCalculatorServer(srv, fake)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String(), caPath
}

func TestDialBackendInjectsTraceparentAndStartsClientSpan(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	stopTraces, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "frontend"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	stopMetrics, err := telemetry.SetupMetrics(ctx, telemetry.Config{ServiceName: "frontend"}, telemetry.WithManualReader(reader))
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

	fake := &telemetryCaptureCalc{}
	addr, caPath := startTelemetryBackend(t, fake)
	c := dialBackend(t, addr, caPath, "backend")

	callCtx, parent := otel.Tracer("frontend-test").Start(ctx, "POST /api/calculate")
	timeout, cancel := context.WithTimeout(callCtx, 5*time.Second)
	defer cancel()
	id, err := c.Submit(timeout, SubmitRequest{Operator: "+", Left: "2", Right: "3"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if id != testCalcID {
		t.Fatalf("calculation_id = %q, want %q unchanged", id, testCalcID)
	}
	parent.End()

	parentSC := parent.SpanContext()
	tps := fake.md.Get("traceparent")
	if len(tps) != 1 {
		t.Fatalf("outgoing metadata traceparent = %v, want exactly one injected value", tps)
	}
	if len(tps[0]) < 35 || tps[0][3:35] != parentSC.TraceID().String() {
		t.Errorf("metadata traceparent = %q, want the caller trace %s", tps[0], parentSC.TraceID())
	}

	var clientSpanFound bool
	for _, s := range rec.Ended() {
		if s.SpanKind() != trace.SpanKindClient || s.Name() != grpcapi.Calculator_SubmitCalculation_FullMethodName {
			continue
		}
		clientSpanFound = true
		if s.SpanContext().TraceID() != parentSC.TraceID() {
			t.Errorf("client span trace = %s, want the caller trace %s", s.SpanContext().TraceID(), parentSC.TraceID())
		}
		if s.Parent().SpanID() != parentSC.SpanID() {
			t.Errorf("client span parent = %s, want the caller span %s", s.Parent().SpanID(), parentSC.SpanID())
		}
	}
	if !clientSpanFound {
		t.Fatal("DialBackend produced no client span; the unary client interceptor is not wired")
	}
}
