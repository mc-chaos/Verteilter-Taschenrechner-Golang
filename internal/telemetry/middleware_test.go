package telemetry

// Contract tests for telemetry.Middleware (TASK-34.12; observability.md
// 11.1-11.3, 11.7, 11.9). The pinned seam is:
//
//   - func Middleware(next http.Handler) http.Handler
//
// Pinned behavior:
//
//   - Extracts an incoming W3C trace context from the request headers via
//     the global text map propagator and starts a SERVER span named
//     "<method> <path>" (e.g. "POST /api/calculate") as its child. Without
//     a traceparent header the span starts a new root trace.
//   - The span records the attributes http.request.method, url.path and
//     http.response.status_code. A response status >= 500 sets the span
//     status to error; below 500 it is not error.
//   - The handler response — status, body, headers, error codes — passes
//     through unchanged.
//   - Every response carries X-Trace-Id (the 32-hex trace ID) and a W3C
//     traceparent header whose span ID is the middleware span, so the
//     WebUI data-trace-id adoption works (observability.md 11.7). When the
//     span context is invalid (no SDK provider installed), both headers
//     are omitted instead of emitting empty or zero values.
//   - Records one http.server.duration histogram observation per request,
//     in seconds (unit "s"), with attributes method and route. route is
//     the matched ServeMux pattern when the wrapped handler routes through
//     a ServeMux with pattern registrations (e.g. "/api/results/{id}"),
//     otherwise the request URL path. Explicit bucket bounds make
//     p50/p95/p99 computable.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// traceparentRe matches a sampled version-00 traceparent with the fixed
// trace ID and an arbitrary span ID.
var traceparentRe = regexp.MustCompile(`^00-` + fixedTraceID + `-([0-9a-f]{16})-01$`)

// attrString returns the span attribute value for key, failing when absent.
func attrString(t *testing.T, s sdktrace.ReadOnlySpan, key string) string {
	t.Helper()
	for _, kv := range s.Attributes() {
		if string(kv.Key) == key {
			return kv.Value.String()
		}
	}
	t.Fatalf("span %q lacks attribute %q", s.Name(), key)
	return ""
}

// histogramPoint finds the http.server.duration data point for
// method/route and pins the instrument shape.
func histogramPoint(t *testing.T, reader *sdkmetric.ManualReader, method, route string) metricdata.HistogramDataPoint[float64] {
	t.Helper()
	rm := collect(t, reader)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "http.server.duration" {
				continue
			}
			if m.Unit != "s" {
				t.Errorf("http.server.duration unit = %q, want \"s\" (seconds)", m.Unit)
			}
			h, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("http.server.duration data = %T, want metricdata.Histogram[float64]", m.Data)
			}
			for _, dp := range h.DataPoints {
				mth, okM := dp.Attributes.Value("method")
				rt, okR := dp.Attributes.Value("route")
				if !okM || !okR {
					t.Fatal("http.server.duration data point lacks method or route attribute")
				}
				if mth.AsString() == method && rt.AsString() == route {
					if len(dp.Bounds) == 0 {
						t.Error("http.server.duration has no explicit bucket bounds; p50/p95/p99 are not computable")
					}
					var bucketTotal uint64
					for _, c := range dp.BucketCounts {
						bucketTotal += c
					}
					if bucketTotal != dp.Count {
						t.Errorf("bucket counts sum %d != count %d", bucketTotal, dp.Count)
					}
					return dp
				}
			}
		}
	}
	t.Fatalf("no http.server.duration data point for method=%q route=%q", method, route)
	return metricdata.HistogramDataPoint[float64]{}
}

func TestMiddlewareContinuesIncomingTraceparent(t *testing.T) {
	rec, _ := startTelemetry(t, "frontend")

	var inner trace.SpanContext
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner = trace.SpanFromContext(r.Context()).SpanContext()
		w.WriteHeader(http.StatusAccepted)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/calculate", nil)
	req.Header.Set("traceparent", fixedTraceparent)
	resp := httptest.NewRecorder()
	Middleware(handler).ServeHTTP(resp, req)

	if inner.TraceID().String() != fixedTraceID {
		t.Errorf("handler span trace ID = %s, want %s (child of the incoming traceparent)", inner.TraceID(), fixedTraceID)
	}
	if inner.SpanID().String() == fixedSpanID {
		t.Error("handler reuses the remote span ID, want a new server span")
	}

	s := spanByName(t, rec, "POST /api/calculate")
	if s.SpanKind() != trace.SpanKindServer {
		t.Errorf("span kind = %v, want server", s.SpanKind())
	}
	if s.Parent().SpanID().String() != fixedSpanID {
		t.Errorf("span parent = %s, want remote span %s", s.Parent().SpanID(), fixedSpanID)
	}
	if got := attrString(t, s, "http.request.method"); got != "POST" {
		t.Errorf("http.request.method = %q, want POST", got)
	}
	if got := attrString(t, s, "url.path"); got != "/api/calculate" {
		t.Errorf("url.path = %q, want /api/calculate", got)
	}
	if got := attrString(t, s, "http.response.status_code"); got != "202" {
		t.Errorf("http.response.status_code = %q, want 202", got)
	}

	if got := resp.Header().Get("X-Trace-Id"); got != fixedTraceID {
		t.Errorf("X-Trace-Id = %q, want %s", got, fixedTraceID)
	}
	tp := resp.Header().Get("traceparent")
	if !traceparentRe.MatchString(tp) {
		t.Fatalf("response traceparent = %q, want 00-%s-<span>-01", tp, fixedTraceID)
	}
	extracted := trace.SpanContextFromContext(
		propagation.TraceContext{}.Extract(context.Background(), propagation.HeaderCarrier(resp.Header())))
	if extracted.SpanID() != s.SpanContext().SpanID() {
		t.Errorf("response traceparent span ID = %s, want the middleware span %s", extracted.SpanID(), s.SpanContext().SpanID())
	}
}

