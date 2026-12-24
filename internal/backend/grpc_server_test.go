package backend

// These tests pin the gRPC Calculator service: it reuses the same validation,
// limiter and Save-before-Publish order as the SOAP endpoint, and reports
// failures through gRPC status codes (InvalidArgument, ResourceExhausted,
// Internal) instead of SOAP faults.

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// grpcFixture starts a Calculator gRPC server over an in-memory bufconn
// connection and records store/publisher side effects.
type grpcFixture struct {
	client grpcapi.CalculatorClient
	store  *fakeStore
	pub    *fakePublisher
	events []string
}

func newGRPCFixture(t *testing.T, deps Deps) *grpcFixture {
	t.Helper()
	f := &grpcFixture{}
	f.store = &fakeStore{events: &f.events}
	f.pub = &fakePublisher{events: &f.events}
	deps.Store = f.store
	deps.Publisher = f.pub

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	grpcapi.RegisterCalculatorServer(srv, NewService(deps))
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
	f.client = grpcapi.NewCalculatorClient(conn)
	return f
}

// submit sends one request over gRPC and returns the response and error.
func (f *grpcFixture) submit(t *testing.T, operator, left, right, ownerSub, ownerName string) (*grpcapi.SubmitCalculationResponse, error) {
	t.Helper()
	return f.client.SubmitCalculation(context.Background(), &grpcapi.SubmitCalculationRequest{
		Operator:  operator,
		Left:      left,
		Right:     right,
		OwnerSub:  ownerSub,
		OwnerName: ownerName,
	})
}

// requireCode asserts that err is a gRPC status error with the wanted code.
func requireCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want gRPC status %v", want)
	}
	if got := status.Code(err); got != want {
		t.Fatalf("status code = %v, want %v; error: %v", got, want, err)
	}
}

// assertNoGRPCSideEffects requires that neither the store nor the publisher was
// touched.
func (f *grpcFixture) assertNoSideEffects(t *testing.T) {
	t.Helper()
	if f.store.saveCalls != 0 {
		t.Errorf("Store.Save called %d times, want 0", f.store.saveCalls)
	}
	if f.pub.publishCalls != 0 {
		t.Errorf("Publisher.Publish called %d times, want 0", f.pub.publishCalls)
	}
}

func TestGRPCSubmitValidCalculation(t *testing.T) {
	f := newGRPCFixture(t, Deps{})

	resp, err := f.submit(t, "+", "1", "2", "u1", "Ada Lovelace")
	if err != nil {
		t.Fatalf("SubmitCalculation error = %v, want nil", err)
	}
	if !resp.Accepted {
		t.Errorf("accepted = false, want true")
	}
	if !uuidPattern.MatchString(resp.CalculationId) {
		t.Errorf("calculationId = %q, want UUID form", resp.CalculationId)
	}

	if f.store.saveCalls != 1 {
		t.Fatalf("Store.Save called %d times, want 1", f.store.saveCalls)
	}
	saved := f.store.saved[0]
	if saved.ID != resp.CalculationId {
		t.Errorf("saved ID = %q, want %q", saved.ID, resp.CalculationId)
	}
	if saved.Status != "pending" || saved.Operator != "+" || saved.Left != "1" || saved.Right != "2" {
		t.Errorf("saved = %+v, want pending + 1 2", saved)
	}
	if saved.OwnerSub != "u1" {
		t.Errorf("saved OwnerSub = %q, want %q", saved.OwnerSub, "u1")
	}
	if saved.OwnerName != "Ada Lovelace" {
		t.Errorf("saved OwnerName = %q, want %q", saved.OwnerName, "Ada Lovelace")
	}

	if f.pub.publishCalls != 1 {
		t.Fatalf("Publisher.Publish called %d times, want 1", f.pub.publishCalls)
	}
	if f.pub.ids[0] != resp.CalculationId {
		t.Errorf("published ID = %q, want %q", f.pub.ids[0], resp.CalculationId)
	}
	var job map[string]any
	if err := json.Unmarshal(f.pub.payloads[0], &job); err != nil {
		t.Fatalf("published payload is not JSON: %v", err)
	}
	if job["calculation_id"] != resp.CalculationId || job["operator"] != "+" || job["left"] != "1" || job["right"] != "2" {
		t.Errorf("published job = %v, want calculation_id=%q operator=+ left=1 right=2", job, resp.CalculationId)
	}
}

func TestGRPCSaveBeforePublish(t *testing.T) {
	f := newGRPCFixture(t, Deps{})

	if _, err := f.submit(t, "+", "1", "2", "", ""); err != nil {
		t.Fatalf("SubmitCalculation error = %v, want nil", err)
	}

	saveIdx, publishIdx := -1, -1
	for i, event := range f.events {
		switch event {
		case "save":
			if saveIdx == -1 {
				saveIdx = i
			}
		case "publish":
			if publishIdx == -1 {
				publishIdx = i
			}
		}
	}
	if saveIdx == -1 || publishIdx == -1 {
		t.Fatalf("events = %v, want both a save and a publish", f.events)
	}
	if saveIdx > publishIdx {
		t.Errorf("events = %v, want Save before Publish", f.events)
	}
}

func TestGRPCInvalidInput(t *testing.T) {
	cases := []struct {
		name     string
		operator string
		left     string
		right    string
	}{
		{name: "division by zero", operator: "/", left: "5", right: "0"},
		{name: "empty operand", operator: "+", left: "", right: "2"},
		{name: "unknown operator", operator: "%", left: "1", right: "2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newGRPCFixture(t, Deps{})
			_, err := f.submit(t, tc.operator, tc.left, tc.right, "", "")
			requireCode(t, err, codes.InvalidArgument)
			f.assertNoSideEffects(t)
		})
	}
}

func TestGRPCOverloadIsResourceExhausted(t *testing.T) {
	f := newGRPCFixture(t, Deps{Limiter: &Limiter{MaxConcurrent: 0, MaxWaiting: 0}})

	_, err := f.submit(t, "+", "1", "2", "", "")
	requireCode(t, err, codes.ResourceExhausted)
	f.assertNoSideEffects(t)
}

func TestGRPCStoreErrorIsInternal(t *testing.T) {
	f := newGRPCFixture(t, Deps{})
	f.store.err = errors.New("store unavailable")

	_, err := f.submit(t, "+", "1", "2", "", "")
	requireCode(t, err, codes.Internal)
	if f.pub.publishCalls != 0 {
		t.Errorf("Publisher.Publish called %d times after a store error, want 0", f.pub.publishCalls)
	}
}

func TestGRPCPublisherErrorIsInternal(t *testing.T) {
	f := newGRPCFixture(t, Deps{})
	f.pub.err = errors.New("queue unavailable")

	_, err := f.submit(t, "+", "1", "2", "", "")
	requireCode(t, err, codes.Internal)
	if len(f.store.saved) != 1 {
		t.Errorf("Store saved %d calculations, want 1 (the calculation stays persisted)", len(f.store.saved))
	}
}
