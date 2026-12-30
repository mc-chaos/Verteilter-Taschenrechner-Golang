// Package api implements the browser-facing REST/JSON API of the WebUI
// frontend (SPECS 7.1, 7.5; docs/specs/rest.yaml; ADR-013; architecture 9).
// Every response is JSON; every error body is {detail, code} with a stable
// code. It depends on seams so it can be tested against in-memory fakes.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// Identity is the authenticated caller forwarded to the backend and used to
// scope history reads. Role distinguishes the admin history union.
type Identity struct {
	Sub  string
	Name string
	Role string
}

// ErrNoSession reports that no authenticated session is attached to a request.
// It is matchable with errors.Is.
var ErrNoSession = errors.New("api: no session")

// Session resolves the request's identity. The IdP-backed implementation
// belongs to TASK-34.10.
type Session interface {
	Identity(r *http.Request) (Identity, error)
}

// Store reads calculations. *store.Postgres satisfies it.
type Store interface {
	Result(ctx context.Context, id string) (store.Calculation, error)
	HistoryForOwner(ctx context.Context, ownerSub string, limit int) ([]store.Calculation, error)
	AdminHistory(ctx context.Context, limit int) ([]store.Calculation, error)
}

// ResultWaiter waits for a single calculation's result.
// *frontend.StreamConsumer satisfies it.
type ResultWaiter interface {
	WaitResult(ctx context.Context, calculationID string) (frontend.Result, error)
}

// Checker reports the health of a single dependency.
type Checker interface {
	Check(ctx context.Context) error
}

// HealthCheckers groups the health probes of the external dependencies.
type HealthCheckers struct {
	Backend    Checker
	PostgreSQL Checker
	Redis      Checker
}

// Deps holds the router's dependencies, injectable for tests.
type Deps struct {
	Session   Session
	Submitter frontend.Submitter
	Results   ResultWaiter
	Store     Store
	Health    HealthCheckers
	Auth      http.Handler
}

// apiError is the shared error object: {detail, code} with a stable code
// (SPECS 7.5). No extra keys are emitted.
type apiError struct {
	Detail string `json:"detail"`
	Code   string `json:"code"`
}

// maxBodyBytes is the maximum accepted request body size (operator
// convention).
const maxBodyBytes = 64 * 1024

// resultWaitWindow bounds how long /api/results/{id} waits for a result
// (rest.yaml: the UI polls for at most 5 s).
const resultWaitWindow = 5 * time.Second

// checkerTimeout bounds how long a single dependency check may block health.
const checkerTimeout = 2 * time.Second

// NewRouter returns the frontend HTTP handler with the pinned routes.
func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/calculate", d.calculate)
	mux.HandleFunc("/api/results/{id}", d.results)
	mux.HandleFunc("/api/history", d.history)
	mux.HandleFunc("/api/session", d.session)
	mux.HandleFunc("/api/admin/history", d.adminHistory)
	mux.HandleFunc("/api/health", d.health)
	if d.Auth != nil {
		mux.Handle("/auth/", d.Auth)
	}
	mux.HandleFunc("/", notFound)
	return mux
}

// calculate handles POST /api/calculate.
func (d Deps) calculate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	identity, ok := requireSession(w, r, d.Session)
	if !ok {
		return
	}
	if !isJSONContentType(r) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "request Content-Type must be application/json")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	req, ok := decodeCalculate(w, body)
	if !ok {
		return
	}
	switch req.Operator {
	case "+", "-", "*", "/":
	default:
		writeError(w, http.StatusBadRequest, "INVALID_OPERATOR", "operator must be one of + - * /")
		return
	}
	id, err := d.Submitter.Submit(r.Context(), frontend.SubmitRequest{
		Operator:  req.Operator,
		Left:      req.Left,
		Right:     req.Right,
		OwnerSub:  identity.Sub,
		OwnerName: identity.Name,
	})
	if err != nil {
		var se *frontend.SubmitError
		if errors.As(err, &se) {
			writeError(w, se.Status, se.Code, se.Detail)
			return
		}
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "backend unavailable")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"calculation_id": id})
}

// calculateRequest is the decoded request: operator plus the two operands.
type calculateRequest struct {
	Operator string
	Left     string
	Right    string
}

// calculateBody is the strict JSON shape of POST /api/calculate
// (additionalProperties:false, operator/left/right as strings). Pointer
// fields distinguish a missing field from an empty string.
type calculateBody struct {
	Operator *string `json:"operator"`
	Left     *string `json:"left"`
	Right    *string `json:"right"`
}

// decodeCalculate decodes body into the strict request shape. Malformed JSON,
// missing or non-string fields, and unknown fields all answer 400
// INVALID_REQUEST with ok==false.
func decodeCalculate(w http.ResponseWriter, body []byte) (calculateRequest, bool) {
	var raw calculateBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON request body")
		return calculateRequest{}, false
	}
	if raw.Operator == nil || raw.Left == nil || raw.Right == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "missing operator, left or right")
		return calculateRequest{}, false
	}
	return calculateRequest{Operator: *raw.Operator, Left: *raw.Left, Right: *raw.Right}, true
}

