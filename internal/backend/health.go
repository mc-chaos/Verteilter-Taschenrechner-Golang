package backend

import (
	"context"
	"net/http"
)

// Checker reports the health of a single dependency. cmd/backend injects
// PostgreSQL and Redis checkers.
type Checker interface {
	Check(ctx context.Context) error
}

// NewHealthHandler returns an HTTP handler that answers 200 when both checkers
// report healthy and 503 when either fails, for any request path.
func NewHealthHandler(postgres, redis Checker) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if postgres.Check(r.Context()) != nil || redis.Check(r.Context()) != nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}
