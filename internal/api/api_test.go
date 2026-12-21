package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// --- hand-written fakes -----------------------------------------------------

type submitCall struct {
	operator string
	left     string
	right    string
}

type fakeSubmitter struct {
	calls []submitCall
	id    string
	err   error
}

func (f *fakeSubmitter) Submit(_ context.Context, operator, left, right string) (string, error) {
	f.calls = append(f.calls, submitCall{operator: operator, left: left, right: right})
	return f.id, f.err
}

type fakeResults struct {
	gotID  string
	result Result
	err    error
}

func (f *fakeResults) Result(_ context.Context, id string) (Result, error) {
	f.gotID = id
	return f.result, f.err
}

type fakeHistory struct {
	gotLimit int
	entries  []Entry
	err      error
}

func (f *fakeHistory) History(_ context.Context, limit int) ([]Entry, error) {
	f.gotLimit = limit
	return f.entries, f.err
}

type fakeHealth struct {
	err error
}

func (f *fakeHealth) Healthy(context.Context) error { return f.err }

// --- helpers ---------------------------------------------------------------

type depsFixture struct {
	deps    Deps
	sub     *fakeSubmitter
	results *fakeResults
	history *fakeHistory
	health  *fakeHealth
}

func newFixture() *depsFixture {
	f := &depsFixture{
		sub:     &fakeSubmitter{id: "calc-1"},
		results: &fakeResults{},
		history: &fakeHistory{},
		health:  &fakeHealth{},
	}
	f.deps = Deps{
		Submitter: f.sub,
		Results:   f.results,
		History:   f.history,
		Health:    f.health,
	}
	return f
}

func doJSON(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

type errorBody struct {
	Detail string `json:"detail"`
	Code   string `json:"code"`
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	assertJSONContentType(t, rec)
	var eb errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &eb); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if eb.Detail == "" {
		t.Errorf("error response has empty detail: %s", rec.Body.String())
	}
	if eb.Code == "" {
		t.Errorf("error response has empty code: %s", rec.Body.String())
	}
	return eb
}

// --- POST /api/calculate ----------------------------------------------------

func TestSubmitValidReturnsAccepted(t *testing.T) {
	f := newFixture()
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodPost, "/api/calculate",
		`{"operator":"+","left":"2","right":"3"}`)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}
	assertJSONContentType(t, rec)

	var got struct {
		CalculationID string `json:"calculation_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode accepted body %q: %v", rec.Body.String(), err)
	}
	if got.CalculationID != "calc-1" {
		t.Errorf("calculation_id = %q, want %q", got.CalculationID, "calc-1")
	}

	if len(f.sub.calls) != 1 {
		t.Fatalf("Submit called %d times, want 1", len(f.sub.calls))
	}
	if want := (submitCall{operator: "+", left: "2", right: "3"}); f.sub.calls[0] != want {
		t.Errorf("Submit called with %+v, want %+v", f.sub.calls[0], want)
	}
}

func TestSubmitInvalidInputReturnsBadRequest(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"invalid JSON", `{"operator":`},
		{"unknown operator", `{"operator":"%","left":"2","right":"3"}`},
		{"empty operand", `{"operator":"+","left":"","right":"3"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			h := New(f.deps)

			rec := doJSON(t, h, http.MethodPost, "/api/calculate", tc.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			decodeError(t, rec)

			if len(f.sub.calls) != 0 {
				t.Errorf("Submit was called %d times for invalid input, want 0", len(f.sub.calls))
			}
		})
	}
}

// TestSubmitRejectsOversizedBody pins NFR-002: request bodies are bounded.
// The API answers a body above 64 KiB with 413 and the shared error object
// and never forwards it to the submitter. A body just below the limit is
// still accepted, so the bound is not set too small.
func TestSubmitRejectsOversizedBody(t *testing.T) {
	const limit = 64 * 1024

	t.Run("above limit returns 413", func(t *testing.T) {
		f := newFixture()
		h := New(f.deps)

		oversized := `{"operator":"+","left":"` + strings.Repeat("1", 70*1024) + `","right":"3"}`
		if len(oversized) <= limit {
			t.Fatalf("test body is %d bytes, want more than %d", len(oversized), limit)
		}

		rec := doJSON(t, h, http.MethodPost, "/api/calculate", oversized)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
		}
		decodeError(t, rec)

		if len(f.sub.calls) != 0 {
			t.Errorf("Submit was called %d times for an oversized body, want 0", len(f.sub.calls))
		}
	})

	t.Run("below limit is accepted", func(t *testing.T) {
		f := newFixture()
		h := New(f.deps)

		underLimit := `{"operator":"+","left":"` + strings.Repeat("1", 60*1024) + `","right":"3"}`
		if len(underLimit) >= limit {
			t.Fatalf("test body is %d bytes, want less than %d", len(underLimit), limit)
		}

		rec := doJSON(t, h, http.MethodPost, "/api/calculate", underLimit)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusAccepted, rec.Body.String())
		}
		if len(f.sub.calls) != 1 {
			t.Errorf("Submit called %d times for an in-limit body, want 1", len(f.sub.calls))
		}
	})
}

