package worker

// Telemetry wiring contract for the result worker (TASK-34.12; FR-034;
// observability.md 11.9; AC #3). Implemented by smith on top of
// internal/telemetry:
//
//   - ProcessJob calls telemetry.RecordCalculation(ctx, "done") after a
//     successfully persisted and published result, and
//     telemetry.RecordCalculation(ctx, "error") after a terminal
//     calculation failure — exactly once per terminal outcome. A transient
//     operator fault (operator.ErrUnavailable, entry left for retry)
//     records nothing.
//   - cmd/result-worker installs telemetry.SetupMetrics at startup so the
//     counter is exported (pinned in cmd/result-worker/telemetry_wiring_test.go).
//
// The test uses an in-memory manual reader; no external collector,
// PostgreSQL or Redis is involved.

import (
	"context"
	"fmt"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// installWorkerMetrics installs the meter provider with a manual reader
// and restores the globals on cleanup.
func installWorkerMetrics(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	ctx := context.Background()
	shutdown, err := telemetry.SetupMetrics(ctx, telemetry.Config{ServiceName: "result-worker"}, telemetry.WithManualReader(reader))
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

// workerCalculationCounts sums calculations.total per status.
func workerCalculationCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	counts := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "calculations.total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("calculations.total data = %T, want metricdata.Sum[int64]", m.Data)
			}
			for _, dp := range sum.DataPoints {
				v, ok := dp.Attributes.Value("status")
				if !ok {
					t.Fatal("data point lacks the status attribute")
				}
				counts[v.AsString()] += dp.Value
			}
		}
	}
	return counts
}

func TestProcessJobRecordsCalculationsTotal(t *testing.T) {
	const payload = `{"operator":"+","left":"2","right":"3"}`
	cases := []struct {
		name      string
		dispatch  error
		result    string
		wantErr   bool
		wantCount map[string]int64
	}{
		{
			name:      "done",
			result:    "5",
			wantCount: map[string]int64{"done": 1},
		},
		{
			name:      "terminal calculation error",
			dispatch:  &operator.RemoteError{StatusCode: 400, Code: "DIVISION_BY_ZERO", Detail: "division by zero"},
			wantCount: map[string]int64{"error": 1},
		},
		{
			name:      "transient operator fault records nothing",
			dispatch:  fmt.Errorf("%w: connection refused", operator.ErrUnavailable),
			wantErr:   true,
			wantCount: map[string]int64{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := installWorkerMetrics(t)
			d := &fakeDispatcher{result: tc.result, err: tc.dispatch}
			s := &fakeStore{}
			p := &fakePublisher{}

			err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("id-1", payload))
			if tc.wantErr && err == nil {
				t.Fatal("ProcessJob = nil error, want the transient fault surfaced for retry")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ProcessJob = %v, want nil", err)
			}

			got := workerCalculationCounts(t, reader)
			if len(got) != len(tc.wantCount) {
				t.Fatalf("calculations.total = %v, want %v", got, tc.wantCount)
			}
			for status, want := range tc.wantCount {
				if got[status] != want {
					t.Errorf("calculations.total[status=%s] = %d, want %d", status, got[status], want)
				}
			}
		})
	}
}
