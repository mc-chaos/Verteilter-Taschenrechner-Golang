package backend

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// Service serves the gRPC Calculator API on top of the same handler logic as
// the SOAP endpoint: validation, the limiter and Save-before-Publish are
// shared via submitCalculation.
type Service struct {
	grpcapi.UnimplementedCalculatorServer
	deps Deps
}

// NewService builds a gRPC Calculator service from deps. A nil limiter means
// DefaultCapacity, mirroring New.
func NewService(deps Deps) *Service {
	if deps.Limiter == nil {
		deps.Limiter = &Limiter{
			MaxConcurrent: DefaultCapacity.MaxConcurrent,
			MaxWaiting:    DefaultCapacity.MaxWaiting,
		}
	}
	return &Service{deps: deps}
}

// SubmitCalculation implements grpcapi.CalculatorServer.
func (s *Service) SubmitCalculation(ctx context.Context, req *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	c, err := submitCalculation(ctx, s.deps, req.Operator, req.Left, req.Right, req.OwnerSub, req.OwnerName)
	if err != nil {
		return nil, grpcStatus(err.(*submitError))
	}
	return &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: c.ID}, nil
}

// grpcStatus maps a *submitError onto the gRPC status code the frontend
// translates back into API errors.
func grpcStatus(se *submitError) error {
	switch se.code {
	case codeInvalid:
		return status.Error(codes.InvalidArgument, se.detail)
	case codeOverloaded:
		return status.Error(codes.ResourceExhausted, se.detail)
	case codeCancelled:
		return status.Error(codes.Canceled, se.detail)
	default:
		return status.Error(codes.Internal, se.detail)
	}
}