func TestMiddlewareStartsRootTraceWithoutHeader(t *testing.T) {
	rec, _ := startTelemetry(t, "frontend")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	resp := httptest.NewRecorder()
	Middleware(handler).ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	s := spanByName(t, rec, "GET /api/health")
	if s.Parent().IsValid() {
		t.Errorf("span parent = %v, want no parent (root trace without traceparent)", s.Parent())
	}
	if !s.SpanContext().IsValid() {
		t.Fatal("root span context is invalid")
	}
	if got := resp.Header().Get("X-Trace-Id"); got != s.SpanContext().TraceID().String() {
		t.Errorf("X-Trace-Id = %q, want the root trace ID %s", got, s.SpanContext().TraceID())
	}
	if resp.Header().Get("traceparent") == "" {
		t.Error("response lacks the traceparent header")
	}
}

func TestMiddlewarePassesResponsesThrough(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		wantError bool
	}{
		{"accepted", http.StatusAccepted, `{"calculation_id":"id-1"}`, false},
		{"bad request", http.StatusBadRequest, `{"detail":"invalid JSON request body","code":"INVALID_REQUEST"}`, false},
		{"not found", http.StatusNotFound, `{"detail":"not found","code":"NOT_FOUND"}`, false},
		{"server error", http.StatusInternalServerError, `{"detail":"internal error","code":"INTERNAL_ERROR"}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, _ := startTelemetry(t, "frontend")
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Custom", "keep-me")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			resp := httptest.NewRecorder()
			Middleware(handler).ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/calculate", nil))

			if resp.Code != tc.status {
				t.Errorf("status = %d, want %d unchanged", resp.Code, tc.status)
			}
			if resp.Body.String() != tc.body {
				t.Errorf("body = %q, want %q verbatim", resp.Body.String(), tc.body)
			}
			if got := resp.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := resp.Header().Get("X-Custom"); got != "keep-me" {
				t.Errorf("X-Custom = %q, want keep-me (headers pass through)", got)
			}
			s := spanByName(t, rec, "POST /api/calculate")
			if tc.wantError && s.Status().Code != codes.Error {
				t.Errorf("span status = %v for %d, want error (>= 500)", s.Status().Code, tc.status)
			}
			if !tc.wantError && s.Status().Code == codes.Error {
				t.Errorf("span status = error for %d, want not-error (< 500)", tc.status)
			}
		})
	}
}

func TestMiddlewareRecordsHTTPDurationHistogram(t *testing.T) {
	_, reader := startTelemetry(t, "frontend")

	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux := http.NewServeMux()
	mux.HandleFunc("/api/results/{id}", ok)
	mux.HandleFunc("/api/health", ok)
	wrapped := Middleware(mux)

	wrapped.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/results/abc123", nil))
	dp := histogramPoint(t, reader, "GET", "/api/results/{id}")
	if dp.Count != 1 {
		t.Errorf("histogram count for the wildcard route = %d, want 1 (route is the pattern, not the raw path)", dp.Count)
	}

	wrapped.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if dp := histogramPoint(t, reader, "GET", "/api/health"); dp.Count != 1 {
		t.Errorf("histogram count for /api/health = %d, want 1", dp.Count)
	}

	// A plain handler without ServeMux routing falls back to the URL path.
	Middleware(ok).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/plain", nil))
	if dp := histogramPoint(t, reader, "GET", "/plain"); dp.Count != 1 {
		t.Errorf("histogram count for the plain handler = %d, want 1", dp.Count)
	}
}

func TestMiddlewareWithoutProviderOmitsTraceHeaders(t *testing.T) {
	resetGlobals()
	t.Cleanup(resetGlobals)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("short and stout"))
	})
	resp := httptest.NewRecorder()
	Middleware(handler).ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if resp.Code != http.StatusTeapot || resp.Body.String() != "short and stout" {
		t.Errorf("response = %d %q, want 418 short and stout (pass-through without SDK)", resp.Code, resp.Body.String())
	}
	if got := resp.Header().Get("X-Trace-Id"); got != "" {
		t.Errorf("X-Trace-Id = %q without a valid span, want omitted", got)
	}
	if got := resp.Header().Get("traceparent"); got != "" {
		t.Errorf("traceparent = %q without a valid span, want omitted", got)
	}
}
