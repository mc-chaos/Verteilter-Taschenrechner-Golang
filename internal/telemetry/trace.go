package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// StartChildSpan starts a child span with the given name under the span in
// ctx, returning the child context and span. When ctx carries no valid span it
// returns ctx unchanged and a non-recording span, so callers can defer End()
// uniformly.
func StartChildSpan(ctx context.Context, name string) (context.Context, trace.Span) {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx, trace.SpanFromContext(ctx)
	}
	return otel.Tracer(scopeName).Start(ctx, name)
}

// InjectTraceparent returns the W3C traceparent header value for the span in
// ctx, or "" when ctx carries no valid span.
func InjectTraceparent(ctx context.Context) string {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ""
	}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

// ExtractTraceparent returns a context carrying the W3C trace context parsed
// from traceparent, or ctx unchanged when traceparent is empty.
func ExtractTraceparent(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	carrier := propagation.MapCarrier{"traceparent": traceparent}
	return otel.GetTextMapPropagator().Extract(ctx, carrier)
}
