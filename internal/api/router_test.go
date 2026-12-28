package api

// Contract tests for the frontend REST/JSON router (TASK-34.9; SPECS 7.1,
// 7.5; FR-012..FR-015; docs/specs/rest.yaml; ADR-013; architecture 9).
// Implemented by smith; the pinned seam is:
//
//   - type Identity struct { Sub, Name string }
//   - var ErrNoSession = errors.New(...)   // matchable with errors.Is
//   - type Session interface { Identity(r *http.Request) (Identity, error) }
//   - type Store interface {
//         Result(ctx context.Context, id string) (store.Calculation, error)
//         HistoryForOwner(ctx context.Context, ownerSub string, limit int) ([]store.Calculation, error)
//     }                                    // satisfied by *store.Postgres
//   - type ResultWaiter interface {
//         WaitResult(ctx context.Context, calculationID string) (frontend.Result, error)
//     }                                    // satisfied by *frontend.StreamConsumer
//   - type Checker interface { Check(ctx context.Context) error }
//   - type HealthCheckers struct { Backend, PostgreSQL, Redis Checker }
//   - type Deps struct {
//         Session   Session
//         Submitter frontend.Submitter
//         Results   ResultWaiter
//         Store     Store
//         Health    HealthCheckers
//     }
//   - func NewRouter(d Deps) http.Handler
//
// Pinned behavior (rest.yaml + SPECS 7.5 + architecture 9):
//
//   - Every response is JSON with Content-Type "application/json" (the
//     internal/operator convention). Every error body is exactly
//     {"detail": <non-empty string>, "code": <stable code>} — no extra keys.
//   - Session seam (ADR-013): /api/calculate, /api/results/{id} and
//     /api/history require an identity; any Session error (including
//     ErrNoSession) answers 401 UNAUTHENTICATED before the body is read or
//     any dependency is called. /api/health never consults the session.
//   - Method mismatch on a known route answers 405 METHOD_NOT_ALLOWED with
//     detail "method not allowed" at routing level, before the session
//     check (internal/operator convention). Unknown paths answer 404
//     NOT_FOUND.
//   - POST /api/calculate: body bounded to 64 KiB; larger answers 413
//     INVALID_REQUEST "request body too large" (internal/operator readBody
//     convention), exactly 64 KiB is accepted. The request Content-Type
//     must be application/json (parameters allowed); otherwise 400
//     INVALID_REQUEST. Malformed JSON, missing operator/left/right,
//     non-string fields and unknown fields answer 400 INVALID_REQUEST
//     without calling the submitter (rest.yaml additionalProperties:false).
//     An operator outside + - * / answers 400 INVALID_OPERATOR locally —
//     architecture 9 maps every backend invalid_argument to
//     INVALID_OPERAND, so local operator validation is the only source of
//     INVALID_OPERATOR. Operand content is validated by the backend: the
//     handler forwards operator/left/right plus the session identity as
//     OwnerSub/OwnerName and maps *frontend.SubmitError to its
//     Status/Code/Detail verbatim; any other submitter error answers 503
//     UNAVAILABLE. Success answers 202 with exactly {"calculation_id": ...}.
//   - GET /api/results/{id}: Store.Result distinguishes unknown IDs
//     (store.ErrNotFound -> 404 NOT_FOUND) from accepted ones; other store
//     errors answer 500 INTERNAL_ERROR. The path value is passed through
//     unchanged (no local UUID validation; an unknown ID is a 404).
//     WaitResult runs under a 5 s context deadline (the waiting window);
//     frontend.ErrResultTimeout answers 504 TIMEOUT, other waiter errors
//     500 INTERNAL_ERROR. A result answers 200 with exactly
//     {"calculation_id","status","result"} for done and
//     {"calculation_id","status","error":{"code","detail"}} for
//     error/timeout. rest.yaml defines no X-Result-Source header, so none
//     is asserted.
//   - GET /api/history: HistoryForOwner(ctx, identity.Sub, 10); the answer
//     is a JSON array (empty -> []), newest first in store order, each
//     entry exactly {calculation_id, operator, left, right, result,
//     created_at}; created_at is RFC3339 in UTC. Store errors answer 500
//     INTERNAL_ERROR.
//   - GET /api/health: aggregates frontend (always "ok", it is serving),
//     backend, postgresql and redis. Dependency values are "ok" or
//     "unavailable" (smallest spec-conformant choice; rest.yaml only
//     requires strings). All healthy -> 200 {"status":"ok",...}; any
//     failure -> 503 {"status":"degraded",...}. Each checker runs under a
//     2 s timeout (cmd/backend convention) and its context is canceled
//     when the check finishes (no leak).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
)

