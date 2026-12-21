package frontend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/soap"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

const submitAction = "urn:verteilter-taschenrechner:soap:v1#SubmitCalculation"

func TestSOAPSubmitterSubmit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("SOAPAction"); got != submitAction {
			t.Errorf("SOAPAction = %q, want %q", got, submitAction)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		req, err := soap.DecodeSubmitRequest(body)
		if err != nil {
			t.Errorf("DecodeSubmitRequest: %v", err)
			return
		}
		if req.Operator != "+" || req.Left != "2" || req.Right != "3" {
			t.Errorf("request = %+v, want operator + left 2 right 3", req)
		}
		resp, err := soap.EncodeSubmitResponse(soap.SubmitResponse{Accepted: true, CalculationID: "calc-1"})
		if err != nil {
			t.Errorf("EncodeSubmitResponse: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	id, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "+", "2", "3")
	if err != nil {
		t.Fatalf("Submit() error = %v, want nil", err)
	}
	if id != "calc-1" {
		t.Fatalf("Submit() id = %q, want %q", id, "calc-1")
	}
}

func TestSOAPSubmitterSubmitFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault, err := soap.EncodeFault(soap.Fault{Code: "Client", Message: "INVALID_OPERAND: operand must not be empty"})
		if err != nil {
			t.Errorf("EncodeFault: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(fault)
	}))
	defer srv.Close()

	_, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "+", "", "3")
	if err == nil {
		t.Fatal("Submit() error = nil, want fault error")
	}
	if got := err.Error(); !contains(got, "INVALID_OPERAND") || !contains(got, "operand must not be empty") {
		t.Fatalf("Submit() error = %q, want it to carry the fault text", got)
	}
}

func TestSOAPSubmitterSubmitHTTPError(t *testing.T) {
	for _, status := range []int{http.StatusUnsupportedMediaType, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", status)
			}))
			defer srv.Close()

			if _, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "+", "2", "3"); err == nil {
				t.Fatalf("Submit() error = nil, want error for HTTP %d", status)
			}
		})
	}
}

func TestStreamResultsResult(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{"calculation_id": "other", "status": "done", "result": "1"}},
		{ID: "2-0", Values: map[string]string{"calculation_id": "calc-1", "status": "done", "result": "42"}},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err != nil {
		t.Fatalf("Result() error = %v, want nil", err)
	}
	want := api.Result{CalculationID: "calc-1", Status: "done", Result: "42"}
	if got != want {
		t.Fatalf("Result() = %+v, want %+v", got, want)
	}
}

func TestStreamResultsResultMissing(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{"calculation_id": "other", "status": "done", "result": "1"}},
	}}

	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if !errors.Is(err, api.ErrTimeout) {
		t.Fatalf("Result() error = %v, want api.ErrTimeout", err)
	}
}

func TestStreamResultsResultFromPayload(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{"calculation_id": "other", "payload": `{"status":"done","result":"1"}`}},
		{ID: "2-0", Values: map[string]string{"calculation_id": "calc-1", "payload": `{"status":"done","result":"5"}`}},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err != nil {
		t.Fatalf("Result() error = %v, want nil", err)
	}
	want := api.Result{CalculationID: "calc-1", Status: "done", Result: "5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Result() = %+v, want %+v", got, want)
	}
}

func TestStreamResultsResultFromPayloadError(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{
			"calculation_id": "calc-1",
			"payload":        `{"status":"error","error":{"code":"DIVISION_BY_ZERO","detail":"right operand must not be zero"}}`,
		}},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err != nil {
		t.Fatalf("Result() error = %v, want nil", err)
	}
	if got.Status != "error" {
		t.Fatalf("Result().Status = %q, want %q", got.Status, "error")
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal(Result()) error = %v", err)
	}
	var body struct {
		Error struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal(Result()) error = %v", err)
	}
	if body.Error.Code != "DIVISION_BY_ZERO" || body.Error.Detail != "right operand must not be zero" {
		t.Fatalf("Result() error = %+v, want code DIVISION_BY_ZERO and detail %q", body.Error, "right operand must not be zero")
	}
}

