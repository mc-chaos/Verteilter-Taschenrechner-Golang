// Package operator serves the arithmetic operations of the distributed
// calculator as a small JSON/HTTP service. It is the worker the backend
// forwards calculations to.
package operator

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
)

// maxBodyBytes bounds the request body of the operation endpoints (64 KiB).
const maxBodyBytes = 64 * 1024

// New builds the HTTP handler of the operator service.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /add", operation("+"))
	mux.HandleFunc("POST /sub", operation("-"))
	mux.HandleFunc("POST /mul", operation("*"))
	mux.HandleFunc("POST /div", operation("/"))
	mux.HandleFunc("GET /health", health)

	// Fallbacks for a known path with the wrong method and for unknown paths.
	for _, path := range []string{"/add", "/sub", "/mul", "/div", "/health"} {
		mux.HandleFunc(path, methodNotAllowed)
	}
	mux.HandleFunc("/", notFound)
	return mux
}

type operationRequest struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

type operationResponse struct {
	Result string `json:"result"`
}

type errorResponse struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// operation handles one endpoint by evaluating op on the request operands.
func operation(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req operationRequest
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

		result, err := calc.Evaluate(op, req.Left, req.Right)
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, operationResponse{Result: result})
		case errors.Is(err, calc.ErrDivisionByZero):
			writeError(w, http.StatusBadRequest, "DIVISION_BY_ZERO", "division by zero")
		case errors.Is(err, calc.ErrInvalidOperand):
			writeError(w, http.StatusBadRequest, "INVALID_OPERAND", "invalid operand")
		default:
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "unsupported operator")
		}
	}
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
}

func writeError(w http.ResponseWriter, status int, code, detail string) {
	writeJSON(w, status, errorResponse{Code: code, Detail: detail})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
