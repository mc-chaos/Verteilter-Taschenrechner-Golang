package frontend

// These tests pin the gRPC submitter: it maps the backend's gRPC status codes
// onto the API's error types, propagates the owner from the session and carries
// the W3C trace context as gRPC metadata.

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// fakeCalcServer records the incoming request and metadata and returns a fixed
// response or status error.
type fakeCalcServer struct {
	grpcapi.UnimplementedCalculatorServer
	resp *grpcapi.SubmitCalculationResponse
	err  error
	got  *grpcapi.SubmitCalculationRequest
	md   metadata.MD
}

func (s *fakeCalcServer) SubmitCalculation(ctx context.Context, req *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	s.got = req
	s.md, _ = metadata.FromIncomingContext(ctx)
	return s.resp, s.err
}

// startGRPCSubmitter serves handler over an in-memory bufconn connection and
// returns a GRPCSubmitter wired to it.
func startGRPCSubmitter(t *testing.T, handler grpcapi.CalculatorServer) *GRPCSubmitter {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	grpcapi.RegisterCalculatorServer(srv, handler)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return NewGRPCSubmitter(conn)
}

func TestGRPCSubmitterSubmit(t *testing.T) {
	srv := &fakeCalcServer{resp: &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "calc-1"}}
	sub := startGRPCSubmitter(t, srv)

	id, err := sub.Submit(context.Background(), "+", "2", "3")
	if err != nil {
		t.Fatalf("Submit() error = %v, want nil", err)
	}
	if id != "calc-1" {
		t.Fatalf("Submit() id = %q, want %q", id, "calc-1")
	}
	if srv.got == nil || srv.got.Operator != "+" || srv.got.Left != "2" || srv.got.Right != "3" {
		t.Errorf("request = %+v, want operator + left 2 right 3", srv.got)
	}
}

func TestGRPCSubmitterInvalidArgumentIsInvalidInput(t *testing.T) {
	srv := &fakeCalcServer{err: status.Error(codes.InvalidArgument, "division by zero")}
	sub := startGRPCSubmitter(t, srv)

	_, err := sub.Submit(context.Background(), "/", "1", "0")
	if err == nil {
		t.Fatal("Submit() error = nil, want an error")
	}
	var invalid *api.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("Submit() error = %v, want api.InvalidInputError", err)
	}
	if invalid.Detail != "division by zero" {
		t.Fatalf("InvalidInputError.Detail = %q, want %q", invalid.Detail, "division by zero")
	}
}

func TestGRPCSubmitterResourceExhaustedIsOverload(t *testing.T) {
	srv := &fakeCalcServer{err: status.Error(codes.ResourceExhausted, "OVERLOADED: too many requests")}
	sub := startGRPCSubmitter(t, srv)

	_, err := sub.Submit(context.Background(), "+", "2", "3")
	if err == nil {
		t.Fatal("Submit() error = nil, want an error")
	}
	var overload *api.OverloadError
	if !errors.As(err, &overload) {
		t.Fatalf("Submit() error = %v, want api.OverloadError", err)
	}
}

func TestGRPCSubmitterInternalIsUpstream(t *testing.T) {
	srv := &fakeCalcServer{err: status.Error(codes.Internal, "cannot persist calculation")}
	sub := startGRPCSubmitter(t, srv)

	_, err := sub.Submit(context.Background(), "+", "2", "3")
	if err == nil {
		t.Fatal("Submit() error = nil, want an error")
	}
	var upstream *api.UpstreamError
	if !errors.As(err, &upstream) {
		t.Fatalf("Submit() error = %v, want api.UpstreamError", err)
	}
}

// TestGRPCSubmitterPropagatesOwner proves the submitter carries the signed-in
// user's sub and name in the gRPC request, mirroring the SOAP owner path.
func TestGRPCSubmitterPropagatesOwner(t *testing.T) {
	srv := &fakeCalcServer{resp: &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "calc-1"}}
	sub := startGRPCSubmitter(t, srv)

	ctx := sessionContext(t, auth.Session{Sub: "u1", Name: "Ada Lovelace", Role: "user"})
	if _, err := sub.Submit(ctx, "+", "1", "2"); err != nil {
		t.Fatalf("Submit() error = %v, want nil", err)
	}
	if srv.got == nil {
		t.Fatal("backend received no request")
	}
	if srv.got.OwnerSub != "u1" {
		t.Errorf("request OwnerSub = %q, want %q", srv.got.OwnerSub, "u1")
	}
	if srv.got.OwnerName != "Ada Lovelace" {
		t.Errorf("request OwnerName = %q, want %q", srv.got.OwnerName, "Ada Lovelace")
	}
}

// TestGRPCSubmitterInjectsTraceparent proves that Submit propagates the span in
// the context as gRPC metadata whose traceparent carries the current span's
// trace and span id.
func TestGRPCSubmitterInjectsTraceparent(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	srv := &fakeCalcServer{resp: &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "calc-1"}}
	sub := startGRPCSubmitter(t, srv)

	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(tracetest.NewSpanRecorder()))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	ctx, span := tp.Tracer("frontend-test").Start(context.Background(), "submit")
	defer span.End()
	wantTraceID := span.SpanContext().TraceID().String()
	wantSpanID := span.SpanContext().SpanID().String()

	if _, err := sub.Submit(ctx, "+", "2", "3"); err != nil {
		t.Fatalf("Submit() error = %v, want nil", err)
	}

	traceparents := srv.md.Get("traceparent")
	if len(traceparents) == 0 {
		t.Fatal("gRPC request carried no traceparent metadata")
	}
	parts := strings.Split(traceparents[0], "-")
	if len(parts) != 4 {
		t.Fatalf("traceparent = %q, want the 4-field W3C format", traceparents[0])
	}
	if parts[1] != wantTraceID {
		t.Errorf("traceparent trace id = %q, want %q", parts[1], wantTraceID)
	}
	if parts[2] != wantSpanID {
		t.Errorf("traceparent span id = %q, want %q", parts[2], wantSpanID)
	}
}