func TestStreamResultsResultFromPayloadMissing(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{"calculation_id": "other", "payload": `{"status":"done","result":"1"}`}},
	}}

	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if !errors.Is(err, api.ErrTimeout) {
		t.Fatalf("Result() error = %v, want api.ErrTimeout", err)
	}
}

// TestStreamResultsSkipsJobEntries proves that the job entry the backend
// writes first (operands, no status) is ignored: only the later result entry
// for the same calculation id carries the outcome.
func TestStreamResultsSkipsJobEntries(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{
			"calculation_id": "calc-1",
			"operator":       "+",
			"left":           "2",
			"right":          "3",
			"payload":        `{"operator":"+","left":"2","right":"3"}`,
		}},
		{ID: "2-0", Values: map[string]string{
			"calculation_id": "calc-1",
			"payload":        `{"status":"done","result":"5"}`,
		}},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err != nil {
		t.Fatalf("Result() error = %v, want nil", err)
	}
	want := api.Result{CalculationID: "calc-1", Status: "done", Result: "5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Result() = %+v, want %+v", got, want)
	}
}

// TestStreamResultsJobEntryOnlyTimesOut proves that a job entry alone is not
// mistaken for a result: without a result entry the wait ends in api.ErrTimeout
// instead of returning an empty status.
func TestStreamResultsJobEntryOnlyTimesOut(t *testing.T) {
	t.Setenv("RESULT_WAIT", "50ms")
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{
			"calculation_id": "calc-1",
			"operator":       "+",
			"left":           "2",
			"right":          "3",
			"payload":        `{"operator":"+","left":"2","right":"3"}`,
		}},
	}}

	got, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if !errors.Is(err, api.ErrTimeout) {
		t.Fatalf("Result() = %+v, error = %v, want api.ErrTimeout", got, err)
	}
}

func TestStreamResultsResultFromPayloadInvalid(t *testing.T) {
	r := &fakeStreamReader{entries: []stream.Entry{
		{ID: "1-0", Values: map[string]string{"calculation_id": "calc-1", "payload": `{"status":"done"`}},
	}}

	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if err == nil {
		t.Fatal("Result() error = nil, want an error for malformed payload JSON")
	}
	if errors.Is(err, api.ErrTimeout) {
		t.Fatalf("Result() error = %v, want a parse error, not api.ErrTimeout", err)
	}
}

func TestStreamResultsResultStreamError(t *testing.T) {
	wantErr := errors.New("redis down")
	r := &fakeStreamReader{err: wantErr}

	_, err := NewStreamResults(r, "results").Result(context.Background(), "calc-1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("Result() error = %v, want %v", err, wantErr)
	}
}

func TestHistory(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	src := &fakeHistorySource{calcs: []store.Calculation{
		{ID: "c-2", Operator: "-", Left: "5", Right: "3", Result: "2", Status: "done", CreatedAt: now},
		{ID: "c-1", Operator: "+", Left: "1", Right: "2", Result: "3", Status: "done", CreatedAt: now.Add(-time.Minute)},
	}}

	got, err := NewHistory(src).History(context.Background(), 5)
	if err != nil {
		t.Fatalf("History() error = %v, want nil", err)
	}
	if src.gotLimit != 5 {
		t.Fatalf("source limit = %d, want 5", src.gotLimit)
	}
	want := []api.Entry{
		{CalculationID: "c-2", Operator: "-", Left: "5", Right: "3", Result: "2", CreatedAt: now},
		{CalculationID: "c-1", Operator: "+", Left: "1", Right: "2", Result: "3", CreatedAt: now.Add(-time.Minute)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("History() = %+v, want %+v", got, want)
	}
}

func TestHistoryError(t *testing.T) {
	wantErr := errors.New("db down")
	src := &fakeHistorySource{err: wantErr}

	_, err := NewHistory(src).History(context.Background(), 10)
	if !errors.Is(err, wantErr) {
		t.Fatalf("History() error = %v, want %v", err, wantErr)
	}
}

// sessionContext builds a request context that carries sess, the same way
// auth.Middleware places it there.
func sessionContext(t *testing.T, sess auth.Session) context.Context {
	t.Helper()
	sessions := auth.NewMemoryStore()
	sessions.Put(context.Background(), "sess-1", sess)

	var ctx context.Context
	handler := auth.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ctx = r.Context()
	}), sessions)
	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "sess-1"})
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if ctx == nil {
		t.Fatal("auth.Middleware did not deliver a request context")
	}
	return ctx
}

