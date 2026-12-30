package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// setupTelemetry reads OTEL_EXPORTER_OTLP_ENDPOINT via getenv and installs
// traces and metrics with ServiceName "frontend". The returned shutdown
// flushes both and is idempotent; an invalid endpoint fails startup.
func setupTelemetry(ctx context.Context, getenv func(string) string, opts ...telemetry.Option) (func(context.Context) error, error) {
	cfg := telemetry.Config{ServiceName: "frontend", Endpoint: getenv("OTEL_EXPORTER_OTLP_ENDPOINT")}
	stopTraces, err := telemetry.Setup(ctx, cfg, opts...)
	if err != nil {
		return nil, err
	}
	stopMetrics, err := telemetry.SetupMetrics(ctx, cfg, opts...)
	if err != nil {
		_ = stopTraces(ctx)
		return nil, err
	}
	return func(ctx context.Context) error {
		return errors.Join(stopTraces(ctx), stopMetrics(ctx))
	}, nil
}

// newHTTPHandler returns the frontend router wrapped in telemetry.Middleware.
func newHTTPHandler(d api.Deps) http.Handler {
	return telemetry.Middleware(api.NewRouter(d))
}
