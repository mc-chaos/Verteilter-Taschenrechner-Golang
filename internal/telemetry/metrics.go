package telemetry

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Metrics bundles the instruments the services record.
type Metrics struct {
	Calculations    metric.Int64Counter
	RequestDuration metric.Float64Histogram
}

// defaultMetrics is set by SetupMetrics and read by Middleware and the
// calculation workers. It is nil until a meter provider is configured.
var defaultMetrics atomic.Pointer[Metrics]

// SetupMetrics installs a global meter provider for the service. An empty
// otlpEndpoint keeps the metrics in-process with a manual reader; a non-empty
// endpoint is treated as an OTLP/HTTP collector address. The returned shutdown
// function flushes pending metrics and is safe to call more than once.
func SetupMetrics(ctx context.Context, serviceName, otlpEndpoint string) (func(context.Context) error, metric.Meter, error) {
	res, err := resource.New(ctx, resource.WithAttributes(
		attribute.String("service.name", serviceName),
	))
	if err != nil {
		return nil, nil, fmt.Errorf("telemetry: build resource: %w", err)
	}

	opts := []sdkmetric.Option{sdkmetric.WithResource(res)}

	if otlpEndpoint != "" {
		exporter, err := newMetricExporter(ctx, otlpEndpoint)
		if err != nil {
			return nil, nil, err
		}
		opts = append(opts, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)))
	} else {
		opts = append(opts, sdkmetric.WithReader(sdkmetric.NewManualReader()))
	}

	mp := sdkmetric.NewMeterProvider(opts...)
	otel.SetMeterProvider(mp)

	meter := mp.Meter(serviceName)
	if m, err := NewMetrics(meter); err == nil {
		defaultMetrics.Store(m)
	}

	var (
		once        sync.Once
		shutdownErr error
	)
	shutdown := func(ctx context.Context) error {
		once.Do(func() { shutdownErr = mp.Shutdown(ctx) })
		return shutdownErr
	}
	return shutdown, meter, nil
}

// NewMetrics builds the counters and histograms from meter.
func NewMetrics(meter metric.Meter) (*Metrics, error) {
	calculations, err := meter.Int64Counter("calculations.total",
		metric.WithDescription("Number of processed calculations by status."))
	if err != nil {
		return nil, fmt.Errorf("telemetry: create calculations counter: %w", err)
	}

	requestDuration, err := meter.Float64Histogram("http.server.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP server requests in seconds."))
	if err != nil {
		return nil, fmt.Errorf("telemetry: create request duration histogram: %w", err)
	}

	return &Metrics{Calculations: calculations, RequestDuration: requestDuration}, nil
}

// RecordCalculation counts one calculation with the given result status.
func (m *Metrics) RecordCalculation(ctx context.Context, status string) {
	m.Calculations.Add(ctx, 1, metric.WithAttributes(attribute.String("status", status)))
}

// RecordRequest observes one HTTP request duration in seconds.
func (m *Metrics) RecordRequest(ctx context.Context, method, route string, seconds float64) {
	m.RequestDuration.Record(ctx, seconds, metric.WithAttributes(
		attribute.String("method", method),
		attribute.String("route", route),
	))
}

// RecordCalculation counts one calculation on the configured meter, if any.
func RecordCalculation(ctx context.Context, status string) {
	if m := defaultMetrics.Load(); m != nil {
		m.RecordCalculation(ctx, status)
	}
}

// RecordRequest observes one request on the configured meter, if any.
func RecordRequest(ctx context.Context, method, route string, seconds float64) {
	if m := defaultMetrics.Load(); m != nil {
		m.RecordRequest(ctx, method, route, seconds)
	}
}

// newMetricExporter builds an OTLP/HTTP metric exporter. Endpoints may be a
// bare host:port (plaintext) or a full URL.
func newMetricExporter(ctx context.Context, endpoint string) (sdkmetric.Exporter, error) {
	opts := []otlpmetrichttp.Option{}

	if strings.Contains(endpoint, "://") {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("telemetry: invalid OTLP endpoint %q", endpoint)
		}
		opts = append(opts, otlpmetrichttp.WithEndpointURL(endpoint))
	} else {
		if host, port, err := net.SplitHostPort(endpoint); err != nil || host == "" || port == "" {
			return nil, fmt.Errorf("telemetry: invalid OTLP endpoint %q", endpoint)
		}
		opts = append(opts, otlpmetrichttp.WithEndpoint(endpoint), otlpmetrichttp.WithInsecure())
	}

	exporter, err := otlpmetrichttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("telemetry: create OTLP metric exporter: %w", err)
	}
	return exporter, nil
}
