package api

// Telemetry wiring contract for the frontend REST router (TASK-34.12;
// FR-034; observability.md 11.9; AC #3). Implemented by smith on top of
// internal/telemetry:
//
//   - The /api/health handler records telemetry.RecordDependencyHealth for
//     every non-nil checker: dependency "backend", "postgresql", "redis"
//     with healthy=true when Check returns nil, false otherwise. The gauge
//     instrument is dependency.health.status (1 healthy, 0 unavailable).
//     The health response itself stays exactly as pinned in router_test.go.
//   - cmd/frontend wraps NewRouter with telemetry.Middleware (pinned in
//     cmd/frontend/telemetry_wiring_test.go); NewRouter itself stays
//     unwrapped so the existing router contract is untouched.
//
// The test installs an in-memory manual reader via telemetry.SetupMetrics;
// no external collector or dependency is involved.

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// installHealthMetrics installs the meter provider with a manual reader
// and restores the globals on cleanup.
func installHealthMetrics(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	shutdown, err := telemetry.SetupMetrics(ctx, telemetry.Config{ServiceName: "frontend"}, telemetry.WithManualReader(reader))
	if err != nil {
		t.Fatalf("telemetry.SetupMetrics: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
	return reader
}

// healthGauge reads dependency.health.status per dependency.
func healthGauge(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	values := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "dependency.health.status" {
				continue
			}
			g, ok := m.Data.(metricdata.Gauge[int64])
			if !ok {
				t.Fatalf("dependency.health.status data = %T, want metricdata.Gauge[int64]", m.Data)
			}
			for _, dp := range g.DataPoints {
				v, ok := dp.Attributes.Value("dependency")
				if !ok {
					t.Fatal("dependency.health.status data point lacks the dependency attribute")
				}
				values[v.AsString()] = dp.Value
			}
		}
	}
	return values
}

func TestHealthRecordsDependencyHealthGauge(t *testing.T) {
	cases := []struct {
		name       string
		backendErr error
		pgErr      error
		redisErr   error
		wantStatus int
		want       map[string]int64
	}{
		{
			name:       "all healthy",
			wantStatus: http.StatusOK,
			want:       map[string]int64{"backend": 1, "postgresql": 1, "redis": 1},
		},
		{
			name:       "postgresql down",
			pgErr:      errors.New("connection refused"),
			wantStatus: http.StatusServiceUnavailable,
			want:       map[string]int64{"backend": 1, "postgresql": 0, "redis": 1},
		},
		{
			name:       "backend and redis down",
			backendErr: errors.New("unreachable"),
			redisErr:   errors.New("dial failed"),
			wantStatus: http.StatusServiceUnavailable,
			want:       map[string]int64{"backend": 0, "postgresql": 1, "redis": 0},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := installHealthMetrics(t)
			rig := newRig(t)
			rig.backend.err = tc.backendErr
			rig.pg.err = tc.pgErr
			rig.redis.err = tc.redisErr

			resp := doReq(t, rig.h, http.MethodGet, "/api/health", "", "")
			if resp.StatusCode != tc.wantStatus {
				t.Errorf("health status = %d, want %d unchanged", resp.StatusCode, tc.wantStatus)
			}
			got := healthGauge(t, reader)
			for dep, want := range tc.want {
				if got[dep] != want {
					t.Errorf("dependency.health.status[%s] = %d, want %d", dep, got[dep], want)
				}
			}
		})
	}
}
