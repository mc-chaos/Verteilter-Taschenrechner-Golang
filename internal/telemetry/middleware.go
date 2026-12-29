package telemetry

import (
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Middleware instruments an HTTP handler. It extracts an incoming W3C trace
// context from the request headers and starts a SERVER span named
// "<method> <path>" as its child (or a root trace without a traceparent),
// records http.request.method, url.path and http.response.status_code, marks
// the span as error for a status >= 500, exposes X-Trace-Id and a W3C
// traceparent response header, and records one http.server.duration
// observation. The handler response passes through unchanged.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		propagator := otel.GetTextMapPropagator()
		tracer := otel.Tracer(scopeName)

		ctx := propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		spanName := r.Method + " " + r.URL.Path
		ctx, span := tracer.Start(ctx, spanName, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()

		// Expose the correlation headers before the handler writes so they are
		// present even on the first WriteHeader; omit them without a valid span.
		sc := span.SpanContext()
		if sc.IsValid() {
			w.Header().Set("X-Trace-Id", sc.TraceID().String())
			propagator.Inject(ctx, propagation.HeaderCarrier(w.Header()))
		}

		span.SetAttributes(
			attribute.String("http.request.method", r.Method),
			attribute.String("url.path", r.URL.Path),
		)

		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w}
		r = r.WithContext(ctx)
		next.ServeHTTP(rw, r)

		status := rw.statusCode()
		span.SetAttributes(attribute.Int("http.response.status_code", status))
		if status >= 500 {
			span.SetStatus(codes.Error, "")
		}

		recordHTTPDuration(ctx, r.Method, routePattern(r), time.Since(start).Seconds())

		if sc.IsValid() {
			slog.Default().LogAttrs(ctx, slog.LevelInfo, "http request",
				append(LogAttrs(ctx),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.Int("status", status))...)
		}
	})
}

// statusRecorder captures the response status code while passing every other
// call through to the wrapped ResponseWriter.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the wrapped writer.
func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusRecorder) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

// routePattern returns the matched ServeMux pattern when the wrapped handler
// routes through a ServeMux with pattern registrations, otherwise the request
// URL path.
func routePattern(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.URL.Path
}
