package worker

// R2 structured-log contract for the result worker (TASK-34.12 round 2;
// Devil F2; FR-034, AC #2; observability.md 5, 11.3). Implemented by smith;
// the pinned behavior is:
//
//   - ProcessJob logs exactly one INFO line per terminal job outcome
//     (done/error) through the slog default logger installed by
//     telemetry.Setup (JSON, base attribute component = ServiceName,
//     writer seam telemetry.WithLogWriter): msg "job processed", keys
//     exactly {time, level, msg, component, trace_id, span_id,
//     calculation_id, status}.
//   - trace_id/span_id identify the worker.process_job span, so the line
//     correlates with the trace; status is "done" or "error". The exact
//     key set guarantees no operands, payloads, headers or secrets are
//     logged.
//
// The test uses the in-memory recorder/writer seams and fakes; no external
// service or collector is involved.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// installWorkerLogs installs Setup with recorder and log-writer seams and
// restores the globals and the previous default logger on cleanup.
func installWorkerLogs(t *testing.T) (*tracetest.SpanRecorder, *bytes.Buffer) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	var buf bytes.Buffer
	old := slog.Default()
	ctx := context.Background()
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "result-worker"},
		telemetry.WithSpanRecorder(rec), telemetry.WithLogWriter(&buf))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		slog.SetDefault(old)
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
	return rec, &buf
}

func TestProcessJobLogsCorrelatedLine(t *testing.T) {
	cases := []struct {
		name        string
		dispatchErr error
		result      string
		wantStatus  string
	}{
		{"done", nil, "5", "done"},
		{"error", &operator.RemoteError{StatusCode: 400, Code: "DIVISION_BY_ZERO", Detail: "division by zero"}, "", "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, buf := installWorkerLogs(t)
			d := &asyncDispatcher{result: tc.result, err: tc.dispatchErr}
			payload := `{"operator":"+","left":"2","right":"3","traceparent":"` + asyncTraceparent + `"}`

			if err := ProcessJob(context.Background(), d, &fakeStore{}, &fakePublisher{}, "results", jobEntry("id-1", payload)); err != nil {
				t.Fatalf("ProcessJob: %v", err)
			}

			lines := workerLogLines(t, buf)
			if len(lines) != 1 {
				t.Fatalf("worker log lines = %d, want exactly 1 per terminal outcome", len(lines))
			}
			line := lines[0]
			wantWorkerKeys(t, line, "time", "level", "msg", "component", "trace_id", "span_id", "calculation_id", "status")
			if line["msg"] != "job processed" || line["level"] != "INFO" || line["component"] != "result-worker" {
				t.Errorf("line = %v, want msg=job processed level=INFO component=result-worker", line)
			}
			if line["trace_id"] != asyncTraceID {
				t.Errorf("trace_id = %v, want %s", line["trace_id"], asyncTraceID)
			}
			jobs := spansByName(rec, "worker.process_job")
			if len(jobs) != 1 {
				t.Fatalf("worker.process_job spans = %d, want 1", len(jobs))
			}
			if line["span_id"] != jobs[0].SpanContext().SpanID().String() {
				t.Errorf("span_id = %v, want the job span %s", line["span_id"], jobs[0].SpanContext().SpanID())
			}
			if line["calculation_id"] != "id-1" || line["status"] != tc.wantStatus {
				t.Errorf("calculation_id/status = %v/%v, want id-1/%s", line["calculation_id"], line["status"], tc.wantStatus)
			}
		})
	}
}

// workerLogLines decodes every non-empty line of buf as a JSON object.
func workerLogLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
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

// wantWorkerKeys asserts the exact key set of a log line.
func wantWorkerKeys(t *testing.T, line map[string]any, keys ...string) {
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
