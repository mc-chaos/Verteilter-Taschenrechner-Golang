package stream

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
)

// ---------------------------------------------------------------------------
// In-process fake Redis speaking RESP over net.Pipe.
// ---------------------------------------------------------------------------

// startFake starts a RESP server on one end of a net.Pipe and returns the
// client end. Every command the server parses is delivered on received. The
// reply function returns the raw RESP answer to write; an empty string means
// the server stays silent (useful for timeout tests). The first terminal
// error of the server reader is delivered on done.
func startFake(t *testing.T, reply func(args []string) string) (net.Conn, <-chan []string, <-chan error) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	received := make(chan []string, 16)
	done := make(chan error, 1)
	t.Cleanup(func() { _ = clientConn.Close() })
	go func() {
		defer func() { _ = serverConn.Close() }()
		r := bufio.NewReader(serverConn)
		for {
			args, err := readCommand(r)
			if err != nil {
				done <- err
				return
			}
			received <- args
			if resp := reply(args); resp != "" {
				if _, err := io.WriteString(serverConn, resp); err != nil {
					done <- err
					return
				}
			}
		}
	}()
	return clientConn, received, done
}

// readCommand parses one RESP array of bulk strings.
func readCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("fake redis: expected array, got %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, fmt.Errorf("fake redis: bad array length %q: %w", line, err)
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		header = strings.TrimSuffix(strings.TrimSuffix(header, "\n"), "\r")
		if !strings.HasPrefix(header, "$") {
			return nil, fmt.Errorf("fake redis: expected bulk string, got %q", header)
		}
		length, err := strconv.Atoi(header[1:])
		if err != nil {
			return nil, fmt.Errorf("fake redis: bad bulk length %q: %w", header, err)
		}
		buf := make([]byte, length+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:length]))
	}
	return args, nil
}

// RESP helpers for the fake replies.

func bulk(s string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s) }

func array(items ...string) string {
	return fmt.Sprintf("*%d\r\n%s", len(items), strings.Join(items, ""))
}

func bulkArray(values ...string) string {
	items := make([]string, len(values))
	for i, v := range values {
		items[i] = bulk(v)
	}
	return array(items...)
}

// entry builds one stream entry [id, [k, v, ...]].
func entry(id string, kv ...string) string { return array(bulk(id), bulkArray(kv...)) }

// xreadReply builds the nested XREAD answer: [[stream, [entry, ...]]].
func xreadReply(stream string, entries ...string) string {
	return array(array(bulk(stream), array(entries...)))
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestAdd(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XADD" {
			return bulk("1700000000000-0")
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	values := map[string]string{"op": "+", "left": "1", "right": "2"}
	id, err := c.Add(context.Background(), "jobs", values)
	if err != nil {
		t.Fatalf("Add returned error: %v", err)
	}
	if id != "1700000000000-0" {
		t.Fatalf("Add returned id %q, want %q", id, "1700000000000-0")
	}

	args := <-received
	if len(args) != 3+2*len(values) {
		t.Fatalf("XADD command has %d arguments, want %d: %q", len(args), 3+2*len(values), args)
	}
	if args[0] != "XADD" || args[1] != "jobs" || args[2] != "*" {
		t.Fatalf("XADD prefix = %q, want [XADD jobs *]", args[:3])
	}
	got := map[string]string{}
	for i := 3; i+1 < len(args); i += 2 {
		got[args[i]] = args[i+1]
	}
	for k, v := range values {
		if got[k] != v {
			t.Errorf("XADD field %q = %q, want %q", k, got[k], v)
		}
	}
}

func TestRead(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREAD" {
			return xreadReply("jobs",
				entry("1700000000000-0", "op", "+", "left", "1"),
				entry("1700000000001-0", "op", "*", "right", "2"),
			)
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	entries, err := c.Read(context.Background(), "jobs", "0-0", 2)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("Read returned %d entries, want 2: %#v", len(entries), entries)
	}
	if entries[0].ID != "1700000000000-0" {
		t.Errorf("entries[0].ID = %q, want %q", entries[0].ID, "1700000000000-0")
	}
	if got := entries[0].Values; got["op"] != "+" || got["left"] != "1" || len(got) != 2 {
		t.Errorf("entries[0].Values = %#v, want op=+ left=1", got)
	}
	if entries[1].ID != "1700000000001-0" {
		t.Errorf("entries[1].ID = %q, want %q", entries[1].ID, "1700000000001-0")
	}
	if got := entries[1].Values; got["op"] != "*" || got["right"] != "2" || len(got) != 2 {
		t.Errorf("entries[1].Values = %#v, want op=* right=2", got)
	}

	args := <-received
	want := []string{"XREAD", "COUNT", "2", "BLOCK", "5000", "STREAMS", "jobs", "0-0"}
	if len(args) != len(want) {
		t.Fatalf("XREAD command = %q, want %q", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("XREAD command = %q, want %q", args, want)
		}
	}
}

