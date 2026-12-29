package worker

// R2 async-trace contract for the result worker (TASK-34.12 round 2;
// Devil F1/F3; FR-034, AC #2; observability.md 11.1-11.2). Implemented by
// smith on top of internal/telemetry; the pinned behavior is:
//
//   - ProcessJob extracts the W3C "traceparent" from the job payload JSON
//     (the carrier pinned in internal/backend/telemetry_async_test.go) and
//     starts the span "worker.process_job" as a child of the carried
//     context. The job-span context is passed to JobDispatcher.Calculate,
//     ResultStore.UpdateResult and ResultPublisher.Publish.
//   - Under the job span it creates the child spans "store.update"
//     (wrapping UpdateResult) and "stream.publish" (wrapping the result
//     Publish), in this order, all in the carried trace.
//   - The result entry stays exactly {calculation_id, payload} and the
//     result payload exactly {status, result} / {status, error{...}} —
//     even with an active trace. No traceparent is added to the result
//     payload; processjob_test.go pins these shapes and must stay green.
//   - Without a traceparent in the payload the legacy path stays span-free
//     (no worker.process_job/store.update/stream.publish spans).
//   - operator.Client.Calculate injects the caller's traceparent into the
//     outgoing HTTP request (pinned in internal/operator), so the operator
//     server span joins the same trace. The chain test below proves the
//     whole async half backend -> stream -> worker -> operator is one
//     connected trace (F3: the worker/client SENDS, not only receives).
//
// All tests use in-memory recorders, fakes and a loopback httptest operator;
// no external service or collector is involved.

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"go.opentelemetry.io/otel"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	nooptrace "go.opentelemetry.io/otel/trace/noop"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	asyncTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	asyncTraceID     = "4bf92f3577b34da6a3ce929d0e0e4736"
	asyncSpanID      = "00f067aa0ba902b7"
)

// installWorkerTelemetry installs Setup with an in-memory span recorder and
// restores the globals on cleanup.
func installWorkerTelemetry(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	ctx := context.Background()
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: "result-worker"}, telemetry.WithSpanRecorder(rec))
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		_ = shutdown(ctx)
		otel.SetTracerProvider(nooptrace.NewTracerProvider())
		otel.SetMeterProvider(noopmetric.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
	return rec
}

// asyncDispatcher records the context it was called with.
type asyncDispatcher struct {
	ctx    context.Context
	result string
	err    error
}

func (d *asyncDispatcher) Calculate(ctx context.Context, _, _, _ string) (string, error) {
	d.ctx = ctx
	return d.result, d.err
}

// spansByName collects all ended spans with the given name.
func spansByName(rec *tracetest.SpanRecorder, name string) []sdktrace.ReadOnlySpan {
	var out []sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.Name() == name {
			out = append(out, s)
		}
	}
	return out
}

func TestProcessJobContinuesJobTrace(t *testing.T) {
	rec := installWorkerTelemetry(t)
	d := &asyncDispatcher{result: "5"}
	s := &fakeStore{}
	p := &fakePublisher{}
	payload := `{"operator":"+","left":"2","right":"3","traceparent":"` + asyncTraceparent + `"}`

	if err := ProcessJob(context.Background(), d, s, p, "results", jobEntry("id-1", payload)); err != nil {
		t.Fatalf("ProcessJob: %v", err)
	}

	jobs := spansByName(rec, "worker.process_job")
	if len(jobs) != 1 {
		t.Fatalf("worker.process_job spans = %d, want 1 (extracted from the payload traceparent)", len(jobs))
	}
	job := jobs[0]
	if job.SpanContext().TraceID().String() != asyncTraceID {
		t.Errorf("job trace = %s, want %s", job.SpanContext().TraceID(), asyncTraceID)
	}
	if job.Parent().SpanID().String() != asyncSpanID {
		t.Errorf("job parent = %s, want the carried span %s", job.Parent().SpanID(), asyncSpanID)
	}

	for _, name := range []string{"store.update", "stream.publish"} {
		spans := spansByName(rec, name)
		if len(spans) != 1 {
			t.Fatalf("%s spans = %d, want 1 under the job span", name, len(spans))
		}
		if spans[0].Parent().SpanID() != job.SpanContext().SpanID() {
			t.Errorf("%s parent = %s, want the job span %s", name, spans[0].Parent().SpanID(), job.SpanContext().SpanID())
		}
		if spans[0].SpanContext().TraceID() != job.SpanContext().TraceID() {
			t.Errorf("%s is not in the job trace", name)
		}
	}

	if d.ctx == nil {
		t.Fatal("Calculate was not called")
	}
	dispatchSC := trace.SpanFromContext(d.ctx).SpanContext()
	if dispatchSC.SpanID() != job.SpanContext().SpanID() {
		t.Errorf("Calculate context span = %s, want the job span %s (so the operator call joins the trace)", dispatchSC.SpanID(), job.SpanContext().SpanID())
	}

	// The result shapes stay exactly as the legacy contract pins them.
	if len(p.gotValues) != 2 || p.gotValues["calculation_id"] != "id-1" {
		t.Fatalf("result entry = %v, want exactly calculation_id and payload", p.gotValues)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(p.gotValues["payload"]), &result); err != nil {
		t.Fatalf("result payload is not JSON: %v", err)
	}
	if !reflect.DeepEqual(result, map[string]any{"status": "done", "result": "5"}) {
		t.Errorf("result payload = %v, want exactly {status:done, result:5} (no traceparent)", result)
	}
}