const apiCalcID = "3f2b8c1e-9d4a-4b7e-8c2f-1a5d6e7f8a90"

const validCalcBody = `{"operator":"+","left":"42","right":"-7"}`

// --- fakes -------------------------------------------------------------

type fakeSession struct {
	mu    sync.Mutex
	id    Identity
	err   error
	calls int
}

func (f *fakeSession) Identity(*http.Request) (Identity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.id, f.err
}

func (f *fakeSession) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type fakeSubmitter struct {
	mu  sync.Mutex
	got []frontend.SubmitRequest
	id  string
	err error
}

func (f *fakeSubmitter) Submit(_ context.Context, req frontend.SubmitRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, req)
	return f.id, f.err
}

func (f *fakeSubmitter) requests() []frontend.SubmitRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]frontend.SubmitRequest(nil), f.got...)
}

type fakeWaiter struct {
	mu       sync.Mutex
	gotID    string
	calls    int
	deadline time.Time
	hasDL    bool
	callTime time.Time
	res      frontend.Result
	err      error
}

func (f *fakeWaiter) WaitResult(ctx context.Context, id string) (frontend.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.gotID = id
	f.callTime = time.Now()
	f.deadline, f.hasDL = ctx.Deadline()
	return f.res, f.err
}

type fakeStore struct {
	mu         sync.Mutex
	resultCalc store.Calculation
	resultErr  error
	gotResult  string
	resultCall int
	history    []store.Calculation
	historyErr error
	gotOwner   string
	gotLimit   int
	histCall   int
	// AdminHistory fields (TASK-34.10 extends the Store seam).
	adminHistory []store.Calculation
	adminErr     error
	adminLimit   int
	adminCall    int
}

func (f *fakeStore) Result(_ context.Context, id string) (store.Calculation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resultCall++
	f.gotResult = id
	return f.resultCalc, f.resultErr
}

func (f *fakeStore) HistoryForOwner(_ context.Context, ownerSub string, limit int) ([]store.Calculation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.histCall++
	f.gotOwner = ownerSub
	f.gotLimit = limit
	return f.history, f.historyErr
}

// AdminHistory records the admin-union read (TASK-34.10).
func (f *fakeStore) AdminHistory(_ context.Context, limit int) ([]store.Calculation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.adminCall++
	f.adminLimit = limit
	return f.adminHistory, f.adminErr
}

type fakeChecker struct {
	mu    sync.Mutex
	err   error
	hang  bool
	ctx   context.Context
	calls int
}

func (f *fakeChecker) Check(ctx context.Context) error {
	f.mu.Lock()
	f.calls++
	f.ctx = ctx
	hang, err := f.hang, f.err
	f.mu.Unlock()
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (f *fakeChecker) capturedCtx() context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ctx
}

// testRig bundles the fakes with a router built from them.
type testRig struct {
	session *fakeSession
	sub     *fakeSubmitter
	waiter  *fakeWaiter
	store   *fakeStore
	backend *fakeChecker
	pg      *fakeChecker
	redis   *fakeChecker
	h       http.Handler
}