// wrappedErr proves the mapping unwraps instead of matching a concrete type.
type wrappedErr struct{ err error }

func (w wrappedErr) Error() string { return "wrapped: " + w.err.Error() }
func (w wrappedErr) Unwrap() error { return w.err }

func TestSubmitInvalidInputReturnsBadRequestWithDetail(t *testing.T) {
	f := newFixture()
	f.sub.err = wrappedErr{&InvalidInputError{Detail: "division by zero"}}
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodPost, "/api/calculate",
		`{"operator":"/","left":"1","right":"0"}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	eb := decodeError(t, rec)
	if eb.Code != "INVALID_OPERAND" {
		t.Errorf("code = %q, want %q", eb.Code, "INVALID_OPERAND")
	}
	if eb.Detail != "division by zero" {
		t.Errorf("detail = %q, want %q", eb.Detail, "division by zero")
	}
}

func TestSubmitOverloadReturnsServiceUnavailable(t *testing.T) {
	f := newFixture()
	f.sub.err = ErrOverload
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodPost, "/api/calculate",
		`{"operator":"+","left":"2","right":"3"}`)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusServiceUnavailable, rec.Body.String())
	}
	decodeError(t, rec)
}

// --- GET /api/results/{calculation_id} --------------------------------------

func TestResultFound(t *testing.T) {
	f := newFixture()
	f.results.result = Result{CalculationID: "calc-1", Status: "done", Result: "5"}
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodGet, "/api/results/calc-1", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertJSONContentType(t, rec)

	var got struct {
		CalculationID string `json:"calculation_id"`
		Status        string `json:"status"`
		Result        string `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode result body %q: %v", rec.Body.String(), err)
	}
	if got.CalculationID != "calc-1" {
		t.Errorf("calculation_id = %q, want %q", got.CalculationID, "calc-1")
	}
	if got.Status != "done" {
		t.Errorf("status = %q, want %q", got.Status, "done")
	}
	if got.Result != "5" {
		t.Errorf("result = %q, want %q", got.Result, "5")
	}

	if f.results.gotID != "calc-1" {
		t.Errorf("Result called with id %q, want %q", f.results.gotID, "calc-1")
	}
}

func TestResultNotFound(t *testing.T) {
	f := newFixture()
	f.results.err = ErrNotFound
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodGet, "/api/results/unknown", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	decodeError(t, rec)
}

func TestResultTimeout(t *testing.T) {
	f := newFixture()
	f.results.err = ErrTimeout
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodGet, "/api/results/calc-1", "")

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusGatewayTimeout, rec.Body.String())
	}
	decodeError(t, rec)
}

// --- GET /api/history ------------------------------------------------------

func TestHistoryNewestFirstWithLimit(t *testing.T) {
	f := newFixture()
	newest := Entry{
		CalculationID: "calc-new",
		Operator:      "+",
		Left:          "2",
		Right:         "3",
		Result:        "5",
		CreatedAt:     time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
	}
	older := Entry{
		CalculationID: "calc-old",
		Operator:      "-",
		Left:          "3",
		Right:         "1",
		Result:        "2",
		CreatedAt:     time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC),
	}
	f.history.entries = []Entry{newest, older}
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodGet, "/api/history", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertJSONContentType(t, rec)

	var got []struct {
		CalculationID string `json:"calculation_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode history body %q: %v", rec.Body.String(), err)
	}
	if len(got) != 2 {
		t.Fatalf("history length = %d, want 2", len(got))
	}
	if got[0].CalculationID != "calc-new" || got[1].CalculationID != "calc-old" {
		t.Errorf("history order = [%q %q], want [calc-new calc-old]", got[0].CalculationID, got[1].CalculationID)
	}

	if f.history.gotLimit != 10 {
		t.Errorf("History called with limit %d, want 10", f.history.gotLimit)
	}
}

// --- GET /api/health -------------------------------------------------------

func TestHealth(t *testing.T) {
	cases := []struct {
		name       string
		healthErr  error
		wantStatus int
	}{
		{"healthy", nil, http.StatusOK},
		{"unhealthy", context.DeadlineExceeded, http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			f.health.err = tc.healthErr
			h := New(f.deps)

			rec := doJSON(t, h, http.MethodGet, "/api/health", "")

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			assertJSONContentType(t, rec)

			var got struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode health body %q: %v", rec.Body.String(), err)
			}
			if got.Status == "" {
				t.Errorf("health response has no status: %s", rec.Body.String())
			}
		})
	}
}

// --- routing ---------------------------------------------------------------

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	f := newFixture()
	h := New(f.deps)

	rec := doJSON(t, h, http.MethodGet, "/api/does-not-exist", "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
