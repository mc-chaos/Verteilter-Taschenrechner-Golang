package backend

import (
	"context"
	"net/http"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// Checker reports the health of a single dependency. cmd/backend injects
// PostgreSQL and Redis checkers.
type Checker interface {
	Check(ctx context.Context) error
}

// NewHealthHandler returns an HTTP handler that answers 200 when both checkers
// report healthy and 503 when either fails, for any request path. It records
// the dependency.health.status gauge for "postgresql" and "redis" on every
// request.
func NewHealthHandler(postgres, redis Checker) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pgErr := postgres.Check(r.Context())
		redisErr := redis.Check(r.Context())
		telemetry.RecordDependencyHealth(r.Context(), "postgresql", pgErr == nil)
		telemetry.RecordDependencyHealth(r.Context(), "redis", redisErr == nil)
		if pgErr != nil || redisErr != nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}
