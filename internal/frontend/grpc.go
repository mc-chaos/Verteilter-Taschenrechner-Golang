package frontend

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// GRPCSubmitter submits calculations to the backend over gRPC.
type GRPCSubmitter struct {
	client grpcapi.CalculatorClient
}

// NewGRPCSubmitter builds a Submitter from an established gRPC connection.
func NewGRPCSubmitter(conn *grpc.ClientConn) *GRPCSubmitter {
	return &GRPCSubmitter{client: grpcapi.NewCalculatorClient(conn)}
}

// Submit sends one calculation and returns the backend's calculation ID. A
// session in ctx identifies the owner, which travels with the request so the
// backend persists the row under that user. The W3C trace context is injected
// as gRPC metadata.
func (s *GRPCSubmitter) Submit(ctx context.Context, operator, left, right string) (string, error) {
	req := &grpcapi.SubmitCalculationRequest{Operator: operator, Left: left, Right: right}
	if sess, ok := auth.SessionFrom(ctx); ok {
		req.OwnerSub = sess.Sub
		req.OwnerName = sess.Name
	}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	ctx = metadata.NewOutgoingContext(ctx, metadata.New(carrier))

	resp, err := s.client.SubmitCalculation(ctx, req)
	if err != nil {
		return "", translateGRPCError(err)
	}
	if !resp.Accepted {
		return "", fmt.Errorf("frontend: submit: calculation not accepted")
	}
	return resp.CalculationId, nil
}

// translateGRPCError maps the backend's gRPC status onto the API error types
// writeDependencyError understands.
func translateGRPCError(err error) error {
	s, _ := status.FromError(err)
	detail := s.Message()
	var mapped error
	switch s.Code() {
	case codes.InvalidArgument:
		mapped = &api.InvalidInputError{Detail: detail}
	case codes.ResourceExhausted:
		mapped = &api.OverloadError{Detail: detail}
	default:
		mapped = &api.UpstreamError{Detail: detail}
	}
	return fmt.Errorf("frontend: submit: %w", mapped)
}
