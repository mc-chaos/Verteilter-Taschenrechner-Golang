package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// RecordCalculation increments the calculations.total counter with the status
// attribute ("done" or "error") via the global meter provider. It is a no-op
// while no provider is installed.
func RecordCalculation(ctx context.Context, status string) {
	meter := otel.Meter(scopeName)
	counter, err := meter.Int64Counter("calculations.total", metric.WithDescription("total calculations by terminal status"))
	if err != nil {
		return
	}
	counter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", status)))
}

// RecordDependencyHealth records the dependency.health.status gauge (1 when
// healthy, 0 otherwise) for the named dependency via the global meter
// provider. It is a no-op while no provider is installed.
func RecordDependencyHealth(ctx context.Context, dependency string, healthy bool) {
	meter := otel.Meter(scopeName)
	gauge, err := meter.Int64Gauge("dependency.health.status", metric.WithDescription("dependency health status (1 healthy, 0 unavailable)"))
	if err != nil {
		return
	}
	var value int64
	if healthy {
		value = 1
	}
	gauge.Record(ctx, value, metric.WithAttributes(attribute.String("dependency", dependency)))
}

// httpServerDuration is the histogram of HTTP request durations in seconds.
// Explicit bucket bounds make p50/p95/p99 computable from the buckets.
var httpServerDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// recordHTTPDuration records one http.server.duration observation in seconds.
func recordHTTPDuration(ctx context.Context, method, route string, seconds float64) {
	meter := otel.Meter(scopeName)
	hist, err := meter.Float64Histogram("http.server.duration",
		metric.WithUnit("s"),
		metric.WithDescription("HTTP server request duration in seconds"),
		metric.WithExplicitBucketBoundaries(httpServerDurationBuckets...),
	)
	if err != nil {
		return
	}
	hist.Record(ctx, seconds,
		metric.WithAttributes(
			attribute.String("method", method),
			attribute.String("route", route),
		),
	)
}
