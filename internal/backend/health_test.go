package backend

// Contract tests for the HTTP health endpoint (TASK-34.8; SPECS 7.2: the
// backend health endpoint is HTTP on :8081, separate from the gRPC listener;
// architecture 4: it checks PostgreSQL and Redis). Implemented by smith; the
// pinned seam is:
//
//   - type Checker interface { Check(ctx context.Context) error }
//   - func NewHealthHandler(postgres, redis Checker) http.Handler
//
// The handler answers 200 when both dependencies check healthy and 503 when
// either fails, for any request path (cmd/backend mounts it on :8081). The
// response body format is not specified, so only the status semantics are
// pinned. Checkers are injected; no real PostgreSQL or Redis is contacted.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type checkerFunc func(context.Context) error

func (f checkerFunc) Check(ctx context.Context) error { return f(ctx) }

func healthStatus(t *testing.T, postgres, redis Checker) int {
	t.Helper()
	h := NewHealthHandler(postgres, redis)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Code
}

func TestHealthBothHealthy(t *testing.T) {
	ok := checkerFunc(func(context.Context) error { return nil })
	if code := healthStatus(t, ok, ok); code != http.StatusOK {
		t.Fatalf("health with both dependencies healthy = %d, want 200", code)
	}
}

func TestHealthPostgresDown(t *testing.T) {
	ok := checkerFunc(func(context.Context) error { return nil })
	down := checkerFunc(func(context.Context) error { return errors.New("postgres down") })
	if code := healthStatus(t, down, ok); code != http.StatusServiceUnavailable {
		t.Fatalf("health with PostgreSQL down = %d, want 503", code)
	}
}

func TestHealthRedisDown(t *testing.T) {
	ok := checkerFunc(func(context.Context) error { return nil })
	down := checkerFunc(func(context.Context) error { return errors.New("redis down") })
	if code := healthStatus(t, ok, down); code != http.StatusServiceUnavailable {
		t.Fatalf("health with Redis down = %d, want 503", code)
	}
}

func TestHealthBothDown(t *testing.T) {
	down := checkerFunc(func(context.Context) error { return errors.New("down") })
	if code := healthStatus(t, down, down); code != http.StatusServiceUnavailable {
		t.Fatalf("health with both dependencies down = %d, want 503", code)
	}
}
