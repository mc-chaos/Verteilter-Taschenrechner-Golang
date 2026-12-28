package frontend

// Contract tests for the result-stream consumer (TASK-34.9; SPECS 7.3,
// FR-013, FR-017; ADR-012; architecture 5.2). Implemented by smith; the
// pinned seam is:
//
//   - type Result struct { CalculationID, Status, Result, ErrorCode, ErrorDetail string }
//   - var ErrResultTimeout = errors.New(...)   // matchable with errors.Is
//   - func NewStreamConsumer(c *stream.Client, streamName string) *StreamConsumer
//   - func (c *StreamConsumer) WaitResult(ctx context.Context, calculationID string) (Result, error)
//
// WaitResult reads the configured result stream with XREAD COUNT <n>
// BLOCK 5000 STREAMS <streamName> <lastID> (FR-017; the COUNT value is not
// pinned by the spec, only that it is a positive integer). It starts at
// "0-0" so a result published before the call is still found, and advances
// lastID past the highest entry ID seen after each batch. The caller's
// context bounds the waiting window; when it expires before a matching
// entry arrives, WaitResult returns an error matching ErrResultTimeout.
// A non-context stream read error is returned unchanged.
//
// An entry matches when its calculation_id field equals the requested ID
// and its payload JSON (the worker's wire format, internal/worker
// publishResult) carries status "done", "error" or "timeout":
//
//	{"status":"done","result":"42"}
//	{"status":"error","error":{"code":"CALCULATION_FAILED","detail":"..."}}
//
// Job entries (payload without status), entries for other IDs, other
// status values and undecodable payloads are skipped; the consumer keeps
// waiting. done maps to Result.Result; error/timeout map to
// Result.ErrorCode/ErrorDetail.
//
// The tests use a hand-written in-process RESP2 fake over net.Pipe (same
// pattern as internal/stream/fake_test.go); no external Redis is involved.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

const resultTestID = "3f2b8c1e-9d4a-4b7e-8c2f-1a5d6e7f8a90"

// fakeRedis answers RESP commands through a per-test responder. An empty
// reply means "do not answer", which exercises the blocking window.
type fakeRedis struct {
	conn net.Conn
	cmds chan []string
	done chan struct{}
}

func newFakeRedis(t *testing.T, respond func(cmd []string) string) (*stream.Client, *fakeRedis) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	f := &fakeRedis{
		conn: serverConn,
		cmds: make(chan []string, 256),
		done: make(chan struct{}),
	}
	go f.serve(respond)
	c := stream.New(clientConn)
	t.Cleanup(func() {
		// Close the server end first so a blocked client call unblocks.
		_ = serverConn.Close()
		_ = c.Close()
		select {
		case <-f.done:
		case <-time.After(2 * time.Second):
			t.Error("fake server did not shut down within 2s")
		}
	})
	return c, f
}

func (f *fakeRedis) serve(respond func(cmd []string) string) {
	defer close(f.done)
	r := bufio.NewReader(f.conn)
	for {
		cmd, err := readCommand(r)
		if err != nil {
			return
		}
		f.cmds <- cmd
		if respond == nil {
			continue
		}
		reply := respond(cmd)
		if reply == "" {
			continue
		}
		if _, err := io.WriteString(f.conn, reply); err != nil {
			return
		}
	}
}

// readCommand reads one RESP array of bulk strings.
func readCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if len(line) == 0 || line[0] != '*' {
		return nil, fmt.Errorf("fake: want array header, got %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil || n <= 0 {
		return nil, fmt.Errorf("fake: bad array length %q", line)
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		hdr = strings.TrimRight(hdr, "\r\n")
		if len(hdr) == 0 || hdr[0] != '$' {
			return nil, fmt.Errorf("fake: want bulk header, got %q", hdr)
		}
		size, err := strconv.Atoi(hdr[1:])
		if err != nil || size < 0 {
			return nil, fmt.Errorf("fake: bad bulk length %q", hdr)
		}
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:size]))
	}
	return args, nil
}

func nextCommand(t *testing.T, f *fakeRedis) []string {
	t.Helper()
	select {
	case cmd := <-f.cmds:
		return cmd
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a command from the consumer")
		return nil
	}
}