func newRig(t *testing.T) *testRig {
	t.Helper()
	rig := &testRig{
		session: &fakeSession{id: Identity{Sub: "sub-123", Name: "Alice"}},
		sub:     &fakeSubmitter{id: apiCalcID},
		waiter: &fakeWaiter{res: frontend.Result{
			CalculationID: apiCalcID, Status: "done", Result: "42",
		}},
		store: &fakeStore{resultCalc: store.Calculation{
			// Owned by the rig session sub so the results tests exercise
			// the caller's own result (TASK-34.10 round 2, F2 ownership).
			ID: apiCalcID, Status: "pending", OwnerSub: "sub-123", OwnerName: "Alice",
		}},
		backend: &fakeChecker{},
		pg:      &fakeChecker{},
		redis:   &fakeChecker{},
	}
	rig.h = NewRouter(Deps{
		Session:   rig.session,
		Submitter: rig.sub,
		Results:   rig.waiter,
		Store:     rig.store,
		Health:    HealthCheckers{Backend: rig.backend, PostgreSQL: rig.pg, Redis: rig.redis},
	})
	return rig
}

// --- helpers -----------------------------------------------------------

// doReq issues one request against the router. An empty contentType leaves
// the header unset.
func doReq(t *testing.T, h http.Handler, method, target, body, contentType string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func bodyBytes(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return b
}

// wantJSONKeys decodes a JSON object and asserts its key set matches
// exactly (rest.yaml additionalProperties:false).
func wantJSONKeys(t *testing.T, b []byte, keys ...string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("response %q is not a JSON object: %v", b, err)
	}
	if len(m) != len(keys) {
		t.Fatalf("response keys = %v, want exactly %v (body %s)", m, keys, b)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("response %s missing key %q", b, k)
		}
	}
	return m
}

// wantError asserts status, Content-Type and the exact shared error shape
// {detail, code} with the stable code; it returns the detail.
func wantError(t *testing.T, resp *http.Response, wantStatus int, wantCode string) string {
	t.Helper()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", resp.StatusCode, wantStatus, bodyBytes(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "detail", "code")
	if m["code"] != wantCode {
		t.Fatalf("error code = %v, want %q", m["code"], wantCode)
	}
	detail, ok := m["detail"].(string)
	if !ok || detail == "" {
		t.Fatalf("error detail = %v, want a non-empty string", m["detail"])
	}
	return detail
}

func postCalc(t *testing.T, rig *testRig, body, contentType string) *http.Response {
	t.Helper()
	return doReq(t, rig.h, http.MethodPost, "/api/calculate", body, contentType)
}

// --- POST /api/calculate ----------------------------------------------

func TestCalculateAccepted(t *testing.T) {
	rig := newRig(t)
	resp := postCalc(t, rig, validCalcBody, "application/json")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "calculation_id")
	if m["calculation_id"] != apiCalcID {
		t.Fatalf("calculation_id = %v, want %q", m["calculation_id"], apiCalcID)
	}
	got := rig.sub.requests()
	if len(got) != 1 {
		t.Fatalf("submitter saw %d requests, want 1", len(got))
	}
	want := frontend.SubmitRequest{Operator: "+", Left: "42", Right: "-7", OwnerSub: "sub-123", OwnerName: "Alice"}
	if got[0] != want {
		t.Fatalf("SubmitRequest = %+v, want %+v (session identity must be forwarded)", got[0], want)
	}
}

func TestCalculateRequiresSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	// Even a malformed body must answer 401: the session check runs first.
	resp := postCalc(t, rig, "not json", "application/json")
	wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED")
	if len(rig.sub.requests()) != 0 {
		t.Fatal("submitter was called without a session")
	}
}

func TestCalculateRejectsMalformedJSON(t *testing.T) {
	for _, body := range []string{"{", `{"operator":`, `[]`, `null`} {
		t.Run(body, func(t *testing.T) {
			rig := newRig(t)
			resp := postCalc(t, rig, body, "application/json")
			wantError(t, resp, http.StatusBadRequest, "INVALID_REQUEST")
			if len(rig.sub.requests()) != 0 {
				t.Fatal("submitter was called for a malformed body")
			}
		})
	}
}

