package telemetry

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// newTestProvider installs a recording tracer provider and the W3C trace
// context propagator for the duration of the test and restores the previous
// globals afterwards.
func newTestProvider(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()

	prevProvider := otel.GetTracerProvider()
	prevPropagator := otel.GetTextMapPropagator()

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		otel.SetTracerProvider(prevProvider)
		otel.SetTextMapPropagator(prevPropagator)
		_ = provider.Shutdown(context.Background())
	})
	return recorder
}

// recordedSpanByID returns the ended span with the given span ID.
func recordedSpanByID(recorder *tracetest.SpanRecorder, id trace.SpanID) (sdktrace.ReadOnlySpan, bool) {
	for _, span := range recorder.Ended() {
		if span.SpanContext().SpanID() == id {
			return span, true
		}
	}
	return nil, false
}

const (
	testTraceIDHex  = "4bf92f3577b34da6a3ce929d0e0e4736"
	testParentIDHex = "00f067aa0ba902b7"
	testTraceparent = "00-" + testTraceIDHex + "-" + testParentIDHex + "-01"
)

func TestMiddlewareContinuesRemoteTrace(t *testing.T) {
	recorder := newTestProvider(t)

	wantTraceID, err := trace.TraceIDFromHex(testTraceIDHex)
	if err != nil {
		t.Fatalf("parse trace ID: %v", err)
	}
	wantParentID, err := trace.SpanIDFromHex(testParentIDHex)
	if err != nil {
		t.Fatalf("parse parent span ID: %v", err)
	}

	var (
		called    bool
		handlerSC trace.SpanContext
	)
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		handlerSC = trace.SpanContextFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("traceparent", testTraceparent)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if !called {
		t.Fatal("wrapped handler was not executed")
	}
	if !handlerSC.IsValid() {
		t.Fatal("handler received no valid span context")
	}
	if handlerSC.TraceID() != wantTraceID {
		t.Fatalf("server span trace ID = %s, want %s (continued from traceparent)", handlerSC.TraceID(), wantTraceID)
	}
	if handlerSC.SpanID() == wantParentID {
		t.Fatal("server span reuses the remote parent span ID instead of creating a child span")
	}

	span, ok := recordedSpanByID(recorder, handlerSC.SpanID())
	if !ok {
		t.Fatalf("no recorded span with span ID %s", handlerSC.SpanID())
	}
	if got := span.Parent().SpanID(); got != wantParentID {
		t.Fatalf("server span parent span ID = %s, want %s", got, wantParentID)
	}
	if got := span.Parent().TraceID(); got != wantTraceID {
		t.Fatalf("server span parent trace ID = %s, want %s", got, wantTraceID)
	}
}

func TestMiddlewareStartsNewTraceWithoutHeader(t *testing.T) {
	recorder := newTestProvider(t)

	var (
		called    bool
		handlerSC trace.SpanContext
	)
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		handlerSC = trace.SpanContextFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !called {
		t.Fatal("wrapped handler was not executed")
	}
	if !handlerSC.IsValid() {
		t.Fatal("handler received no valid span context")
	}
	if !handlerSC.TraceID().IsValid() || !handlerSC.SpanID().IsValid() {
		t.Fatalf("span context is not fully valid: %v", handlerSC)
	}

	span, ok := recordedSpanByID(recorder, handlerSC.SpanID())
	if !ok {
		t.Fatalf("no recorded span with span ID %s", handlerSC.SpanID())
	}
	if span.Parent().IsValid() {
		t.Fatalf("span without incoming traceparent has a parent %v, want a new root trace", span.Parent())
	}
}

// logAttrsMap normalizes []any slog attributes to a string map. It accepts
// both []any{slog.Attr} and []any{key, value} shapes.
func logAttrsMap(attrs []any) map[string]string {
	out := make(map[string]string)
	for i := 0; i < len(attrs); i++ {
		switch v := attrs[i].(type) {
		case slog.Attr:
			if v.Value.Kind() == slog.KindString {
				out[v.Key] = v.Value.String()
			}
		case string:
			if i+1 < len(attrs) {
				if s, ok := attrs[i+1].(string); ok {
					out[v] = s
					i++
				}
			}
		}
	}
	return out
}

func TestLogAttrsMatchesCurrentSpan(t *testing.T) {
	newTestProvider(t)

	var (
		handlerSC trace.SpanContext
		attrs     []any
	)
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerSC = trace.SpanContextFromContext(r.Context())
		attrs = LogAttrs(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !handlerSC.IsValid() {
		t.Fatal("handler received no valid span context")
	}
	if attrs == nil {
		t.Fatal("LogAttrs inside a span returned nil")
	}

	got := logAttrsMap(attrs)
	if want := handlerSC.TraceID().String(); got["trace_id"] != want {
		t.Fatalf("trace_id = %q, want %q", got["trace_id"], want)
	}
	if want := handlerSC.SpanID().String(); got["span_id"] != want {
		t.Fatalf("span_id = %q, want %q", got["span_id"], want)
	}
}

func TestLogAttrsWithoutSpanReturnsNil(t *testing.T) {
	if attrs := LogAttrs(context.Background()); attrs != nil {
		t.Fatalf("LogAttrs without a span = %v, want nil", attrs)
	}
}

func TestMiddlewarePassesThroughHandlerStatus(t *testing.T) {
	newTestProvider(t)

	const body = "boom"
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, body, http.StatusInternalServerError)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got := rec.Body.String(); got != body+"\n" {
		t.Fatalf("body = %q, want %q", got, body+"\n")
	}
}
