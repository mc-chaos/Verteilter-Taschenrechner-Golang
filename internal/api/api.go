// Package api provides the browser-facing REST/JSON API of the distributed
// calculator. It validates requests, forwards them to the injected
// dependencies and maps their errors onto HTTP status codes.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
)

// ErrOverload reports that the backend reached its backpressure limit.
var ErrOverload = errors.New("overloaded")

// ErrNotFound reports that a calculation ID is unknown.
var ErrNotFound = errors.New("not found")

// ErrTimeout reports that no result arrived within the waiting window.
var ErrTimeout = errors.New("timeout")

// OverloadError reports backpressure together with the backend's detail. It
// matches ErrOverload.
type OverloadError struct {
	Detail string
}

// Error implements error.
func (e *OverloadError) Error() string { return e.Detail }

// Is reports an OverloadError as ErrOverload.
func (e *OverloadError) Is(target error) bool { return target == ErrOverload }

// InvalidInputError reports that the backend rejected the calculation as
// invalid. The API answers it with 400 and the carried detail.
type InvalidInputError struct {
	Detail string
}

// Error implements error.
func (e *InvalidInputError) Error() string { return e.Detail }

// UpstreamError reports that the backend failed while handling the request.
// The API answers it with 503 and code UNAVAILABLE, like any other unknown
// dependency error.
type UpstreamError struct {
	Detail string
}

// Error implements error.
func (e *UpstreamError) Error() string { return e.Detail }

// Submitter accepts one calculation and returns its ID.
type Submitter interface {
	Submit(ctx context.Context, operator, left, right string) (string, error)
}

// Results reads the current state of an accepted calculation.
type Results interface {
	Result(ctx context.Context, id string) (Result, error)
}

// History lists the retained calculations.
type History interface {
	History(ctx context.Context, limit int) ([]Entry, error)
}

// Health reports dependency availability.
type Health interface {
	Healthy(ctx context.Context) error
}

// Deps are the collaborators the API needs.
type Deps struct {
	Submitter Submitter
	Results   Results
	History   History
	Health    Health
}

// Result is the current state of one calculation.
type Result struct {
	CalculationID string       `json:"calculation_id"`
	Status        string       `json:"status"`
	Result        string       `json:"result,omitempty"`
	Error         *ResultError `json:"error,omitempty"`
}

// ResultError describes why a calculation failed.
type ResultError struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Entry is one retained calculation in the history.
type Entry struct {
	CalculationID string    `json:"calculation_id"`
	Operator      string    `json:"operator"`
	Left          string    `json:"left"`
	Right         string    `json:"right"`
	Result        string    `json:"result"`
	CreatedAt     time.Time `json:"created_at"`
}

// History page sizes. Admins see the union across owners, so they get a larger
// page; the store applies its own cap on top of whatever limit we pass.
const (
	historyLimitUser  = 10
	historyLimitAdmin = 30
)

// historyLimit returns the page size for the session's role.
func historyLimit(r *http.Request) int {
	if sess, ok := auth.SessionFrom(r.Context()); ok && sess.Role == "admin" {
		return historyLimitAdmin
	}
	return historyLimitUser
}

// maxBodyBytes bounds the request body of the submit endpoint (64 KiB).
const maxBodyBytes = 64 * 1024

// New builds the HTTP handler for the REST API.
func New(deps Deps) http.Handler {
	return &handler{deps: deps}
}

type handler struct {
	deps Deps
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") && path != "/api/health" && !sessionAllowed(r) {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "no session")
		return
	}
	switch {
	case path == "/api/calculate":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
			return
		}
		h.submit(w, r)
	case path == "/api/history":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
			return
		}
		h.history(w, r)
	case path == "/api/health":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
			return
		}
		h.health(w, r)
	case path == "/api/session":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
			return
		}
		h.session(w, r)
	case strings.HasPrefix(path, "/api/results/"):
		if r.Method != http.MethodGet {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
			return
		}
		h.result(w, r, strings.TrimPrefix(path, "/api/results/"))
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
	}
}

// sessionAllowed reports whether the request may reach a protected API route.
// A request that went through a session middleware needs a valid session;
// a bare handler without a session source keeps its previous behavior. The
// browser frontend always wires auth.OptionalSession in front of the handler,
// so users must log in there.
func sessionAllowed(r *http.Request) bool {
	if _, ok := auth.SessionFrom(r.Context()); ok {
		return true
	}
	return !auth.SessionResolved(r.Context())
}

func (h *handler) submit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Operator string `json:"operator"`
		Left     string `json:"left"`
		Right    string `json:"right"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "INVALID_REQUEST", "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body")
		return
	}
	switch req.Operator {
	case "+", "-", "*", "/":
	default:
		writeError(w, http.StatusBadRequest, "INVALID_OPERATOR", "unknown operator")
		return
	}
	if req.Left == "" || req.Right == "" {
		writeError(w, http.StatusBadRequest, "INVALID_OPERAND", "operand must not be empty")
		return
	}

	id, err := h.deps.Submitter.Submit(r.Context(), req.Operator, req.Left, req.Right)
	if err != nil {
		writeDependencyError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"calculation_id": id})
}

func (h *handler) result(w http.ResponseWriter, r *http.Request, id string) {
	if id == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown calculation")
		return
	}

	res, err := h.deps.Results.Result(r.Context(), id)
	if err != nil {
		writeDependencyError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *handler) history(w http.ResponseWriter, r *http.Request) {
	entries, err := h.deps.History.History(r.Context(), historyLimit(r))
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	if entries == nil {
		entries = []Entry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// session reports the session resolved by auth.OptionalSession or
// auth.Middleware. Without a session in the context it answers 401.
func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "no session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"sub":  sess.Sub,
		"name": sess.Name,
		"role": sess.Role,
	})
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Health.Healthy(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, healthBody{
			Status:       "degraded",
			Dependencies: map[string]string{"stack": "unavailable"},
		})
		return
	}
	writeJSON(w, http.StatusOK, healthBody{
		Status:       "ok",
		Dependencies: map[string]string{"stack": "ok"},
	})
}

type healthBody struct {
	Status       string            `json:"status"`
	Dependencies map[string]string `json:"dependencies"`
}

type errorResponse struct {
	Detail string `json:"detail"`
	Code   string `json:"code"`
}

func writeDependencyError(w http.ResponseWriter, err error) {
	var invalid *InvalidInputError
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, "INVALID_OPERAND", invalid.Detail)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "calculation not found")
	case errors.Is(err, ErrTimeout):
		writeError(w, http.StatusGatewayTimeout, "TIMEOUT", "no result within the waiting window")
	case errors.Is(err, ErrOverload):
		detail := "backpressure limit reached"
		var overload *OverloadError
		if errors.As(err, &overload) && overload.Detail != "" {
			detail = overload.Detail
		}
		writeError(w, http.StatusServiceUnavailable, "OVERLOADED", detail)
	default:
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "dependency unavailable")
	}
}

func writeError(w http.ResponseWriter, status int, code, detail string) {
	writeJSON(w, status, errorResponse{Detail: detail, Code: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