func TestCalculateRejectsMissingFields(t *testing.T) {
	for _, body := range []string{
		`{}`,
		`{"left":"1","right":"2"}`,
		`{"operator":"+","right":"2"}`,
		`{"operator":"+","left":"1"}`,
	} {
		t.Run(body, func(t *testing.T) {
			rig := newRig(t)
			resp := postCalc(t, rig, body, "application/json")
			wantError(t, resp, http.StatusBadRequest, "INVALID_REQUEST")
			if len(rig.sub.requests()) != 0 {
				t.Fatal("submitter was called for a request with missing fields")
			}
		})
	}
}

func TestCalculateRejectsNonStringFields(t *testing.T) {
	rig := newRig(t)
	resp := postCalc(t, rig, `{"operator":"+","left":42,"right":"7"}`, "application/json")
	wantError(t, resp, http.StatusBadRequest, "INVALID_REQUEST")
	if len(rig.sub.requests()) != 0 {
		t.Fatal("submitter was called for non-string operands")
	}
}

func TestCalculateRejectsUnknownFields(t *testing.T) {
	rig := newRig(t)
	resp := postCalc(t, rig, `{"operator":"+","left":"1","right":"2","extra":"x"}`, "application/json")
	wantError(t, resp, http.StatusBadRequest, "INVALID_REQUEST")
	if len(rig.sub.requests()) != 0 {
		t.Fatal("submitter was called for a request with unknown fields")
	}
}

func TestCalculateRejectsInvalidOperator(t *testing.T) {
	rig := newRig(t)
	resp := postCalc(t, rig, `{"operator":"%","left":"1","right":"2"}`, "application/json")
	wantError(t, resp, http.StatusBadRequest, "INVALID_OPERATOR")
	if len(rig.sub.requests()) != 0 {
		t.Fatal("submitter was called for an invalid operator; the frontend must reject it locally")
	}
}

func TestCalculateRejectsWrongContentType(t *testing.T) {
	for _, ct := range []string{"text/plain", ""} {
		t.Run("ct="+ct, func(t *testing.T) {
			rig := newRig(t)
			resp := postCalc(t, rig, validCalcBody, ct)
			wantError(t, resp, http.StatusBadRequest, "INVALID_REQUEST")
			if len(rig.sub.requests()) != 0 {
				t.Fatal("submitter was called for a non-JSON content type")
			}
		})
	}
	// Media-type parameters are allowed.
	rig := newRig(t)
	resp := postCalc(t, rig, validCalcBody, "application/json; charset=utf-8")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 for application/json with charset", resp.StatusCode)
	}
}

func TestCalculateMapsSubmitErrors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantDetail string
	}{
		{
			"invalid operand",
			&frontend.SubmitError{Status: 400, Code: "INVALID_OPERAND", Detail: "Operand must not be zero."},
			400, "INVALID_OPERAND", "Operand must not be zero.",
		},
		{
			"overloaded",
			&frontend.SubmitError{Status: 503, Code: "OVERLOADED", Detail: "Backpressure limit reached."},
			503, "OVERLOADED", "Backpressure limit reached.",
		},
		{
			"unavailable",
			&frontend.SubmitError{Status: 503, Code: "UNAVAILABLE", Detail: "backend unreachable"},
			503, "UNAVAILABLE", "backend unreachable",
		},
		{
			"plain error",
			errors.New("boom"),
			503, "UNAVAILABLE", "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newRig(t)
			rig.sub.err = tc.err
			resp := postCalc(t, rig, validCalcBody, "application/json")
			detail := wantError(t, resp, tc.wantStatus, tc.wantCode)
			if tc.wantDetail != "" && detail != tc.wantDetail {
				t.Fatalf("detail = %q, want %q verbatim", detail, tc.wantDetail)
			}
		})
	}
}