func TestReadEmptyReply(t *testing.T) {
	conn, _, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREAD" {
			return "$-1\r\n" // nil array: no entries
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	entries, err := c.Read(context.Background(), "jobs", "0-0", 10)
	if err != nil {
		t.Fatalf("Read on empty reply returned error: %v", err)
	}
	if entries == nil {
		t.Fatal("Read on empty reply returned nil slice, want empty slice")
	}
	if len(entries) != 0 {
		t.Fatalf("Read on empty reply returned %d entries, want 0: %#v", len(entries), entries)
	}
}

// FR-017 contract: the frontend consumes results with "XREAD BLOCK 5000".
//
//   - Client.ReadBlock (time.Duration) configures the BLOCK option of Read.
//   - DefaultReadBlock is the default New installs: 5000 ms.
//   - Read sends "BLOCK <ms>" between COUNT and STREAMS when ReadBlock > 0;
//     with ReadBlock == 0 no BLOCK option is sent.
//   - The value is truncated to whole milliseconds.
//   - ReadGroup is out of scope: FR-017 names XREAD only, not XREADGROUP.
const fr017ReadBlock = 5000 * time.Millisecond

func TestDefaultReadBlock(t *testing.T) {
	if DefaultReadBlock != fr017ReadBlock {
		t.Fatalf("DefaultReadBlock = %v, want %v", DefaultReadBlock, fr017ReadBlock)
	}
	conn, _, _ := startFake(t, func(args []string) string { return "$-1\r\n" })
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })
	if c.ReadBlock != DefaultReadBlock {
		t.Fatalf("New(...).ReadBlock = %v, want %v", c.ReadBlock, DefaultReadBlock)
	}
}

func TestReadBlockConfigured(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREAD" {
			return "$-1\r\n"
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })
	c.ReadBlock = 250 * time.Millisecond

	if _, err := c.Read(context.Background(), "jobs", "0-0", 2); err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	assertCommand(t, <-received, []string{"XREAD", "COUNT", "2", "BLOCK", "250", "STREAMS", "jobs", "0-0"})
}

func TestReadBlockDisabled(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREAD" {
			return "$-1\r\n"
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })
	c.ReadBlock = 0

	if _, err := c.Read(context.Background(), "jobs", "0-0", 2); err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	assertCommand(t, <-received, []string{"XREAD", "COUNT", "2", "STREAMS", "jobs", "0-0"})
}

func TestErrorReply(t *testing.T) {
	const errText = "ERR unknown command"
	conn, _, _ := startFake(t, func(args []string) string {
		return "-ERR unknown command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	t.Run("Add", func(t *testing.T) {
		id, err := c.Add(context.Background(), "jobs", map[string]string{"a": "1"})
		if err == nil {
			t.Fatalf("Add returned id %q and nil error, want error", id)
		}
		if !strings.Contains(err.Error(), errText) {
			t.Errorf("Add error = %q, want it to contain %q", err, errText)
		}
	})

	t.Run("Read", func(t *testing.T) {
		entries, err := c.Read(context.Background(), "jobs", "0-0", 1)
		if err == nil {
			t.Fatalf("Read returned %#v and nil error, want error", entries)
		}
		if !strings.Contains(err.Error(), errText) {
			t.Errorf("Read error = %q, want it to contain %q", err, errText)
		}
	})
}

func TestContextCancellation(t *testing.T) {
	// The fake parses the command but never answers.
	silent := func(args []string) string { return "" }

	t.Run("already canceled", func(t *testing.T) {
		conn, _, _ := startFake(t, silent)
		c := New(conn)
		t.Cleanup(func() { _ = c.Close() })

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		done := make(chan error, 1)
		go func() {
			_, err := c.Add(ctx, "jobs", map[string]string{"a": "1"})
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("Add with canceled context returned nil error")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Add hung with canceled context")
		}
	})

	t.Run("timeout", func(t *testing.T) {
		conn, _, _ := startFake(t, silent)
		c := New(conn)
		t.Cleanup(func() { _ = c.Close() })

		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		done := make(chan error, 1)
		go func() {
			_, err := c.Read(ctx, "jobs", "0-0", 1)
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("Read with timed out context returned nil error")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Read hung after context timeout")
		}
	})
}

func TestCloseClosesConnection(t *testing.T) {
	conn, _, done := startFake(t, func(args []string) string { return "" })
	c := New(conn)

	if err := c.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("fake redis saw %v after Close, want EOF", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fake redis did not notice the closed connection")
	}
}

// assertCommand compares a received command with the expected one, argument
// by argument and in order.
func assertCommand(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("command = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("command = %q, want %q", got, want)
		}
	}
}

func TestCreateGroup(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XGROUP" {
			return "+OK\r\n"
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	if err := c.CreateGroup(context.Background(), "jobs", "workers", "0-0"); err != nil {
		t.Fatalf("CreateGroup returned error: %v", err)
	}
	assertCommand(t, <-received, []string{"XGROUP", "CREATE", "jobs", "workers", "0-0", "MKSTREAM"})
}