func TestHistoryWithoutSessionUsesHistory(t *testing.T) {
	src := &fakeHistorySource{}

	if _, err := NewHistory(src).History(context.Background(), 5); err != nil {
		t.Fatalf("History() error = %v, want nil", err)
	}
	if want := []string{"History"}; !reflect.DeepEqual(src.calls, want) {
		t.Fatalf("source calls = %v, want %v", src.calls, want)
	}
	if src.gotLimit != 5 {
		t.Fatalf("source limit = %d, want 5", src.gotLimit)
	}
}

func TestHistoryUserSessionUsesOwnerHistory(t *testing.T) {
	src := &fakeHistorySource{}
	ctx := sessionContext(t, auth.Session{Sub: "u1", Name: "Ada", Role: "user"})

	if _, err := NewHistory(src).History(ctx, 7); err != nil {
		t.Fatalf("History() error = %v, want nil", err)
	}
	if want := []string{"HistoryForOwner"}; !reflect.DeepEqual(src.calls, want) {
		t.Fatalf("source calls = %v, want %v", src.calls, want)
	}
	if src.gotOwner != "u1" {
		t.Fatalf("source owner = %q, want %q", src.gotOwner, "u1")
	}
	if src.gotLimit != 7 {
		t.Fatalf("source limit = %d, want 7", src.gotLimit)
	}
}

func TestHistoryAdminSessionUsesAdminHistory(t *testing.T) {
	src := &fakeHistorySource{}
	ctx := sessionContext(t, auth.Session{Sub: "a1", Name: "Root", Role: "admin"})

	if _, err := NewHistory(src).History(ctx, 3); err != nil {
		t.Fatalf("History() error = %v, want nil", err)
	}
	if want := []string{"AdminHistory"}; !reflect.DeepEqual(src.calls, want) {
		t.Fatalf("source calls = %v, want %v", src.calls, want)
	}
	if src.gotLimit != 3 {
		t.Fatalf("source limit = %d, want 3", src.gotLimit)
	}
}

// TestHistoryMapsDescendingCalculations proves that the store rows arrive in
// their descending order and map field by field onto API entries.
func TestHistoryMapsDescendingCalculations(t *testing.T) {
	newest := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	older := newest.Add(-time.Hour)
	src := &fakeHistorySource{calcs: []store.Calculation{
		{ID: "c-3", Operator: "*", Left: "4", Right: "5", Result: "20", CreatedAt: newest},
		{ID: "c-2", Operator: "-", Left: "5", Right: "3", Result: "2", CreatedAt: older},
	}}

	got, err := NewHistory(src).History(context.Background(), 2)
	if err != nil {
		t.Fatalf("History() error = %v, want nil", err)
	}
	want := []api.Entry{
		{CalculationID: "c-3", Operator: "*", Left: "4", Right: "5", Result: "20", CreatedAt: newest},
		{CalculationID: "c-2", Operator: "-", Left: "5", Right: "3", Result: "2", CreatedAt: older},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("History() = %+v, want %+v", got, want)
	}
}