func TestCalculateBodyLimit(t *testing.T) {
	rig := newRig(t)
	oversized := strings.Repeat("x", 64*1024+1)
	resp := postCalc(t, rig, oversized, "application/json")
	detail := wantError(t, resp, http.StatusRequestEntityTooLarge, "INVALID_REQUEST")
	if detail != "request body too large" {
		t.Fatalf("detail = %q, want %q (internal/operator convention)", detail, "request body too large")
	}
	if len(rig.sub.requests()) != 0 {
		t.Fatal("submitter was called for an oversized body")
	}

	// Exactly 64 KiB is still accepted: valid JSON padded with whitespace.
	padded := validCalcBody + strings.Repeat(" ", 64*1024-len(validCalcBody))
	if len(padded) != 64*1024 {
		t.Fatalf("test setup: padded body is %d bytes, want 65536", len(padded))
	}
	resp = postCalc(t, rig, padded, "application/json")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 for a body of exactly 64 KiB (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
}

func TestCalculateMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	// Routing-level answer, independent of the session (operator convention).
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/calculate", "", "")
	detail := wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
	if detail != "method not allowed" {
		t.Fatalf("detail = %q, want %q", detail, "method not allowed")
	}
}

// --- GET /api/results/{id} --------------------------------------------

func TestResultsDone(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "calculation_id", "status", "result")
	if m["calculation_id"] != apiCalcID || m["status"] != "done" || m["result"] != "42" {
		t.Fatalf("result body = %v, want calculation_id/status/result = %q/done/42", m, apiCalcID)
	}
	if rig.store.gotResult != apiCalcID {
		t.Fatalf("Store.Result saw id %q, want %q", rig.store.gotResult, apiCalcID)
	}
	if rig.waiter.gotID != apiCalcID {
		t.Fatalf("WaitResult saw id %q, want %q", rig.waiter.gotID, apiCalcID)
	}
}

func TestResultsErrorAndTimeoutStatus(t *testing.T) {
	for _, status := range []string{"error", "timeout"} {
		t.Run(status, func(t *testing.T) {
			rig := newRig(t)
			rig.waiter.res = frontend.Result{
				CalculationID: apiCalcID,
				Status:        status,
				ErrorCode:     "CALCULATION_FAILED",
				ErrorDetail:   "operator: division by zero",
			}
			resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
			}
			m := wantJSONKeys(t, bodyBytes(t, resp), "calculation_id", "status", "error")
			if m["calculation_id"] != apiCalcID || m["status"] != status {
				t.Fatalf("result body = %v, want status %q for %q", m, status, apiCalcID)
			}
			errObj, ok := m["error"].(map[string]any)
			if !ok {
				t.Fatalf("error = %v, want an object", m["error"])
			}
			if len(errObj) != 2 || errObj["code"] != "CALCULATION_FAILED" || errObj["detail"] != "operator: division by zero" {
				t.Fatalf("error object = %v, want exactly {code, detail} = CALCULATION_FAILED / operator: division by zero", errObj)
			}
		})
	}
}

func TestResultsUnknownID(t *testing.T) {
	rig := newRig(t)
	rig.store.resultErr = store.ErrNotFound
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusNotFound, "NOT_FOUND")
	if rig.waiter.calls != 0 {
		t.Fatal("WaitResult was called for an unknown ID")
	}
}

func TestResultsStoreError(t *testing.T) {
	rig := newRig(t)
	rig.store.resultErr = errors.New("db down")
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestResultsWindowTimeout(t *testing.T) {
	rig := newRig(t)
	rig.waiter.err = frontend.ErrResultTimeout
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusGatewayTimeout, "TIMEOUT")
}

