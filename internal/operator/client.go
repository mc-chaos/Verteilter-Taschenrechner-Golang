package operator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrUnavailable reports that the operator service could not be reached or
// answered with a server error. Callers map it to their own fault code.
var ErrUnavailable = errors.New("operator service unavailable")

// maxResponseBytes bounds the response body the client reads.
const maxResponseBytes = 64 * 1024

// paths maps a calculator operator to the operator endpoint.
var paths = map[string]string{
	"+": "/add",
	"-": "/sub",
	"*": "/mul",
	"/": "/div",
}

// Client calls the operator service over HTTP.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient builds a client for baseURL. A nil hc means http.DefaultClient.
func NewClient(baseURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: hc}
}

type clientRequest struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

type clientResponse struct {
	Result string `json:"result"`
}

// RemoteError is an error answer of the operator service.
type RemoteError struct {
	StatusCode int
	Code       string
	Detail     string
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("operator: %s: %s (status %d)", e.Code, e.Detail, e.StatusCode)
}

// Calculate sends operator with the two operands to the operator service and
// returns its result. Unreachable service and 5xx answers wrap ErrUnavailable.
func (c *Client) Calculate(ctx context.Context, operator, left, right string) (string, error) {
	path, ok := paths[operator]
	if !ok {
		return "", fmt.Errorf("operator: unsupported operator %q", operator)
	}

	body, err := json.Marshal(clientRequest{Left: left, Right: right})
	if err != nil {
		return "", fmt.Errorf("operator: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("operator: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("%w: read response: %v", ErrUnavailable, err)
	}

	if resp.StatusCode >= http.StatusInternalServerError {
		return "", fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		if json.Unmarshal(data, &e) == nil && e.Code != "" {
			return "", &RemoteError{StatusCode: resp.StatusCode, Code: e.Code, Detail: e.Detail}
		}
		return "", &RemoteError{StatusCode: resp.StatusCode, Code: "INVALID_RESPONSE", Detail: strings.TrimSpace(string(data))}
	}

	var out clientResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("operator: decode response: %w", err)
	}
	return out.Result, nil
}
