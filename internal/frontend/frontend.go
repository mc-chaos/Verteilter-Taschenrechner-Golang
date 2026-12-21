// Package frontend adapts the calculator's infrastructure to the
// browser-facing API interfaces: SOAP submission to the backend, result
// reading from Redis Streams, history from PostgreSQL and a health probe.
package frontend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/soap"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// submitSOAPAction is the SOAPAction of the SubmitCalculation operation
// (docs/specs/calculator.wsdl).
const submitSOAPAction = soap.Namespace + "#SubmitCalculation"

// maxBodyBytes bounds how much of a SOAP answer is read.
const maxBodyBytes = 64 << 10

// resultsReadCount is the number of stream entries read per XREAD.
const resultsReadCount = 100

// SOAPSubmitter submits calculations to the backend over SOAP 1.1.
type SOAPSubmitter struct {
	endpoint string
	client   *http.Client
}

// submitPath is the backend's SOAP route. It is appended when the configured
// endpoint is only a base URL without a path.
const submitPath = "/ws/calculator"

// NewSOAPSubmitter builds a Submitter that posts to endpoint with client.
func NewSOAPSubmitter(endpoint string, client *http.Client) *SOAPSubmitter {
	if u, err := url.Parse(endpoint); err == nil && (u.Path == "" || u.Path == "/") {
		endpoint = strings.TrimRight(endpoint, "/") + submitPath
	}
	return &SOAPSubmitter{endpoint: endpoint, client: client}
}

// Submit sends one calculation and returns the backend's calculation ID. A
// session in ctx identifies the owner, which travels with the SOAP request so
// the backend persists the row under that user.
func (s *SOAPSubmitter) Submit(ctx context.Context, operator, left, right string) (string, error) {
	soapReq := soap.SubmitRequest{Operator: operator, Left: left, Right: right}
	if sess, ok := auth.SessionFrom(ctx); ok {
		soapReq.OwnerSub = sess.Sub
		soapReq.OwnerName = sess.Name
	}
	body, err := soap.EncodeSubmitRequest(soapReq)
	if err != nil {
		return "", fmt.Errorf("frontend: submit: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("frontend: submit request: %w", err)
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", submitSOAPAction)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("frontend: submit: %w", err)
	}
	// The body is fully read below; a Close error carries no extra information.
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return "", fmt.Errorf("frontend: read submit answer: %w", err)
	}

	if fault, ferr := soap.DecodeFault(data); ferr == nil {
		if isClientFault(fault.Code) {
			return "", fmt.Errorf("frontend: submit: %w", &api.InvalidInputError{Detail: fault.Message})
		}
		if isOverloadFault(fault) {
			return "", fmt.Errorf("frontend: submit: %w", &api.OverloadError{Detail: fault.Message})
		}
		return "", fmt.Errorf("frontend: submit: %w", fault)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return "", fmt.Errorf("frontend: submit: HTTP %d: %s", resp.StatusCode, excerpt(data))
	}

	answer, err := soap.DecodeSubmitResponse(data)
	if err != nil {
		return "", fmt.Errorf("frontend: decode submit answer: %w", err)
	}
	if !answer.Accepted {
		return "", fmt.Errorf("frontend: submit: calculation not accepted")
	}
	return answer.CalculationID, nil
}

// isClientFault reports whether a SOAP 1.1 fault code denotes a client
// (validation) error. The backend sends "Client"; other stacks prefix it,
// for example "SOAP-ENV:Client".
func isClientFault(code string) bool {
	return strings.HasSuffix(code, "Client")
}

// isOverloadFault reports whether a SOAP fault denotes backpressure. The
// backend sends the code "Server" and names OVERLOADED in the message; other
// stacks may carry it in the code instead ("Server.OVERLOADED").
func isOverloadFault(f soap.Fault) bool {
	return strings.Contains(strings.ToUpper(f.Code+" "+f.Message), "OVERLOADED")
}

// excerpt shortens a response body for an error message.
func excerpt(data []byte) string {
	const max = 200
	text := strings.TrimSpace(string(data))
	if len(text) > max {
		return text[:max] + "…"
	}
	return text
}

// StreamReader reads entries from a Redis stream.
type StreamReader interface {
	Read(ctx context.Context, streamName, lastID string, count int) ([]stream.Entry, error)
}

// StreamResults resolves calculations from the result stream.
type StreamResults struct {
	reader     StreamReader
	streamName string
}

// NewStreamResults builds a Results reader for streamName.
func NewStreamResults(r StreamReader, streamName string) *StreamResults {
	return &StreamResults{reader: r, streamName: streamName}
}

// resultPollInterval is the pause between two reads while waiting for a
// result entry.
const resultPollInterval = 100 * time.Millisecond

// resultWaitWindow is the default waiting window for a result entry.
const resultWaitWindow = 5 * time.Second