func TestResultsWaiterError(t *testing.T) {
	rig := newRig(t)
	rig.waiter.err = errors.New("stream read failed")
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestResultsWaitWindowIs5Seconds(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !rig.waiter.hasDL {
		t.Fatal("WaitResult context has no deadline; the handler must impose the 5s waiting window")
	}
	window := rig.waiter.deadline.Sub(rig.waiter.callTime)
	if window < 4*time.Second || window > 6*time.Second {
		t.Fatalf("waiting window = %s, want ~5s", window)
	}
}

func TestResultsRequiresSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED")
	if rig.store.resultCall != 0 || rig.waiter.calls != 0 {
		t.Fatal("store or waiter was called without a session")
	}
}

func TestResultsMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodPost, "/api/results/"+apiCalcID, "", "")
	wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
}

// --- GET /api/history --------------------------------------------------

// historyFixture builds n deterministic entries, newest first.
func historyFixture(n int) []store.Calculation {
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	out := make([]store.Calculation, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, store.Calculation{
			ID:        fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			Operator:  "+",
			Left:      "1",
			Right:     "2",
			Result:    "3",
			Status:    "done",
			CreatedAt: base.Add(-time.Duration(i) * time.Minute),
			OwnerSub:  "sub-123",
			OwnerName: "Alice",
		})
	}
	return out
}

func TestHistoryNewestFirstMax10(t *testing.T) {
	rig := newRig(t)
	fixture := historyFixture(10)
	rig.store.history = fixture
	resp := doReq(t, rig.h, http.MethodGet, "/api/history", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if rig.store.gotOwner != "sub-123" {
		t.Fatalf("HistoryForOwner owner = %q, want the caller sub-123", rig.store.gotOwner)
	}
	if rig.store.gotLimit != 10 {
		t.Fatalf("HistoryForOwner limit = %d, want 10", rig.store.gotLimit)
	}
	var entries []map[string]any
	if err := json.Unmarshal(bodyBytes(t, resp), &entries); err != nil {
		t.Fatalf("history body is not a JSON array: %v", err)
	}
	if len(entries) != 10 {
		t.Fatalf("history has %d entries, want 10", len(entries))
	}
	for i, e := range entries {
		wantKeys := []string{"calculation_id", "operator", "left", "right", "result", "created_at"}
		if len(e) != len(wantKeys) {
			t.Fatalf("entry %d keys = %v, want exactly %v", i, e, wantKeys)
		}
		for _, k := range wantKeys {
			if _, ok := e[k]; !ok {
				t.Fatalf("entry %d missing key %q", i, k)
			}
		}
		if e["calculation_id"] != fixture[i].ID {
			t.Fatalf("entry %d calculation_id = %v, want %q (newest first, store order)", i, e["calculation_id"], fixture[i].ID)
		}
		if e["operator"] != "+" || e["left"] != "1" || e["right"] != "2" || e["result"] != "3" {
			t.Fatalf("entry %d fields = %v, want +/1/2/3", i, e)
		}
		if e["created_at"] != fixture[i].CreatedAt.Format(time.RFC3339) {
			t.Fatalf("entry %d created_at = %v, want %q (RFC3339)", i, e["created_at"], fixture[i].CreatedAt.Format(time.RFC3339))
		}
	}
}

func TestHistoryEmpty(t *testing.T) {
	rig := newRig(t)
	rig.store.history = nil
	resp := doReq(t, rig.h, http.MethodGet, "/api/history", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if body := strings.TrimSpace(string(bodyBytes(t, resp))); body != "[]" {
		t.Fatalf("empty history body = %q, want []", body)
	}
}

func TestHistoryRequiresSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/history", "", "")
	wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED")
	if rig.store.histCall != 0 {
		t.Fatal("history store was called without a session")
	}
}

func TestHistoryStoreError(t *testing.T) {
	rig := newRig(t)
	rig.store.historyErr = errors.New("db down")
	resp := doReq(t, rig.h, http.MethodGet, "/api/history", "", "")
	wantError(t, resp, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestHistoryMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodPost, "/api/history", "", "")
	wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
}

// --- GET /api/health ---------------------------------------------------

func wantHealthBody(t *testing.T, resp *http.Response, wantStatus int, wantState string, down map[string]bool) {
	t.Helper()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", resp.StatusCode, wantStatus, bodyBytes(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "status", "dependencies")
	if m["status"] != wantState {
		t.Fatalf("health status = %v, want %q", m["status"], wantState)
	}
	deps, ok := m["dependencies"].(map[string]any)
	if !ok {
		t.Fatalf("dependencies = %v, want an object", m["dependencies"])
	}
	wantDeps := map[string]string{"frontend": "ok", "backend": "ok", "postgresql": "ok", "redis": "ok"}
	for name := range down {
		wantDeps[name] = "unavailable"
	}
	if len(deps) != len(wantDeps) {
		t.Fatalf("dependencies = %v, want exactly %v", deps, wantDeps)
	}
	for name, want := range wantDeps {
		if deps[name] != want {
			t.Fatalf("dependency %s = %v, want %q", name, deps[name], want)
		}
	}
}

func TestHealthAllHealthy(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodGet, "/api/health", "", "")
	wantHealthBody(t, resp, http.StatusOK, "ok", nil)
	if rig.session.callCount() != 0 {
		t.Fatal("health consulted the session; /api/health must be public")
	}
}

func TestHealthPublicEvenWithoutSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/health", "", "")
	wantHealthBody(t, resp, http.StatusOK, "ok", nil)
}

func TestHealthDegraded(t *testing.T) {
	for _, dep := range []string{"backend", "postgresql", "redis"} {
		t.Run(dep, func(t *testing.T) {
			rig := newRig(t)
			failing := rig.backend
			switch dep {
			case "postgresql":
				failing = rig.pg
			case "redis":
				failing = rig.redis
			}
			failing.err = errors.New("down")
			resp := doReq(t, rig.h, http.MethodGet, "/api/health", "", "")
			wantHealthBody(t, resp, http.StatusServiceUnavailable, "degraded", map[string]bool{dep: true})
		})
	}
}

func TestHealthCheckerTimeoutAndNoLeak(t *testing.T) {
	rig := newRig(t)
	rig.redis.hang = true

	start := time.Now()
	type result struct {
		resp *http.Response
	}
	ch := make(chan result, 1)
	go func() {
		ch <- result{doReq(t, rig.h, http.MethodGet, "/api/health", "", "")}
	}()
	var resp *http.Response
	select {
	case r := <-ch:
		resp = r.resp
	case <-time.After(6 * time.Second):
		t.Fatal("health did not answer within 6s despite a hanging checker; checkers need a timeout")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("health took %s with one hanging checker, want ~2s (checker timeout)", elapsed)
	}
	wantHealthBody(t, resp, http.StatusServiceUnavailable, "degraded", map[string]bool{"redis": true})

	ctx := rig.redis.capturedCtx()
	if ctx == nil {
		t.Fatal("hanging checker was never called")
	}
	dl, ok := ctx.Deadline()
	if !ok {
		t.Fatal("checker context has no deadline; a hung dependency must not block health indefinitely")
	}
	if d := dl.Sub(start); d <= 0 || d > 3*time.Second {
		t.Fatalf("checker deadline is %s after the request start, want ~2s", d)
	}
	// The checker context must be canceled once the handler is done (no leak).
	deadline := time.Now().Add(1 * time.Second)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if ctx.Err() == nil {
		t.Fatal("checker context was not canceled after the health response (leak)")
	}
}

func TestHealthMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodPost, "/api/health", "", "")
	wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
}

// --- routing -----------------------------------------------------------

func TestUnknownPathNotFound(t *testing.T) {
	rig := newRig(t)
	for _, path := range []string{"/api/nope", "/", "/api"} {
		t.Run(path, func(t *testing.T) {
			resp := doReq(t, rig.h, http.MethodGet, path, "", "")
			wantError(t, resp, http.StatusNotFound, "NOT_FOUND")
		})
	}
}
