// Package telemetry instruments the calculator services with OpenTelemetry
// traces and metrics exported over OTLP/HTTP (FR-034, NFR-005, ADR-008,
// docs/observability.md). Setup installs the global tracer provider and the
// W3C TraceContext propagator; SetupMetrics installs the global meter
// provider. Both read the OTLP endpoint from Config.Endpoint: an empty
// endpoint keeps telemetry in-process, a host:port or http(s) URL exports
// over OTLP/HTTP, and anything else is a startup configuration error.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// scopeName is the instrumentation scope shared by the tracer and meter.
const scopeName = "github.com/mc-chaos/Verteilter-Taschenrechner-Golang"

// Config configures telemetry for one service.
type Config struct {
	// ServiceName becomes the resource attribute service.name.
	ServiceName string
	// Endpoint is the OTEL_EXPORTER_OTLP_ENDPOINT value. An empty value keeps
	// telemetry in-process; "host:port" and full http(s) URLs export over
	// OTLP/HTTP; anything else fails startup.
	Endpoint string
}

// Option customizes Setup and SetupMetrics. It is opaque and built only by
// the two constructors below.
type Option func(*options)

type options struct {
	spanRecorder *tracetest.SpanRecorder
	manualReader *sdkmetric.ManualReader
	logWriter    io.Writer
}

// WithSpanRecorder is a test seam for Setup: it adds rec as a synchronous
// span processor so ended spans are visible in rec immediately.
func WithSpanRecorder(rec *tracetest.SpanRecorder) Option {
	return func(o *options) { o.spanRecorder = rec }
}

// WithManualReader is a test seam for SetupMetrics: it adds reader to the
// meter provider so recorded metrics can be collected on demand.
func WithManualReader(reader *sdkmetric.ManualReader) Option {
	return func(o *options) { o.manualReader = reader }
}

// WithLogWriter is a test seam for Setup: the installed JSON default logger
// writes to w. Without it Setup installs no default logger, leaving the
// process's existing slog default untouched.
func WithLogWriter(w io.Writer) Option {
	return func(o *options) { o.logWriter = w }
}

func applyOptions(opts ...Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// validateEndpoint accepts an empty endpoint, a host:port pair and a full
// http(s) URL with a host. Every other value is rejected so a typo cannot
// silently disable export (observability.md 11.4).
func validateEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil
	}
	if host, port, err := net.SplitHostPort(endpoint); err == nil {
		if host == "" {
			return errors.New("telemetry: endpoint host must not be empty")
		}
		if _, err := strconv.Atoi(port); err != nil {
			return fmt.Errorf("telemetry: endpoint port %q is not numeric", port)
		}
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("telemetry: invalid endpoint %q: %w", endpoint, err)
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("telemetry: endpoint scheme %q must be http or https", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("telemetry: endpoint URL must include a host")
	}
	return nil
}

// newTraceExporter builds an OTLP/HTTP trace exporter for endpoint, which
// must already have passed validateEndpoint. A full URL keeps its scheme; a
// bare host:port uses plaintext HTTP.
func newTraceExporter(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error) {
	var opts []otlptracehttp.Option
	if u, err := url.Parse(endpoint); err == nil && u.Scheme != "" {
		opts = append(opts, otlptracehttp.WithEndpointURL(endpoint))
	} else {
		opts = append(opts, otlptracehttp.WithEndpoint(endpoint), otlptracehttp.WithInsecure())
	}
	return otlptracehttp.New(ctx, opts...)
}

// newMetricExporter builds an OTLP/HTTP metric exporter for endpoint.
func newMetricExporter(ctx context.Context, endpoint string) (sdkmetric.Exporter, error) {
	var opts []otlpmetrichttp.Option
	if u, err := url.Parse(endpoint); err == nil && u.Scheme != "" {
		opts = append(opts, otlpmetrichttp.WithEndpointURL(endpoint))
	} else {
		opts = append(opts, otlpmetrichttp.WithEndpoint(endpoint), otlpmetrichttp.WithInsecure())
	}
	return otlpmetrichttp.New(ctx, opts...)
}

// Setup installs the global tracer provider (SDK, parent-based always-sample)
// and propagation.TraceContext{} as the global text map propagator. The
// resource carries service.name = cfg.ServiceName. The returned shutdown
// flushes pending telemetry and is idempotent.
func Setup(ctx context.Context, cfg Config, opts ...Option) (func(context.Context) error, error) {
	o := applyOptions(opts...)
	if err := validateEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}

	res := resource.NewSchemaless(attribute.String("service.name", cfg.ServiceName))

	tpOpts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())),
	}
	if cfg.Endpoint != "" {
		exporter, err := newTraceExporter(ctx, cfg.Endpoint)
		if err != nil {
			return nil, err
		}
		tpOpts = append(tpOpts, sdktrace.WithBatcher(exporter))
	}
	if o.spanRecorder != nil {
		tpOpts = append(tpOpts, sdktrace.WithSpanProcessor(o.spanRecorder))
	}

	tp := sdktrace.NewTracerProvider(tpOpts...)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	if o.logWriter != nil {
		logger := slog.New(slog.NewJSONHandler(o.logWriter, nil)).With("component", cfg.ServiceName)
		slog.SetDefault(logger)
	}

	return onceShutdown(tp.ForceFlush), nil
}

// SetupMetrics installs the global meter provider with the same service.name
// resource. The returned shutdown flushes pending metrics and is idempotent.
func SetupMetrics(ctx context.Context, cfg Config, opts ...Option) (func(context.Context) error, error) {
	o := applyOptions(opts...)
	if err := validateEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}

	res := resource.NewSchemaless(attribute.String("service.name", cfg.ServiceName))

	mpOpts := []sdkmetric.Option{sdkmetric.WithResource(res)}
	if cfg.Endpoint != "" {
		exporter, err := newMetricExporter(ctx, cfg.Endpoint)
		if err != nil {
			return nil, err
		}
		mpOpts = append(mpOpts, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)))
	}
	if o.manualReader != nil {
		mpOpts = append(mpOpts, sdkmetric.WithReader(o.manualReader))
	}

	mp := sdkmetric.NewMeterProvider(mpOpts...)
	otel.SetMeterProvider(mp)

	return onceShutdown(mp.ForceFlush), nil
}

// onceShutdown wraps a shutdown function so repeated calls return the same
// result and never run the underlying shutdown twice.
func onceShutdown(shutdown func(context.Context) error) func(context.Context) error {
	var once sync.Once
	var err error
	return func(ctx context.Context) error {
		once.Do(func() { err = shutdown(ctx) })
		return err
	}
}