// results handles GET /api/results/{id}.
func (d Deps) results(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	identity, ok := requireSession(w, r, d.Session)
	if !ok {
		return
	}
	id := r.PathValue("id")
	calc, err := d.Store.Result(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown calculation ID")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error")
		return
	}
	// Ownership: a non-admin may read only their own result. A foreign or
	// empty OwnerSub answers the same 404 as an unknown ID so existence is
	// not disclosed, and WaitResult is never invoked (paladin F2).
	if identity.Role != "admin" && calc.OwnerSub != identity.Sub {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown calculation ID")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), resultWaitWindow)
	defer cancel()
	res, err := d.Results.WaitResult(ctx, id)
	if err != nil {
		if errors.Is(err, frontend.ErrResultTimeout) {
			writeError(w, http.StatusGatewayTimeout, "TIMEOUT", "no result within the waiting window")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error")
		return
	}
	if res.Status == "done" {
		writeJSON(w, http.StatusOK, map[string]string{
			"calculation_id": id,
			"status":         "done",
			"result":         res.Result,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"calculation_id": id,
		"status":         res.Status,
		"error": map[string]string{
			"code":   res.ErrorCode,
			"detail": res.ErrorDetail,
		},
	})
}

// history handles GET /api/history.
func (d Deps) history(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	identity, ok := requireSession(w, r, d.Session)
	if !ok {
		return
	}
	entries, err := d.Store.HistoryForOwner(r.Context(), identity.Sub, 10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error")
		return
	}
	out := make([]map[string]string, 0, len(entries))
	for _, c := range entries {
		out = append(out, map[string]string{
			"calculation_id": c.ID,
			"operator":       c.Operator,
			"left":           c.Left,
			"right":          c.Right,
			"result":         c.Result,
			"created_at":     c.CreatedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// session handles GET /api/session, returning exactly the session identity.
func (d Deps) session(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	identity, ok := requireSession(w, r, d.Session)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"sub":  identity.Sub,
		"name": identity.Name,
		"role": identity.Role,
	})
}

// adminHistory handles GET /api/admin/history: the admin-only union of the
// newest 10 rows per owner (FR-027, ADR-004). Non-admins answer 403.
func (d Deps) adminHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	identity, ok := requireSession(w, r, d.Session)
	if !ok {
		return
	}
	if identity.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
		return
	}
	entries, err := d.Store.AdminHistory(r.Context(), 30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error")
		return
	}
	out := make([]map[string]string, 0, len(entries))
	for _, c := range entries {
		out = append(out, map[string]string{
			"calculation_id": c.ID,
			"operator":       c.Operator,
			"left":           c.Left,
			"right":          c.Right,
			"result":         c.Result,
			"created_at":     c.CreatedAt.Format(time.RFC3339),
			"owner_sub":      c.OwnerSub,
			"owner_name":     c.OwnerName,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// health handles GET /api/health, aggregating frontend, backend, PostgreSQL
// and Redis. The frontend is always available (it is serving); each other
// dependency is checked under a 2 s timeout.
func (d Deps) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	deps := map[string]string{"frontend": "ok", "backend": "ok", "postgresql": "ok", "redis": "ok"}
	state := "ok"
	for _, probe := range []struct {
		name string
		chk  Checker
	}{
		{"backend", d.Health.Backend},
		{"postgresql", d.Health.PostgreSQL},
		{"redis", d.Health.Redis},
	} {
		if probe.chk == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), checkerTimeout)
		err := probe.chk.Check(ctx)
		cancel()
		telemetry.RecordDependencyHealth(ctx, probe.name, err == nil)
		if err != nil {
			deps[probe.name] = "unavailable"
			state = "degraded"
		}
	}
	status := http.StatusOK
	if state == "degraded" {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"status": state, "dependencies": deps})
}

// requireSession answers 401 UNAUTHENTICATED before the body is read or any
// dependency is called when the session fails.
func requireSession(w http.ResponseWriter, r *http.Request, s Session) (Identity, bool) {
	identity, err := s.Identity(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "unauthenticated")
		return Identity{}, false
	}
	return identity, true
}

// notFound handles every unregistered route.
func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
}

// isJSONContentType reports whether the request Content-Type is
// application/json, allowing media-type parameters such as charset.
func isJSONContentType(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

// readBody reads the request body, enforcing the 64 KiB limit. On failure it
// writes the error response and returns ok == false.
func readBody(w http.ResponseWriter, r *http.Request) (body []byte, ok bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "failed to read request body")
		return nil, false
	}
	if len(body) > maxBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "INVALID_REQUEST", "request body too large")
		return nil, false
	}
	return body, true
}

// writeJSON writes v as a JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes an error response with the given status, code and detail.
func writeError(w http.ResponseWriter, status int, code, detail string) {
	writeJSON(w, status, apiError{Detail: detail, Code: code})
}
