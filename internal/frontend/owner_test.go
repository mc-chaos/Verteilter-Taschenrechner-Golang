package frontend

// This file covers the owner of a calculation: a signed-in user's order must
// reach the backend store under that user's owner_sub/owner_name, otherwise
// every per-user history query stays empty.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// recordingStore captures the calculations the backend persisted.
type recordingStore struct{ saved []backend.Calculation }

func (s *recordingStore) Save(_ context.Context, c backend.Calculation) error {
	s.saved = append(s.saved, c)
	return nil
}

// noopPublisher accepts every queued job.
type noopPublisher struct{}

func (noopPublisher) Publish(context.Context, string, []byte) error { return nil }

// startBackendGRPC serves the real backend Calculator service over an
// in-memory bufconn connection and returns a GRPCSubmitter wired to it.
func startBackendGRPC(t *testing.T, deps backend.Deps) *GRPCSubmitter {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	grpcapi.RegisterCalculatorServer(srv, backend.NewService(deps))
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

// TestCalculateFromSessionPersistsOwner proves the whole submit path: a
// signed-in user posts a calculation to the frontend API, the frontend calls
// the gRPC backend, and the backend persists the row under that user's
// owner_sub/owner_name. Without it the history of the user is always empty.
func TestCalculateFromSessionPersistsOwner(t *testing.T) {
	rec := &recordingStore{}
	submitter := startBackendGRPC(t, backend.Deps{Store: rec, Publisher: noopPublisher{}})

	rest := api.New(api.Deps{Submitter: submitter})
	sessions := auth.NewMemoryStore()
	sessions.Put(context.Background(), "sess-1", auth.Session{Sub: "u1", Name: "Ada Lovelace", Role: "user"})
	handler := auth.OptionalSession(rest, sessions)

	req := httptest.NewRequest(http.MethodPost, "/api/calculate",
		strings.NewReader(`{"operator":"+","left":"1","right":"2"}`))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "sess-1"})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body: %s", recorder.Code, http.StatusAccepted, recorder.Body.String())
	}
	if len(rec.saved) != 1 {
		t.Fatalf("backend saved %d calculations, want 1", len(rec.saved))
	}
	got := rec.saved[0]
	if got.OwnerSub != "u1" {
		t.Errorf("saved OwnerSub = %q, want %q", got.OwnerSub, "u1")
	}
	if got.OwnerName != "Ada Lovelace" {
		t.Errorf("saved OwnerName = %q, want %q", got.OwnerName, "Ada Lovelace")
	}
}
