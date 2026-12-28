package stream

// Hand-written in-process RESP2 fake over net.Pipe. No external Redis, no
// external libraries. One goroutine reads RESP array commands (arrays of bulk
// strings, as Redis clients send them) and answers through a per-test
// responder function that returns raw RESP2 bytes. An empty reply string (or
// a nil responder) means "do not answer", which lets tests exercise blocking
// reads and context cancellation.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRedis struct {
	conn net.Conn
	cmds chan []string
	done chan struct{}
}

// newFakeRedis starts the fake server and returns a Client wired to it.
func newFakeRedis(t *testing.T, respond func(cmd []string) string) (*Client, *fakeRedis) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	f := &fakeRedis{
		conn: serverConn,
		cmds: make(chan []string, 256),
		done: make(chan struct{}),
	}
	go f.serve(respond)
	c := New(clientConn)
	t.Cleanup(func() {
		// Close the server end first: a hung client call holds the client
		// mutex while blocked on pipe I/O, so closing the client first could
		// deadlock the cleanup. Closing the pipe unblocks both ends.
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

// newTruncatingFake answers the first command with rawReply and then closes
// the connection, so the client observes a truncated RESP value.
func newTruncatingFake(t *testing.T, rawReply string) *Client {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	go func() {
		defer func() { _ = serverConn.Close() }()
		r := bufio.NewReader(serverConn)
		if _, err := readCommand(r); err != nil {
			return
		}
		_, _ = io.WriteString(serverConn, rawReply)
	}()
	c := New(clientConn)
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = c.Close()
	})
	return c
}

// readCommand reads one RESP array of bulk strings (the client wire format).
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

// nextCommand waits for the next command the client sent.
func nextCommand(t *testing.T, f *fakeRedis) []string {
	t.Helper()
	select {
	case cmd := <-f.cmds:
		return cmd
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a command from the client")
		return nil
	}
}

// wantCommand asserts the exact next command, argument by argument.
func wantCommand(t *testing.T, f *fakeRedis, want []string) {
	t.Helper()
	got := nextCommand(t, f)
	if len(got) != len(want) {
		t.Fatalf("command mismatch:\n got %q\nwant %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("command mismatch at arg %d:\n got %q\nwant %q", i, got, want)
		}
	}
}

// callWithTimeout runs a client call and fails the test if it does not return
// within 3s. Used where a broken implementation could block forever.
func callWithTimeout(t *testing.T, fn func() error) error {
	t.Helper()
	return callWithGuard(t, 3*time.Second, fn)
}

// callWithGuard is callWithTimeout with an explicit guard duration, for
// tests that must tolerate scheduler delay under -race load.
func callWithGuard(t *testing.T, guard time.Duration, fn func() error) error {
	t.Helper()
	ch := make(chan error, 1)
	go func() { ch <- fn() }()
	select {
	case err := <-ch:
		return err
	case <-time.After(guard):
		t.Fatalf("client call did not return within %s", guard)
		return nil
	}
}

// callNoPanic runs a client call, fails the test on a panic (a panic is a
// contract violation, not an acceptable error), and fails on a hang.
func callNoPanic(t *testing.T, fn func() error) error {
	t.Helper()
	type result struct {
		err      error
		panicked any
	}
	ch := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				ch <- result{panicked: p}
			}
		}()
		ch <- result{err: fn()}
	}()
	select {
	case r := <-ch:
		if r.panicked != nil {
			t.Fatalf("client panicked instead of returning an error: %v", r.panicked)
		}
		return r.err
	case <-time.After(3 * time.Second):
		t.Fatal("client call did not return within 3s")
		return nil
	}
}

// timeoutOnceConn is a scripted in-memory net.Conn for F5: the very first
// Read returns a timeout error (os.ErrDeadlineExceeded, a net.Error with
// Timeout()=true) while the caller's context is still valid; every later
// Read serves prepared reply bytes. Writes never block. No timers, no
// goroutines, no scheduling: the timeout-before-context-expiry interleaving
// is forced exactly once, deterministically.
type timeoutOnceConn struct {
	mu        sync.Mutex
	closed    bool
	firstRead bool
	replies   bytes.Buffer
	writes    bytes.Buffer
}

func (c *timeoutOnceConn) Read(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	if !c.firstRead {
		c.firstRead = true
		return 0, os.ErrDeadlineExceeded
	}
	if c.replies.Len() == 0 {
		return 0, io.EOF
	}
	return c.replies.Read(b)
}

func (c *timeoutOnceConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	return c.writes.Write(b)
}

func (c *timeoutOnceConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

func (c *timeoutOnceConn) LocalAddr() net.Addr              { return stubAddr{} }
func (c *timeoutOnceConn) RemoteAddr() net.Addr             { return stubAddr{} }
func (c *timeoutOnceConn) SetDeadline(time.Time) error      { return nil }
func (c *timeoutOnceConn) SetReadDeadline(time.Time) error  { return nil }
func (c *timeoutOnceConn) SetWriteDeadline(time.Time) error { return nil }

type stubAddr struct{}

func (stubAddr) Network() string { return "stub" }
func (stubAddr) String() string  { return "stub" }

// Test-side RESP2 encoders. Independent of the client implementation.

func rBulk(s string) string   { return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n" }
func rSimple(s string) string { return "+" + s + "\r\n" }
func rError(s string) string  { return "-" + s + "\r\n" }
func rInt(n int) string       { return ":" + strconv.Itoa(n) + "\r\n" }

func rArray(elems ...string) string {
	return "*" + strconv.Itoa(len(elems)) + "\r\n" + strings.Join(elems, "")
}

const rNullArray = "*-1\r\n"
const rNullBulk = "$-1\r\n"

// entryReply encodes one stream entry: [id, [field, value, ...]].
// fields is a flat key/value list.
func entryReply(id string, fields ...string) string {
	elems := make([]string, 0, len(fields))
	for _, f := range fields {
		elems = append(elems, rBulk(f))
	}
	return rArray(rBulk(id), rArray(elems...))
}

// streamReply encodes an XREAD/XREADGROUP answer for one stream.
func streamReply(name string, entries ...string) string {
	return rArray(rArray(rBulk(name), rArray(entries...)))
}
