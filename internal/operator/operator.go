// Package operator exposes the arithmetic core of the calculator as an HTTP
// service and provides a client to talk to it. Every response of the service
// is JSON (FR-035): successful calculations return {"result": ...}, errors
// return {"code": ..., "detail": ...}.
package operator

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// maxBodyBytes is the maximum accepted request body size (FR-035).
const maxBodyBytes = 64 * 1024

// operationRequest is the JSON body accepted by the arithmetic endpoints.
type operationRequest struct {
	Left  *string `json:"left"`
	Right *string `json:"right"`
}

// errorResponse is the JSON shape shared by all error replies.
type errorResponse struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// New returns an http.Handler exposing the four arithmetic operations as
// POST endpoints (/add, /sub, /mul, /div) plus a GET /health endpoint.
// Request bodies are limited to 64 KiB; every response is JSON.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/add", operation("+"))
	mux.HandleFunc("/sub", operation("-"))
	mux.HandleFunc("/mul", operation("*"))
	mux.HandleFunc("/div", operation("/"))
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/", notFound)
	return telemetry.Middleware(mux)
}

// operation returns a handler that evaluates the fixed operator op.
func operation(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
			return
		}
		body, ok := readBody(w, r)
		if !ok {
			return
		}
		var req operationRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON request body")
			return
		}
		if req.Left == nil || req.Right == nil {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "missing left or right operand")
			return
		}
		result, err := calc.Evaluate(op, *req.Left, *req.Right)
		if err != nil {
			writeError(w, http.StatusBadRequest, errorCode(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"result": result})
	}
}

// health reports the liveness of the service.
func health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// notFound handles every route that is not registered explicitly.
func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
}

// errorCode maps a calc error to the corresponding operator error code.
func errorCode(err error) string {
	switch {
	case errors.Is(err, calc.ErrDivisionByZero):
		return "DIVISION_BY_ZERO"
	case errors.Is(err, calc.ErrInvalidOperand):
		return "INVALID_OPERAND"
	default:
		return "INVALID_OPERAND"
	}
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
	writeJSON(w, status, errorResponse{Code: code, Detail: detail})
}