func TestProcessJobWithoutTraceparentStaysSpanFree(t *testing.T) {
	rec := installWorkerTelemetry(t)
	d := &asyncDispatcher{result: "5"}

	if err := ProcessJob(context.Background(), d, &fakeStore{}, &fakePublisher{}, "results",
		jobEntry("id-1", `{"operator":"+","left":"2","right":"3"}`)); err != nil {
		t.Fatalf("ProcessJob: %v", err)
	}
	for _, s := range rec.Ended() {
		switch s.Name() {
		case "worker.process_job", "store.update", "stream.publish":
			t.Errorf("span %q started without a carried traceparent; legacy path must stay span-free", s.Name())
		}
	}
}

// chainStore and chainPublisher are the backend-side fakes for the chain.
type chainStore struct{}

func (chainStore) Save(context.Context, store.Calculation) error { return nil }

type chainPublisher struct{ values []map[string]string }

func (p *chainPublisher) Publish(_ context.Context, _ string, values map[string]string) error {
	p.values = append(p.values, values)
	return nil
}

func TestAsyncChainBackendWorkerOperatorShareOneTrace(t *testing.T) {
	rec := installWorkerTelemetry(t)

	// backend: submit under an active request span.
	pub := &chainPublisher{}
	svc := backend.NewService(chainStore{}, pub, "calculations", nil)
	ctx, submit := otel.Tracer("chain-test").Start(context.Background(), "frontend-request")
	if _, err := svc.SubmitCalculation(ctx, &grpcapi.SubmitCalculationRequest{Operator: "+", Left: "2", Right: "3"}); err != nil {
		t.Fatalf("SubmitCalculation: %v", err)
	}
	submit.End()
	submitSC := submit.SpanContext()
	if len(pub.values) != 1 {
		t.Fatalf("backend published %d entries, want 1", len(pub.values))
	}

	// worker: process the published entry against a real loopback operator.
	srv := httptest.NewServer(operator.New())
	t.Cleanup(srv.Close)
	d := operator.NewClient(srv.URL, srv.Client())
	entry := stream.Entry{ID: "1-0", Values: pub.values[0]}
	if err := ProcessJob(context.Background(), d, &fakeStore{}, &fakePublisher{}, "results", entry); err != nil {
		t.Fatalf("ProcessJob: %v", err)
	}

	// Every span of the async half lives in the submission trace.
	ended := rec.Ended()
	if len(ended) == 0 {
		t.Fatal("no spans recorded for the async chain")
	}
	byID := map[string]sdktrace.ReadOnlySpan{}
	for _, s := range ended {
		if s.SpanContext().TraceID() != submitSC.TraceID() {
			t.Errorf("span %q trace = %s, want the submission trace %s (one connected trace)", s.Name(), s.SpanContext().TraceID(), submitSC.TraceID())
		}
		byID[s.SpanContext().SpanID().String()] = s
	}
	for _, name := range []string{"store.save", "worker.process_job", "store.update", "POST /add"} {
		if len(spansByName(rec, name)) == 0 {
			t.Errorf("chain lacks the span %q", name)
		}
	}
	if len(spansByName(rec, "stream.publish")) != 2 {
		t.Errorf("stream.publish spans = %d, want 2 (backend job publish and worker result publish)", len(spansByName(rec, "stream.publish")))
	}

	// Walk the parent chain from the operator span up to the submission
	// span; the worker job span must be on the path.
	ops := spansByName(rec, "POST /add")
	if len(ops) != 1 {
		t.Fatalf("POST /add spans = %d, want 1", len(ops))
	}
	cur := ops[0]
	sawJob := false
	for i := 0; i < 10; i++ {
		if cur.SpanContext().SpanID() == submitSC.SpanID() {
			break
		}
		if cur.Name() == "worker.process_job" {
			sawJob = true
		}
		parent, ok := byID[cur.Parent().SpanID().String()]
		if !ok {
			t.Fatalf("parent chain of %q leaves the recorded trace at %s (broken chain)", cur.Name(), cur.Parent().SpanID())
		}
		cur = parent
	}
	if cur.SpanContext().SpanID() != submitSC.SpanID() {
		t.Fatal("operator span does not descend from the submission span within 10 hops")
	}
	if !sawJob {
		t.Error("worker.process_job is not on the parent chain between operator and submission")
	}
}
