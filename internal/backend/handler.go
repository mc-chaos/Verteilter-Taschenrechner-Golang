// Package backend serves the SOAP 1.1 endpoint of the calculator backend.
//
// It validates one SubmitCalculation request, persists the accepted
// calculation and queues it for the workers. The interface contract is
// docs/specs/calculator.wsdl.
package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/calc"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/soap"
)

const (
	// routePath is the only route the handler mounts.
	routePath = "/ws/calculator"
	// submitAction is the action documented in the WSDL.
	submitAction = "urn:verteilter-taschenrechner:soap:v1#SubmitCalculation"
	// maxRequestBodyBytes is the request body limit from the WSDL contract.
	maxRequestBodyBytes = 64 * 1024
	// soapContentType is the SOAP 1.1 media type.
	soapContentType = "text/xml; charset=utf-8"

	statusPending = "pending"
)

// Calculation is one submitted calculation.
type Calculation struct {
	ID        string    `json:"id"`
	Operator  string    `json:"operator"`
	Left      string    `json:"left"`
	Right     string    `json:"right"`
	Result    string    `json:"result"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	OwnerSub  string    `json:"owner_sub"`
	OwnerName string    `json:"owner_name"`
}

// Store persists accepted calculations.
type Store interface {
	Save(ctx context.Context, c Calculation) error
}

// Publisher queues a persisted calculation for the workers.
type Publisher interface {
	Publish(ctx context.Context, id string, payload []byte) error
}

// Deps are the collaborators the handler needs.
type Deps struct {
	Store     Store
	Publisher Publisher
	// Limiter bounds concurrency and waiting requests. Nil means
	// DefaultCapacity.
	Limiter *Limiter
}

// New builds the HTTP handler of the SOAP backend.
func New(deps Deps) http.Handler {
	if deps.Limiter == nil {
		deps.Limiter = &Limiter{
			MaxConcurrent: DefaultCapacity.MaxConcurrent,
			MaxWaiting:    DefaultCapacity.MaxWaiting,
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+routePath, func(w http.ResponseWriter, r *http.Request) {
		handleSubmit(w, r, deps)
	})
	return mux
}

func handleSubmit(w http.ResponseWriter, r *http.Request, deps Deps) {
	if err := deps.Limiter.acquire(r.Context()); err != nil {
		if errors.Is(err, errOverloaded) {
			writeFault(w, "Server", "OVERLOADED: too many requests")
		} else {
			writeFault(w, "Client", "request cancelled while waiting for capacity")
		}
		return
	}
	defer deps.Limiter.release()

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/xml" {
		http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}

	action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
	if action != submitAction {
		writeFault(w, "Client", "unexpected SOAPAction")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		writeFault(w, "Client", "cannot read request body")
		return
	}

	req, err := soap.DecodeSubmitRequest(body)
	if err != nil {
		writeFault(w, "Client", "malformed SOAP request")
		return
	}

	if err := calc.Validate(req.Operator, req.Left, req.Right); err != nil {
		writeFault(w, "Client", "invalid calculation: "+err.Error())
		return
	}

	id, err := newUUID()
	if err != nil {
		writeFault(w, "Server", "cannot create calculation id")
		return
	}

	c := Calculation{
		ID:        id,
		Operator:  req.Operator,
		Left:      req.Left,
		Right:     req.Right,
		Result:    "",
		Status:    statusPending,
		CreatedAt: time.Now().UTC(),
		OwnerSub:  req.OwnerSub,
		OwnerName: req.OwnerName,
	}

	if err := deps.Store.Save(r.Context(), c); err != nil {
		writeFault(w, "Server", "cannot persist calculation")
		return
	}

	payload, err := json.Marshal(job{
		CalculationID: c.ID,
		Operator:      c.Operator,
		Left:          c.Left,
		Right:         c.Right,
	})
	if err != nil {
		writeFault(w, "Server", "cannot encode calculation")
		return
	}
	if err := deps.Publisher.Publish(r.Context(), c.ID, payload); err != nil {
		writeFault(w, "Server", "cannot queue calculation")
		return
	}

	resp, err := soap.EncodeSubmitResponse(soap.SubmitResponse{Accepted: true, CalculationID: c.ID})
	if err != nil {
		writeFault(w, "Server", "cannot encode response")
		return
	}
	w.Header().Set("Content-Type", soapContentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp)
}

// job is the queued unit of work: the calculation id plus everything a worker
// needs to compute the result.
type job struct {
	CalculationID string `json:"calculation_id"`
	Operator      string `json:"operator"`
	Left          string `json:"left"`
	Right         string `json:"right"`
}

// writeFault answers with a SOAP 1.1 fault. SOAP 1.1 faults use HTTP 500.
func writeFault(w http.ResponseWriter, code, message string) {
	body, err := soap.EncodeFault(soap.Fault{Code: code, Message: message})
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", soapContentType)
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write(body)
}

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("backend: read random bytes: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
