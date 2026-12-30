package telemetry

// R2 structured-log contract (TASK-34.12 round 2; Devil F2; FR-034, AC #2;
// observability.md 5, 11.3). Implemented by smith; the pinned seam is:
//
//   - func WithLogWriter(w io.Writer) Option
//     // test seam for Setup: the installed default logger writes to w.
//   - Setup installs a JSON slog default logger (slog.SetDefault) with the
//     base attribute component = cfg.ServiceName. Without WithLogWriter it
//     writes to os.Stderr. Existing Setup calls without the new option keep
//     working unchanged.
//   - Middleware logs exactly one INFO line per request through that
//     default logger, correlated via LogAttrs: msg "http request", keys
//     exactly {time, level, msg, component, trace_id, span_id, method,
//     path, status}. trace_id/span_id identify the middleware span; status
//     is the numeric response status. The exact key set guarantees no
//     bodies, headers, tokens or other secrets are logged.
//
// The worker-side log line is pinned in internal/worker/telemetry_logs_test.go.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// logLines decodes every non-empty line of buf as a JSON object.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %v (%q)", err, line)
		}
		out = append(out, m)
	}
	return out
}

// wantKeys asserts the exact key set of a log line.
func wantKeys(t *testing.T, line map[string]any, keys ...string) {
	t.Helper()
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	for k := range line {
		if !want[k] {
			t.Errorf("log line carries unexpected key %q (secret surface); allowed: %v", k, keys)
		}
	}
	for k := range want {
		if _, ok := line[k]; !ok {
			t.Errorf("log line lacks key %q", k)
		}
	}
}

func TestSetupInstallsComponentJSONLogger(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	ctx := context.Background()
	shutdown, err := Setup(ctx, Config{ServiceName: "frontend"}, WithLogWriter(&buf))
	if err != nil {
		t.Fatalf("Setup with WithLogWriter: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		slog.SetDefault(old)
		resetGlobals()
	})

	slog.Default().Info("probe")
	lines := logLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("log lines = %d, want 1 (Setup must install a writing default logger)", len(lines))
	}
	wantKeys(t, lines[0], "time", "level", "msg", "component")
	if lines[0]["component"] != "frontend" {
		t.Errorf("component = %v, want frontend (base attribute from ServiceName)", lines[0]["component"])
	}
	if lines[0]["msg"] != "probe" || lines[0]["level"] != "INFO" {
		t.Errorf("line = %v, want msg=probe level=INFO", lines[0])
	}
}

func TestMiddlewareLogsCorrelatedRequestLine(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	rec := tracetest.NewSpanRecorder()
	ctx := context.Background()
	shutdown, err := Setup(ctx, Config{ServiceName: "frontend"}, WithSpanRecorder(rec), WithLogWriter(&buf))
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		slog.SetDefault(old)
		resetGlobals()
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/calculate", nil)
	req.Header.Set("traceparent", fixedTraceparent)
	Middleware(handler).ServeHTTP(httptest.NewRecorder(), req)

	lines := logLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("middleware log lines = %d, want exactly 1 per request", len(lines))
	}
	line := lines[0]
	wantKeys(t, line, "time", "level", "msg", "component", "trace_id", "span_id", "method", "path", "status")
	if line["msg"] != "http request" || line["level"] != "INFO" || line["component"] != "frontend" {
		t.Errorf("line = %v, want msg=http request level=INFO component=frontend", line)
	}
	if line["trace_id"] != fixedTraceID {
		t.Errorf("trace_id = %v, want %s", line["trace_id"], fixedTraceID)
	}
	s := spanByName(t, rec, "POST /api/calculate")
	if line["span_id"] != s.SpanContext().SpanID().String() {
		t.Errorf("span_id = %v, want the middleware span %s", line["span_id"], s.SpanContext().SpanID())
	}
	if line["method"] != "POST" || line["path"] != "/api/calculate" {
		t.Errorf("method/path = %v/%v, want POST /api/calculate", line["method"], line["path"])
	}
	if line["status"] != float64(http.StatusAccepted) {
		t.Errorf("status = %v, want 202", line["status"])
	}
}
