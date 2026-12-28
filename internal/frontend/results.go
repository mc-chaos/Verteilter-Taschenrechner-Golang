package frontend

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// Result is the outcome of a calculation observed on the result stream.
type Result struct {
	CalculationID string
	Status        string
	Result        string
	ErrorCode     string
	ErrorDetail   string
}

// ErrResultTimeout reports that the caller's context expired before a
// matching result entry arrived. It is matchable with errors.Is.
var ErrResultTimeout = errors.New("frontend: no result within the waiting window")

// readCount is how many entries each XREAD requests. The spec pins only that
// it is a positive integer.
const readCount = 100

// StreamConsumer waits for the result of a single calculation by reading the
// configured result stream (architecture 5.2, ADR-012, FR-017).
type StreamConsumer struct {
	client     *stream.Client
	streamName string
}

// NewStreamConsumer returns a consumer that reads streamName via c.
func NewStreamConsumer(c *stream.Client, streamName string) *StreamConsumer {
	return &StreamConsumer{client: c, streamName: streamName}
}

// WaitResult blocks until a matching terminal entry (status done, error or
// timeout) for calculationID appears on the result stream, or until ctx is
// canceled, in which case it returns an error matching ErrResultTimeout. A
// non-context stream read error is returned unchanged.
func (c *StreamConsumer) WaitResult(ctx context.Context, calculationID string) (Result, error) {
	lastID := "0-0"
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, ErrResultTimeout
		}
		entries, err := c.client.Read(ctx, c.streamName, lastID, readCount)
		if err != nil {
			if ctx.Err() != nil || isTimeout(err) {
				return Result{}, ErrResultTimeout
			}
			return Result{}, err
		}
		for _, e := range entries {
			lastID = e.ID
			if e.Values["calculation_id"] != calculationID {
				continue
			}
			if res, ok := decodePayload(e.Values["payload"]); ok {
				res.CalculationID = calculationID
				return res, nil
			}
		}
	}
}

// isTimeout reports whether err is a deadline/timeout rather than a genuine
// stream or protocol error. The stream client's read deadline fires slightly
// before the context deadline, so a raw "i/o timeout" (os.ErrDeadlineExceeded)
// must map to ErrResultTimeout as well. Protocol errors (for example a
// "-ERR ..." reply) carry no timeout signal and stay unchanged.
func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// resultPayload mirrors the worker's wire format (internal/worker
// publishResult). Status identifies the terminal state; a job entry has no
// status and is therefore not a result.
type resultPayload struct {
	Status string        `json:"status"`
	Result string        `json:"result"`
	Error  *resultDetail `json:"error"`
}

// resultDetail is the error object of an error/timeout result entry.
type resultDetail struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// decodePayload maps a result entry payload to a Result. It reports ok==false
// for job entries, undecodable payloads and non-terminal statuses so the
// caller keeps waiting.
func decodePayload(raw string) (Result, bool) {
	var p resultPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Result{}, false
	}
	switch p.Status {
	case "done":
		return Result{Status: "done", Result: p.Result}, true
	case "error", "timeout":
		if p.Error == nil {
			return Result{}, false
		}
		return Result{Status: p.Status, ErrorCode: p.Error.Code, ErrorDetail: p.Error.Detail}, true
	default:
		return Result{}, false
	}
}