func TestCreateGroupError(t *testing.T) {
	const errText = "BUSYGROUP Consumer Group name already exists"
	conn, _, _ := startFake(t, func(args []string) string {
		return "-BUSYGROUP Consumer Group name already exists\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	err := c.CreateGroup(context.Background(), "jobs", "workers", "0-0")
	if err == nil {
		t.Fatal("CreateGroup returned nil error, want error")
	}
	if !strings.Contains(err.Error(), errText) {
		t.Errorf("CreateGroup error = %q, want it to contain %q", err, errText)
	}
}

func TestReadGroup(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREADGROUP" {
			return xreadReply("jobs",
				entry("1700000000000-0", "op", "+", "left", "1"),
				entry("1700000000001-0", "op", "*", "right", "2"),
			)
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	entries, err := c.ReadGroup(context.Background(), "jobs", "workers", "c1", 2)
	if err != nil {
		t.Fatalf("ReadGroup returned error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ReadGroup returned %d entries, want 2: %#v", len(entries), entries)
	}
	if entries[0].ID != "1700000000000-0" {
		t.Errorf("entries[0].ID = %q, want %q", entries[0].ID, "1700000000000-0")
	}
	if got := entries[0].Values; got["op"] != "+" || got["left"] != "1" || len(got) != 2 {
		t.Errorf("entries[0].Values = %#v, want op=+ left=1", got)
	}
	if entries[1].ID != "1700000000001-0" {
		t.Errorf("entries[1].ID = %q, want %q", entries[1].ID, "1700000000001-0")
	}
	if got := entries[1].Values; got["op"] != "*" || got["right"] != "2" || len(got) != 2 {
		t.Errorf("entries[1].Values = %#v, want op=* right=2", got)
	}

	assertCommand(t, <-received, []string{
		"XREADGROUP", "GROUP", "workers", "c1", "COUNT", "2", "STREAMS", "jobs", ">",
	})
}

func TestReadGroupEmptyReply(t *testing.T) {
	conn, _, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XREADGROUP" {
			return "$-1\r\n" // nil array: no entries
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	entries, err := c.ReadGroup(context.Background(), "jobs", "workers", "c1", 10)
	if err != nil {
		t.Fatalf("ReadGroup on empty reply returned error: %v", err)
	}
	if entries == nil {
		t.Fatal("ReadGroup on empty reply returned nil slice, want empty slice")
	}
	if len(entries) != 0 {
		t.Fatalf("ReadGroup on empty reply returned %d entries, want 0: %#v", len(entries), entries)
	}
}

func TestAck(t *testing.T) {
	conn, received, _ := startFake(t, func(args []string) string {
		if len(args) > 0 && args[0] == "XACK" {
			return ":2\r\n"
		}
		return "-ERR unexpected command\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	n, err := c.Ack(context.Background(), "jobs", "workers", "1-0", "2-0")
	if err != nil {
		t.Fatalf("Ack returned error: %v", err)
	}
	if n != 2 {
		t.Fatalf("Ack returned %d, want 2", n)
	}
	assertCommand(t, <-received, []string{"XACK", "jobs", "workers", "1-0", "2-0"})
}

func TestAckError(t *testing.T) {
	const errText = "ERR no such key"
	conn, _, _ := startFake(t, func(args []string) string {
		return "-ERR no such key\r\n"
	})
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	n, err := c.Ack(context.Background(), "jobs", "workers", "1-0")
	if err == nil {
		t.Fatalf("Ack returned %d and nil error, want error", n)
	}
	if !strings.Contains(err.Error(), errText) {
		t.Errorf("Ack error = %q, want it to contain %q", err, errText)
	}
}

func TestConsumerGroupContext(t *testing.T) {
	// The fake parses the command but never answers.
	silent := func(args []string) string { return "" }

	calls := map[string]func(context.Context, *Client) error{
		"CreateGroup": func(ctx context.Context, c *Client) error {
			return c.CreateGroup(ctx, "jobs", "workers", "0-0")
		},
		"ReadGroup": func(ctx context.Context, c *Client) error {
			_, err := c.ReadGroup(ctx, "jobs", "workers", "c1", 1)
			return err
		},
		"Ack": func(ctx context.Context, c *Client) error {
			_, err := c.Ack(ctx, "jobs", "workers", "1-0")
			return err
		},
	}

	waitErr := func(t *testing.T, done <-chan error, what string) {
		t.Helper()
		select {
		case err := <-done:
			if err == nil {
				t.Fatalf("%s returned nil error, want error", what)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s hung", what)
		}
	}

	for name, call := range calls {
		t.Run(name+"/already canceled", func(t *testing.T) {
			conn, _, _ := startFake(t, silent)
			c := New(conn)
			t.Cleanup(func() { _ = c.Close() })

			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			done := make(chan error, 1)
			go func() { done <- call(ctx, c) }()
			waitErr(t, done, "call with canceled context")
		})

		t.Run(name+"/timeout", func(t *testing.T) {
			conn, _, _ := startFake(t, silent)
			c := New(conn)
			t.Cleanup(func() { _ = c.Close() })

			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()

			done := make(chan error, 1)
			go func() { done <- call(ctx, c) }()
			waitErr(t, done, "call with timed out context")
		})
	}
}
