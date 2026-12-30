package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// Store persists a calculation. store.Postgres implements it directly.
type Store interface {
	Save(ctx context.Context, c store.Calculation) error
}

// Publisher appends a stream entry. cmd/backend adapts stream.Client.Add.
type Publisher interface {
	Publish(ctx context.Context, stream string, values map[string]string) error
}

// Service is the gRPC Calculator implementation for the backend. It validates
// a submission, persists it as pending and queues the job in this order.
type Service struct {
	grpcapi.UnimplementedCalculatorServer

	store      Store
	publisher  Publisher
	streamName string
	lim        *Limiter
}

// NewService wires a Service against the given store, publisher, target stream
// and backpressure limiter.
func NewService(s Store, p Publisher, streamName string, lim *Limiter) *Service {
	return &Service{store: s, publisher: p, streamName: streamName, lim: lim}
}

// SubmitCalculation validates the request, persists a pending row and queues
// the job. Validation happens before any side effect (including limiter
// acquisition). Invalid input maps to InvalidArgument, a saturated limiter to
// ResourceExhausted and store/publish failures to Internal.
func (svc *Service) SubmitCalculation(ctx context.Context, req *grpcapi.SubmitCalculationRequest) (*grpcapi.SubmitCalculationResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "backend: missing request")
	}
	if err := validate(req.GetOperator(), req.GetLeft(), req.GetRight()); err != nil {
		return nil, status.Error(codes.InvalidArgument, "backend: invalid calculation")
	}

	if svc.lim != nil {
		release, err := svc.lim.Acquire(ctx)
		if err != nil {
			if errors.Is(err, ErrOverloaded) {
				return nil, status.Error(codes.ResourceExhausted, "backend: overloaded")
			}
			return nil, status.Error(codes.ResourceExhausted, "backend: request queued past deadline")
		}
		defer release()
	}

	id, err := newUUID()
	if err != nil {
		return nil, status.Error(codes.Internal, "backend: generate id failed")
	}

	rec := store.Calculation{
		ID:       id,
		Operator: req.GetOperator(),
		Left:     req.GetLeft(),
		Right:    req.GetRight(),
		Status:   "pending",
	}
	if req.OwnerSub != nil {
		rec.OwnerSub = *req.OwnerSub
	}
	if req.OwnerName != nil {
		rec.OwnerName = *req.OwnerName
	}

	// Wrap Store.Save in a store.save child span when the context carries a
	// valid span (legacy path stays span-free).
	saveCtx, saveSpan := telemetry.StartChildSpan(ctx, "store.save")
	saveErr := svc.store.Save(saveCtx, rec)
	saveSpan.End()
	if saveErr != nil {
		return nil, status.Error(codes.Internal, "backend: persist failed")
	}

	payload, err := json.Marshal(jobPayloadFields(ctx, req))
	if err != nil {
		return nil, status.Error(codes.Internal, "backend: encode job payload failed")
	}

	// Wrap Publish in a stream.publish child span; it starts only after the
	// store.save span has ended.
	pubCtx, pubSpan := telemetry.StartChildSpan(ctx, "stream.publish")
	pubErr := svc.publisher.Publish(pubCtx, svc.streamName, map[string]string{
		"calculation_id": id,
		"payload":        string(payload),
	})
	pubSpan.End()
	if pubErr != nil {
		return nil, status.Error(codes.Internal, "backend: queue failed")
	}

	return &grpcapi.SubmitCalculationResponse{
		Accepted:      true,
		CalculationId: id,
	}, nil
}

// jobPayloadFields builds the job payload JSON fields. When ctx carries a valid
// span it additionally injects the W3C traceparent so the worker can continue
// the trace; the legacy payload stays exactly {operator, left, right}.
func jobPayloadFields(ctx context.Context, req *grpcapi.SubmitCalculationRequest) map[string]string {
	fields := map[string]string{
		"operator": req.GetOperator(),
		"left":     req.GetLeft(),
		"right":    req.GetRight(),
	}
	if tp := telemetry.InjectTraceparent(ctx); tp != "" {
		fields["traceparent"] = tp
	}
	return fields
}

// validate rejects operators outside + - * / and operands that are not valid
// signed decimal operands of at most 100 digits, are zero, or produce a
// division by zero. It reuses internal/calc so the accepted syntax is exactly
// the one the pipeline computes with.
func validate(operator, left, right string) error {
	_, err := calc.Evaluate(operator, left, right)
	return err
}

// newUUID returns a random (version 4) UUID in canonical lowercase form.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
