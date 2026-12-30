package telemetry

// Contract tests for the gRPC interceptors (TASK-34.12; observability.md
// 11.2, FR-034). The pinned seam is:
//
//   - func UnaryServerInterceptor() grpc.UnaryServerInterceptor
//     // extracts the W3C trace context from the incoming gRPC metadata
//     // via the global propagator and starts a SERVER span named after
//     // the full method (e.g. "/grpcapi.Calculator/SubmitCalculation")
//     // as its child; without traceparent it starts a root trace.
//   - func UnaryClientInterceptor() grpc.UnaryClientInterceptor
//     // starts a CLIENT span named after the full method as a child of
//     // the caller's span and injects the W3C traceparent into the
//     // outgoing gRPC metadata.
//
// Together they connect the frontend and backend hops into one trace.
// The tests run over bufconn with an in-memory span recorder; no external
// service or collector is involved.

import (
	"context"
	"net"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// telemetryCalcFake is a CalculatorServer that records the server-side
// context and incoming metadata of the call.
type telemetryCalcFake struct {
	grpcapi.UnimplementedCalculatorServer
	ctx context.Context
	md  metadata.MD
}

func (f *telemetryCalcFake) SubmitCalculation(ctx context.Context, _ *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	f.ctx = ctx
	f.md, _ = metadata.FromIncomingContext(ctx)
	return &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "id-1"}, nil
}

// startBufconnPair serves fake with the server interceptor and dials it
// with the client interceptor over bufconn.
func startBufconnPair(t *testing.T, fake *telemetryCalcFake) grpcapi.CalculatorClient {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer(grpc.UnaryInterceptor(UnaryServerInterceptor()))
	grpcapi.RegisterCalculatorServer(srv, fake)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(UnaryClientInterceptor()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return grpcapi.NewCalculatorClient(conn)
}

// spanByKind returns the single ended span of the given kind.
func spanByKind(t *testing.T, rec interface {
	Ended() []sdktrace.ReadOnlySpan
}, kind trace.SpanKind) sdktrace.ReadOnlySpan {
	t.Helper()
	var found sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.SpanKind() == kind {
			if found != nil {
				t.Fatalf("multiple ended spans of kind %v", kind)
			}
			found = s
		}
	}
	if found == nil {
		t.Fatalf("no ended span of kind %v; ended %d spans", kind, len(rec.Ended()))
	}
	return found
}

func TestGRPCInterceptorsConnectClientAndServerSpans(t *testing.T) {
	rec, _ := startTelemetry(t, "frontend")
	fake := &telemetryCalcFake{}
	client := startBufconnPair(t, fake)

	ctx, parent := otel.Tracer("telemetry-test").Start(context.Background(), "frontend-request")
	resp, err := client.SubmitCalculation(ctx, &grpcapi.SubmitCalculationRequest{Operator: "+", Left: "2", Right: "3"})
	if err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}
	if resp.GetCalculationId() != "id-1" {
		t.Fatalf("calculation_id = %q, want id-1 (response passes through)", resp.GetCalculationId())
	}
	parent.End()

	parentSC := parent.SpanContext()
	clientSpan := spanByKind(t, rec, trace.SpanKindClient)
	serverSpan := spanByKind(t, rec, trace.SpanKindServer)

	if clientSpan.Name() != grpcapi.Calculator_SubmitCalculation_FullMethodName {
		t.Errorf("client span name = %q, want %q", clientSpan.Name(), grpcapi.Calculator_SubmitCalculation_FullMethodName)
	}
	if serverSpan.Name() != grpcapi.Calculator_SubmitCalculation_FullMethodName {
		t.Errorf("server span name = %q, want %q", serverSpan.Name(), grpcapi.Calculator_SubmitCalculation_FullMethodName)
	}
	if clientSpan.SpanContext().TraceID() != parentSC.TraceID() {
		t.Errorf("client span trace = %s, want the caller trace %s", clientSpan.SpanContext().TraceID(), parentSC.TraceID())
	}
	if clientSpan.Parent().SpanID() != parentSC.SpanID() {
		t.Errorf("client span parent = %s, want the caller span %s", clientSpan.Parent().SpanID(), parentSC.SpanID())
	}
	if serverSpan.SpanContext().TraceID() != parentSC.TraceID() {
		t.Errorf("server span trace = %s, want one connected trace %s", serverSpan.SpanContext().TraceID(), parentSC.TraceID())
	}
	if serverSpan.Parent().SpanID() != clientSpan.SpanContext().SpanID() {
		t.Errorf("server span parent = %s, want the client span %s (metadata propagation)", serverSpan.Parent().SpanID(), clientSpan.SpanContext().SpanID())
	}

	// The propagation must travel in the gRPC metadata as W3C traceparent.
	tps := fake.md.Get("traceparent")
	if len(tps) != 1 {
		t.Fatalf("incoming metadata traceparent = %v, want exactly one value", tps)
	}
	if !containsTraceID(tps[0], parentSC.TraceID().String()) {
		t.Errorf("metadata traceparent = %q, want the caller trace %s", tps[0], parentSC.TraceID())
	}
	// The handler context must carry the server span.
	handlerSC := trace.SpanFromContext(fake.ctx).SpanContext()
	if handlerSC.SpanID() != serverSpan.SpanContext().SpanID() {
		t.Errorf("handler span = %s, want the server span %s", handlerSC.SpanID(), serverSpan.SpanContext().SpanID())
	}
}

func TestGRPCInterceptorsStartRootTraceWithoutParent(t *testing.T) {
	rec, _ := startTelemetry(t, "frontend")
	fake := &telemetryCalcFake{}
	client := startBufconnPair(t, fake)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.SubmitCalculation(ctx, &grpcapi.SubmitCalculationRequest{Operator: "+", Left: "2", Right: "3"}); err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}

	clientSpan := spanByKind(t, rec, trace.SpanKindClient)
	serverSpan := spanByKind(t, rec, trace.SpanKindServer)
	if clientSpan.Parent().IsValid() {
		t.Errorf("client span parent = %v, want a root trace without a caller span", clientSpan.Parent())
	}
	if serverSpan.Parent().SpanID() != clientSpan.SpanContext().SpanID() {
		t.Errorf("server span parent = %s, want the client span %s", serverSpan.Parent().SpanID(), clientSpan.SpanContext().SpanID())
	}
	if serverSpan.SpanContext().TraceID() != clientSpan.SpanContext().TraceID() {
		t.Error("client and server spans are not in one trace")
	}
}

// containsTraceID reports whether the traceparent carries the trace ID.
func containsTraceID(traceparent, traceID string) bool {
	return len(traceparent) >= 55 && traceparent[3:35] == traceID
}