func TestHistoryPropagatesSourceErrors(t *testing.T) {
	wantErr := errors.New("db down")
	cases := []struct {
		name     string
		ctx      context.Context
		wantCall string
	}{
		{name: "without session", ctx: context.Background(), wantCall: "History"},
		{name: "user", ctx: sessionContext(t, auth.Session{Sub: "u1", Role: "user"}), wantCall: "HistoryForOwner"},
		{name: "admin", ctx: sessionContext(t, auth.Session{Sub: "a1", Role: "admin"}), wantCall: "AdminHistory"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := &fakeHistorySource{err: wantErr}

			_, err := NewHistory(src).History(tc.ctx, 10)
			if !errors.Is(err, wantErr) {
				t.Fatalf("History() error = %v, want %v", err, wantErr)
			}
			if want := []string{tc.wantCall}; !reflect.DeepEqual(src.calls, want) {
				t.Fatalf("source calls = %v, want %v", src.calls, want)
			}
		})
	}
}

func TestHealthHealthy(t *testing.T) {
	if err := NewHealth(fakePinger{}, "localhost:6379").Healthy(context.Background()); err != nil {
		t.Fatalf("Healthy() error = %v, want nil", err)
	}
}

func TestHealthUnhealthy(t *testing.T) {
	wantErr := errors.New("db down")
	if err := NewHealth(fakePinger{err: wantErr}, "localhost:6379").Healthy(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("Healthy() error = %v, want %v", err, wantErr)
	}
}

func TestSOAPSubmitterClientFaultIsInvalidInput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault, err := soap.EncodeFault(soap.Fault{Code: "Client", Message: "division by zero"})
		if err != nil {
			t.Errorf("EncodeFault: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(fault)
	}))
	defer srv.Close()

	_, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "/", "1", "0")
	if err == nil {
		t.Fatal("Submit() error = nil, want fault error")
	}
	var invalid *api.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("Submit() error = %v, want api.InvalidInputError", err)
	}
	if invalid.Detail != "division by zero" {
		t.Fatalf("InvalidInputError.Detail = %q, want %q", invalid.Detail, "division by zero")
	}
}

func TestSOAPSubmitterServerFaultIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault, err := soap.EncodeFault(soap.Fault{Code: "Server", Message: "backend exploded"})
		if err != nil {
			t.Errorf("EncodeFault: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(fault)
	}))
	defer srv.Close()

	_, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "+", "2", "3")
	if err == nil {
		t.Fatal("Submit() error = nil, want fault error")
	}
	var invalid *api.InvalidInputError
	if errors.As(err, &invalid) {
		t.Fatalf("Submit() error = %v, want a server fault, not api.InvalidInputError", err)
	}

	h := api.New(api.Deps{Submitter: stubSubmitter{err: err}})
	req := httptest.NewRequest(http.MethodPost, "/api/calculate",
		strings.NewReader(`{"operator":"+","left":"2","right":"3"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusServiceUnavailable, rec.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if body.Code != "UNAVAILABLE" {
		t.Fatalf("code = %q, want %q", body.Code, "UNAVAILABLE")
	}
}

// TestSOAPSubmitterOverloadedFaultMapsToServiceUnavailable proves the whole
// chain: a SOAP server fault with code OVERLOADED becomes an api.OverloadError
// carrying the fault message, and the REST API answers it with 503 and
// code OVERLOADED plus that message as detail.
func TestSOAPSubmitterOverloadedFaultMapsToServiceUnavailable(t *testing.T) {
	const faultMessage = "backend queue is full"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault, err := soap.EncodeFault(soap.Fault{Code: "OVERLOADED", Message: faultMessage})
		if err != nil {
			t.Errorf("EncodeFault: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(fault)
	}))
	defer srv.Close()

	_, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(context.Background(), "+", "2", "3")
	if err == nil {
		t.Fatal("Submit() error = nil, want overload fault error")
	}

	h := api.New(api.Deps{Submitter: stubSubmitter{err: err}})
	req := httptest.NewRequest(http.MethodPost, "/api/calculate",
		strings.NewReader(`{"operator":"+","left":"2","right":"3"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusServiceUnavailable, rec.Body.String())
	}
	var body struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if body.Code != "OVERLOADED" {
		t.Errorf("code = %q, want %q", body.Code, "OVERLOADED")
	}
	if body.Detail != faultMessage {
		t.Errorf("detail = %q, want %q", body.Detail, faultMessage)
	}
}

