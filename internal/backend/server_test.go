package backend

// Contract tests for the gRPC server lifecycle (TASK-34.8; SPECS 7.2,
// FR-019; AC #3 graceful shutdown). Implemented by smith; the pinned seam is:
//
//   - func NewGRPCServer(svc grpcapi.CalculatorServer, tlsCfg *tls.Config) *grpc.Server
//   - func Serve(ctx context.Context, srv *grpc.Server, lis net.Listener) error
//     serves until ctx is canceled, then shuts down gracefully: in-flight
//     RPCs finish, Serve returns nil. A listener failure is returned as an
//     error. cmd/backend wires Serve to signal.NotifyContext (SIGINT/SIGTERM),
//     following the cmd/operator and cmd/result-worker convention.

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
)

// blockingStore holds Save until release is closed, so tests can observe an
// in-flight RPC across shutdown.
type blockingStore struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingStore() *blockingStore {
	return &blockingStore{entered: make(chan struct{}), release: make(chan struct{})}
}

func (b *blockingStore) Save(_ context.Context, _ store.Calculation) error {
	b.once.Do(func() { close(b.entered) })
	<-b.release
	return nil
}

func startInsecureServer(t *testing.T, svc grpcapi.CalculatorServer) (*grpc.Server, net.Listener) {
	t.Helper()
	srv := NewGRPCServer(svc, nil) // nil TLS: insecure, unit tests only
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return srv, lis
}

func serveAsync(srv *grpc.Server, lis net.Listener, ctx context.Context) <-chan error {
	errCh := make(chan error, 1)
	go func() { errCh <- Serve(ctx, srv, lis) }()
	return errCh
}

func dialInsecure(t *testing.T, addr string) grpcapi.CalculatorClient {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return grpcapi.NewCalculatorClient(conn)
}

func TestServeStopsOnContextCancel(t *testing.T) {
	svc, _, _, _ := newService(t, "calculations")
	srv, lis := startInsecureServer(t, svc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := serveAsync(srv, lis, ctx)

	client := dialInsecure(t, lis.Addr().String())
	callCtx, callCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer callCancel()
	if _, err := client.SubmitCalculation(callCtx, submitRequest("+", "2", "3")); err != nil {
		t.Fatalf("SubmitCalculation while serving = %v, want success", err)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve after cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return within 5s after context cancel")
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopCancel()
	if _, err := client.SubmitCalculation(stopCtx, submitRequest("+", "2", "3")); err == nil {
		t.Fatal("SubmitCalculation after shutdown succeeded, want failure")
	}
}

func TestServeGracefulWaitsForInflightRPC(t *testing.T) {
	bs := newBlockingStore()
	svc := NewService(bs, &fakePublisher{}, "calculations", newTestLimiter(t))
	srv, lis := startInsecureServer(t, svc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := serveAsync(srv, lis, ctx)

	client := dialInsecure(t, lis.Addr().String())
	type rpcResult struct {
		resp *grpcapi.SubmitCalculationResponse
		err  error
	}
	resCh := make(chan rpcResult, 1)
	go func() {
		callCtx, callCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer callCancel()
		resp, err := client.SubmitCalculation(callCtx, submitRequest("+", "2", "3"))
		resCh <- rpcResult{resp, err}
	}()

	select {
	case <-bs.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("in-flight RPC never reached the store")
	}

	cancel() // shutdown requested while the RPC is in flight
	select {
	case err := <-errCh:
		t.Fatalf("Serve returned during in-flight RPC: %v, want graceful wait", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(bs.release) // let the in-flight RPC finish
	select {
	case r := <-resCh:
		if r.err != nil || !r.resp.GetAccepted() {
			t.Fatalf("in-flight RPC across shutdown = (%v, %v), want accepted", r.resp, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("in-flight RPC did not complete within 5s")
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve after graceful drain = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return within 5s after the in-flight RPC finished")
	}
}

func TestServeReturnsListenerError(t *testing.T) {
	svc, _, _, _ := newService(t, "calculations")
	srv, lis := startInsecureServer(t, svc)
	if err := lis.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	errCh := serveAsync(srv, lis, context.Background())
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("Serve on a closed listener = nil, want the serve error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve on a closed listener did not return within 5s")
	}
}