// resultWait reads the waiting window from RESULT_WAIT, falling back to
// resultWaitWindow when it is unset or not a valid non-negative duration.
// A window of 0 is honoured: exactly one read attempt, then api.ErrTimeout.
func resultWait() time.Duration {
	raw := os.Getenv("RESULT_WAIT")
	if raw == "" {
		return resultWaitWindow
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return resultWaitWindow
	}
	return d
}

// Result returns the entry of id, or api.ErrTimeout if it does not appear
// within the waiting window (RESULT_WAIT). It keeps reading the stream in
// short intervals. A read error ends the wait immediately.
func (s *StreamResults) Result(ctx context.Context, id string) (api.Result, error) {
	deadline := time.Now().Add(resultWait())
	for {
		entries, err := s.reader.Read(ctx, s.streamName, "0", resultsReadCount)
		if err != nil {
			return api.Result{}, fmt.Errorf("frontend: read results: %w", err)
		}
		for _, e := range entries {
			if e.Values["calculation_id"] != id {
				continue
			}
			res, ok, err := resultFromEntry(id, e)
			if err != nil {
				return api.Result{}, err
			}
			if !ok {
				// A job entry (no status yet) is not the result; keep waiting.
				continue
			}
			return res, nil
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return api.Result{}, api.ErrTimeout
		}
		if remaining > resultPollInterval {
			remaining = resultPollInterval
		}
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			return api.Result{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// resultPayload is the JSON document the backend publishes in the payload
// field of a stream entry.
type resultPayload struct {
	Status string `json:"status"`
	Result string `json:"result"`
	Error  *struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	} `json:"error"`
}

// resultFromEntry builds the API result from one stream entry. Entries with a
// payload are decoded as JSON; older entries carry the fields directly. The
// second return value is false for entries without a status: those are job
// entries the backend writes before the outcome exists, not results.
func resultFromEntry(id string, e stream.Entry) (api.Result, bool, error) {
	raw, ok := e.Values["payload"]
	if !ok {
		status := e.Values["status"]
		if status == "" {
			return api.Result{}, false, nil
		}
		return api.Result{
			CalculationID: id,
			Status:        status,
			Result:        e.Values["result"],
		}, true, nil
	}

	var payload resultPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return api.Result{}, false, fmt.Errorf("frontend: decode result payload: %w", err)
	}
	if payload.Status == "" {
		return api.Result{}, false, nil
	}
	res := api.Result{
		CalculationID: id,
		Status:        payload.Status,
		Result:        payload.Result,
	}
	if payload.Error != nil {
		res.Error = &api.ResultError{Code: payload.Error.Code, Detail: payload.Error.Detail}
	}
	return res, true, nil
}

// HistorySource lists retained calculations.
type HistorySource interface {
	History(ctx context.Context, limit int) ([]store.Calculation, error)
	HistoryForOwner(ctx context.Context, ownerSub string, limit int) ([]store.Calculation, error)
	AdminHistory(ctx context.Context, limit int) ([]store.Calculation, error)
}

// History adapts a HistorySource to the API's history entries.
type History struct {
	source HistorySource
}

// NewHistory builds a History adapter for source.
func NewHistory(source HistorySource) *History {
	return &History{source: source}
}

// History returns at most limit calculations as API entries. Without a
// session it falls back to the unfiltered history; an admin sees the union of
// every owner's retained rows, every other session only its own calculations.
func (h *History) History(ctx context.Context, limit int) ([]api.Entry, error) {
	var (
		calcs []store.Calculation
		err   error
	)
	if sess, ok := auth.SessionFrom(ctx); ok {
		if sess.Role == "admin" {
			calcs, err = h.source.AdminHistory(ctx, limit)
		} else {
			calcs, err = h.source.HistoryForOwner(ctx, sess.Sub, limit)
		}
	} else {
		calcs, err = h.source.History(ctx, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("frontend: history: %w", err)
	}
	entries := make([]api.Entry, 0, len(calcs))
	for _, c := range calcs {
		entries = append(entries, api.Entry{
			CalculationID: c.ID,
			Operator:      c.Operator,
			Left:          c.Left,
			Right:         c.Right,
			Result:        c.Result,
			CreatedAt:     c.CreatedAt,
		})
	}
	return entries, nil
}

// Pinger checks a connection and honours the context.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Health reports the availability of the dependencies.
type Health struct {
	pinger  Pinger
	address string
}

// NewHealth builds a Health probe for the dependency at address.
func NewHealth(pinger Pinger, address string) *Health {
	return &Health{pinger: pinger, address: address}
}

// Healthy returns nil if the dependency answers, its error otherwise.
func (h *Health) Healthy(ctx context.Context) error {
	if err := h.pinger.PingContext(ctx); err != nil {
		return fmt.Errorf("frontend: health %s: %w", h.address, err)
	}
	return nil
}