// stubSubmitter is a hand-written api.Submitter returning a fixed error.
type stubSubmitter struct{ err error }

func (s stubSubmitter) Submit(context.Context, string, string, string) (string, error) {
	return "", s.err
}

// fakeStreamReader is a hand-written StreamReader.
type fakeStreamReader struct {
	entries []stream.Entry
	err     error
}

func (f *fakeStreamReader) Read(ctx context.Context, streamName, lastID string, count int) ([]stream.Entry, error) {
	return f.entries, f.err
}

// fakeHistorySource is a hand-written HistorySource. It also offers the
// owner-aware methods so a test can observe which one the adapter picks.
type fakeHistorySource struct {
	calcs    []store.Calculation
	err      error
	gotLimit int
	gotOwner string
	calls    []string
}

func (f *fakeHistorySource) History(_ context.Context, limit int) ([]store.Calculation, error) {
	f.calls = append(f.calls, "History")
	f.gotLimit = limit
	return f.calcs, f.err
}

func (f *fakeHistorySource) HistoryForOwner(_ context.Context, ownerSub string, limit int) ([]store.Calculation, error) {
	f.calls = append(f.calls, "HistoryForOwner")
	f.gotOwner = ownerSub
	f.gotLimit = limit
	return f.calcs, f.err
}

func (f *fakeHistorySource) AdminHistory(_ context.Context, limit int) ([]store.Calculation, error) {
	f.calls = append(f.calls, "AdminHistory")
	f.gotLimit = limit
	return f.calcs, f.err
}

// fakePinger is a hand-written Pinger.
type fakePinger struct {
	err error
}

func (f fakePinger) PingContext(ctx context.Context) error {
	return f.err
}

// TestSOAPSubmitterInjectsTraceparent proves that Submit propagates the span
// in the context: the outgoing HTTP request carries a traceparent header whose
// trace id and span id are exactly those of the current span.
func TestSOAPSubmitterInjectsTraceparent(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	var gotTraceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		resp, err := soap.EncodeSubmitResponse(soap.SubmitResponse{Accepted: true, CalculationID: "calc-1"})
		if err != nil {
			t.Errorf("EncodeSubmitResponse: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		_, _ = w.Write(resp)
	}))
	defer srv.Close()

	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(tracetest.NewSpanRecorder()))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	ctx, span := tp.Tracer("frontend-test").Start(context.Background(), "submit")
	defer span.End()
	wantTraceID := span.SpanContext().TraceID().String()
	wantSpanID := span.SpanContext().SpanID().String()

	if _, err := NewSOAPSubmitter(srv.URL, srv.Client()).Submit(ctx, "+", "2", "3"); err != nil {
		t.Fatalf("Submit() error = %v, want nil", err)
	}

	if gotTraceparent == "" {
		t.Fatal("HTTP request carried no traceparent header")
	}
	parts := strings.Split(gotTraceparent, "-")
	if len(parts) != 4 {
		t.Fatalf("traceparent = %q, want the 4-field W3C format", gotTraceparent)
	}
	if parts[1] != wantTraceID {
		t.Errorf("traceparent trace id = %q, want %q", parts[1], wantTraceID)
	}
	if parts[2] != wantSpanID {
		t.Errorf("traceparent span id = %q, want %q", parts[2], wantSpanID)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