// wantXREAD asserts the XREAD shape required by FR-017 and returns the
// starting ID argument. COUNT must be a positive integer; its value is not
// pinned by the spec.
func wantXREAD(t *testing.T, cmd []string, wantStream string) (startID string) {
	t.Helper()
	if len(cmd) != 8 || cmd[0] != "XREAD" || cmd[1] != "COUNT" {
		t.Fatalf("command = %q, want XREAD COUNT <n> BLOCK 5000 STREAMS <stream> <id>", cmd)
	}
	count, err := strconv.Atoi(cmd[2])
	if err != nil || count <= 0 {
		t.Fatalf("XREAD COUNT = %q, want a positive integer", cmd[2])
	}
	if cmd[3] != "BLOCK" || cmd[4] != "5000" {
		t.Fatalf("command = %q, want BLOCK 5000 (FR-017)", cmd)
	}
	if cmd[5] != "STREAMS" || cmd[6] != wantStream {
		t.Fatalf("command = %q, want STREAMS %s", cmd, wantStream)
	}
	return cmd[7]
}

// Test-side RESP2 encoders, independent of the client implementation.

func rBulk(s string) string { return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n" }

func rArray(elems ...string) string {
	return "*" + strconv.Itoa(len(elems)) + "\r\n" + strings.Join(elems, "")
}

func entryReply(id string, fields ...string) string {
	elems := make([]string, 0, len(fields))
	for _, f := range fields {
		elems = append(elems, rBulk(f))
	}
	return rArray(rBulk(id), rArray(elems...))
}

func streamReply(name string, entries ...string) string {
	return rArray(rArray(rBulk(name), rArray(entries...)))
}

// resultEntry encodes a worker result entry for id with the given payload.
func resultEntry(entryID, id, payload string) string {
	return entryReply(entryID, "calculation_id", id, "payload", payload)
}

// waitCall runs WaitResult under a guard so a broken implementation cannot
// hang the suite.
func waitCall(t *testing.T, c *StreamConsumer, ctx context.Context, id string) (Result, error) {
	t.Helper()
	type res struct {
		r   Result
		err error
	}
	ch := make(chan res, 1)
	go func() {
		r, err := c.WaitResult(ctx, id)
		ch <- res{r, err}
	}()
	select {
	case r := <-ch:
		return r.r, r.err
	case <-time.After(5 * time.Second):
		t.Fatal("WaitResult did not return within 5s")
		return Result{}, nil
	}
}

func TestWaitResultDoneEntry(t *testing.T) {
	client, fake := newFakeRedis(t, func(cmd []string) string {
		return streamReply("results", resultEntry("1-0", resultTestID, `{"status":"done","result":"42"}`))
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := waitCall(t, c, ctx, resultTestID)
	if err != nil {
		t.Fatalf("WaitResult = %v, want nil", err)
	}
	want := Result{CalculationID: resultTestID, Status: "done", Result: "42"}
	if got != want {
		t.Fatalf("WaitResult = %+v, want %+v", got, want)
	}
	if startID := wantXREAD(t, nextCommand(t, fake), "results"); startID != "0-0" {
		t.Fatalf("first XREAD starts at %q, want 0-0 (results published before the call must be found)", startID)
	}
}

func TestWaitResultFiltersByIDAndStatus(t *testing.T) {
	batches := []string{
		streamReply("results",
			// Job entry for the same ID: payload has no status -> skip.
			resultEntry("1-0", resultTestID, `{"operator":"+","left":"1","right":"2"}`),
			// Result for another ID -> skip.
			resultEntry("2-0", "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", `{"status":"done","result":"9"}`),
			// Same ID but a non-terminal status -> skip.
			resultEntry("3-0", resultTestID, `{"status":"pending"}`),
		),
		streamReply("results", resultEntry("4-0", resultTestID, `{"status":"done","result":"3"}`)),
	}
	call := 0
	client, fake := newFakeRedis(t, func(cmd []string) string {
		if call >= len(batches) {
			return ""
		}
		reply := batches[call]
		call++
		return reply
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := waitCall(t, c, ctx, resultTestID)
	if err != nil {
		t.Fatalf("WaitResult = %v, want nil", err)
	}
	if got.Status != "done" || got.Result != "3" || got.CalculationID != resultTestID {
		t.Fatalf("WaitResult = %+v, want the matching done entry with result 3", got)
	}
	if startID := wantXREAD(t, nextCommand(t, fake), "results"); startID != "0-0" {
		t.Fatalf("first XREAD starts at %q, want 0-0", startID)
	}
	if startID := wantXREAD(t, nextCommand(t, fake), "results"); startID != "3-0" {
		t.Fatalf("second XREAD starts at %q, want 3-0 (past the highest seen entry ID)", startID)
	}
}

func TestWaitResultErrorEntry(t *testing.T) {
	payload := `{"status":"error","error":{"code":"CALCULATION_FAILED","detail":"operator: division by zero"}}`
	client, _ := newFakeRedis(t, func(cmd []string) string {
		return streamReply("results", resultEntry("1-0", resultTestID, payload))
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := waitCall(t, c, ctx, resultTestID)
	if err != nil {
		t.Fatalf("WaitResult = %v, want nil", err)
	}
	want := Result{
		CalculationID: resultTestID,
		Status:        "error",
		ErrorCode:     "CALCULATION_FAILED",
		ErrorDetail:   "operator: division by zero",
	}
	if got != want {
		t.Fatalf("WaitResult = %+v, want %+v", got, want)
	}
}

func TestWaitResultTimeoutStatus(t *testing.T) {
	payload := `{"status":"timeout","error":{"code":"TIMEOUT","detail":"no result within the waiting window"}}`
	client, _ := newFakeRedis(t, func(cmd []string) string {
		return streamReply("results", resultEntry("1-0", resultTestID, payload))
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := waitCall(t, c, ctx, resultTestID)
	if err != nil {
		t.Fatalf("WaitResult = %v, want nil", err)
	}
	if got.Status != "timeout" || got.ErrorCode != "TIMEOUT" || got.ErrorDetail != "no result within the waiting window" {
		t.Fatalf("WaitResult = %+v, want the timeout entry mapped to Status/ErrorCode/ErrorDetail", got)
	}
}

func TestWaitResultWindowExpires(t *testing.T) {
	// The fake never answers: the client blocks in XREAD BLOCK 5000 until
	// the caller's context expires.
	client, fake := newFakeRedis(t, nil)
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := waitCall(t, c, ctx, resultTestID)
	if !errors.Is(err, ErrResultTimeout) {
		t.Fatalf("WaitResult = %v, want an error matching ErrResultTimeout", err)
	}
	wantXREAD(t, nextCommand(t, fake), "results")
}

func TestWaitResultUsesConfiguredStream(t *testing.T) {
	client, fake := newFakeRedis(t, func(cmd []string) string {
		return streamReply("frontend-results", resultEntry("1-0", resultTestID, `{"status":"done","result":"7"}`))
	})
	c := NewStreamConsumer(client, "frontend-results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := waitCall(t, c, ctx, resultTestID); err != nil {
		t.Fatalf("WaitResult = %v, want nil", err)
	}
	wantXREAD(t, nextCommand(t, fake), "frontend-results")
}

func TestWaitResultReadError(t *testing.T) {
	client, _ := newFakeRedis(t, func(cmd []string) string {
		return "-ERR stream broken\r\n"
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := waitCall(t, c, ctx, resultTestID)
	if err == nil {
		t.Fatal("WaitResult = nil error, want the stream read error")
	}
	if errors.Is(err, ErrResultTimeout) {
		t.Fatalf("WaitResult = %v, want the read error, not ErrResultTimeout", err)
	}
}

func TestWaitResultSkipsUndecodablePayload(t *testing.T) {
	batches := []string{
		streamReply("results", resultEntry("1-0", resultTestID, "not-json")),
		streamReply("results", resultEntry("2-0", resultTestID, `{"status":"done","result":"5"}`)),
	}
	call := 0
	client, _ := newFakeRedis(t, func(cmd []string) string {
		if call >= len(batches) {
			return ""
		}
		reply := batches[call]
		call++
		return reply
	})
	c := NewStreamConsumer(client, "results")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := waitCall(t, c, ctx, resultTestID)
	if err != nil {
		t.Fatalf("WaitResult = %v, want nil (an undecodable payload is skipped, not fatal)", err)
	}
	if got.Status != "done" || got.Result != "5" {
		t.Fatalf("WaitResult = %+v, want the later valid done entry", got)
	}
}
