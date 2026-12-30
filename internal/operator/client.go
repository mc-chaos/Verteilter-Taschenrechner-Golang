package operator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// maxResponseBytes is the maximum response body size the client reads
// (docs/architecture.md 4.2).
const maxResponseBytes = 64 * 1024

// ErrUnavailable reports that the operator service could not be reached, that
// reading its response failed, or that it returned a server-side (5xx) error.
// Callers can match it with errors.Is.
var ErrUnavailable = errors.New("operator: service unavailable")

// RemoteError represents a 4xx JSON error returned by the operator service.
type RemoteError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int
	// Code is the machine-readable error code from the response body.
	Code string
	// Detail is the human-readable description from the response body.
	Detail string
}

// Error returns a human-readable description of the remote error.
func (e *RemoteError) Error() string {
	return fmt.Sprintf("operator service error (%d %s): %s", e.StatusCode, e.Code, e.Detail)
}

// Client is an HTTP client for the operator service.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient returns a Client that talks to the operator service at baseURL.
// A nil hc uses a client with a 30s timeout.
func NewClient(baseURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{baseURL: baseURL, http: hc}
}

// Calculate sends operator and the two operands to the operator service and
// returns the decimal result. operator must be one of +, -, * or /. A 4xx
// response yields a *RemoteError; connection, read and 5xx failures yield an
// error that matches errors.Is(err, ErrUnavailable). An invalid operator
// returns an error without any HTTP request.
func (c *Client) Calculate(ctx context.Context, operator, left, right string) (string, error) {
	path, ok := operatorPath(operator)
	if !ok {
		return "", fmt.Errorf("operator: unsupported operator %q", operator)
	}
	payload, err := json.Marshal(map[string]string{"left": left, "right": right})
	if err != nil {
		return "", fmt.Errorf("operator: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("%w: build request: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if tp := telemetry.InjectTraceparent(ctx); tp != "" {
		req.Header.Set("traceparent", tp)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: read response: %v", ErrUnavailable, err)
	}
	if len(body) > maxResponseBytes {
		return "", fmt.Errorf("%w: response body exceeds %d bytes", ErrUnavailable, maxResponseBytes)
	}

	if resp.StatusCode >= 500 {
		return "", fmt.Errorf("%w: server returned %d", ErrUnavailable, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return "", remoteError(resp.StatusCode, body)
	}

	var out struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("%w: decode result: %v", ErrUnavailable, err)
	}
	return out.Result, nil
}

// operatorPath maps an operator to its service path.
func operatorPath(operator string) (string, bool) {
	switch operator {
	case "+":
		return "/add", true
	case "-":
		return "/sub", true
	case "*":
		return "/mul", true
	case "/":
		return "/div", true
	default:
		return "", false
	}
}

// remoteError decodes a 4xx response body into a *RemoteError, tolerating a
// non-JSON body by falling back to a generic code.
func remoteError(status int, body []byte) *RemoteError {
	var er errorResponse
	if err := json.Unmarshal(body, &er); err != nil {
		return &RemoteError{StatusCode: status, Code: "UNKNOWN", Detail: string(body)}
	}
	return &RemoteError{StatusCode: status, Code: er.Code, Detail: er.Detail}
}
