// Package stream implements a minimal RESP2 client for Redis Streams using
// only the standard library.
package stream

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Entry is one stream entry: an ID and its field/value pairs.
type Entry struct {
	ID     string
	Values map[string]string
}

// DefaultReadBlock is the BLOCK duration New installs on a Client.
const DefaultReadBlock = 5000 * time.Millisecond

// Client speaks RESP2 over a single connection.
type Client struct {
	conn net.Conn
	r    *bufio.Reader
	w    *bufio.Writer
	mu   sync.Mutex

	// ReadBlock is the BLOCK duration sent by Read. Zero disables BLOCK.
	ReadBlock time.Duration
}

// New wraps conn in a Client.
func New(conn net.Conn) *Client {
	return &Client{
		conn:      conn,
		r:         bufio.NewReader(conn),
		w:         bufio.NewWriter(conn),
		ReadBlock: DefaultReadBlock,
	}
}

// Close closes the underlying connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Add appends values to stream with XADD and returns the generated entry ID.
func (c *Client) Add(ctx context.Context, streamName string, values map[string]string) (string, error) {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	args := make([]string, 0, 3+2*len(keys))
	args = append(args, "XADD", streamName, "*")
	for _, k := range keys {
		args = append(args, k, values[k])
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var rep reply
	err := c.withContext(ctx, func() error {
		if err := c.writeCommand(args); err != nil {
			return err
		}
		var err error
		rep, err = c.readReply()
		return err
	})
	if err != nil {
		return "", err
	}
	if rep.typ == '-' {
		return "", errors.New(rep.text)
	}
	if rep.null || (rep.typ != '$' && rep.typ != '+') {
		return "", fmt.Errorf("stream: unexpected XADD reply %q", rep.typ)
	}
	return rep.text, nil
}

// Read fetches up to count entries newer than lastID with XREAD.
func (c *Client) Read(ctx context.Context, streamName, lastID string, count int) ([]Entry, error) {
	args := []string{"XREAD", "COUNT", strconv.Itoa(count)}
	if c.ReadBlock > 0 {
		args = append(args, "BLOCK", strconv.FormatInt(c.ReadBlock.Milliseconds(), 10))
	}
	args = append(args, "STREAMS", streamName, lastID)

	c.mu.Lock()
	defer c.mu.Unlock()

	var rep reply
	err := c.withContext(ctx, func() error {
		if err := c.writeCommand(args); err != nil {
			return err
		}
		var err error
		rep, err = c.readReply()
		return err
	})
	if err != nil {
		return nil, err
	}
	if rep.typ == '-' {
		return nil, errors.New(rep.text)
	}
	return parseEntries(rep)
}

// CreateGroup creates the consumer group group on streamName with XGROUP
// CREATE, starting at startID. The stream is created if it does not exist
// (MKSTREAM).
func (c *Client) CreateGroup(ctx context.Context, streamName, group, startID string) error {
	args := []string{"XGROUP", "CREATE", streamName, group, startID, "MKSTREAM"}

	c.mu.Lock()
	defer c.mu.Unlock()

	var rep reply
	err := c.withContext(ctx, func() error {
		if err := c.writeCommand(args); err != nil {
			return err
		}
		var err error
		rep, err = c.readReply()
		return err
	})
	if err != nil {
		return err
	}
	if rep.typ == '-' {
		return errors.New(rep.text)
	}
	if rep.typ != '+' {
		return fmt.Errorf("stream: unexpected XGROUP CREATE reply %q", rep.typ)
	}
	return nil
}

// ReadGroup reads up to count new entries from streamName for consumer of
// group with XREADGROUP.
func (c *Client) ReadGroup(ctx context.Context, streamName, group, consumer string, count int) ([]Entry, error) {
	args := []string{
		"XREADGROUP", "GROUP", group, consumer,
		"COUNT", strconv.Itoa(count),
		"STREAMS", streamName, ">",
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var rep reply
	err := c.withContext(ctx, func() error {
		if err := c.writeCommand(args); err != nil {
			return err
		}
		var err error
		rep, err = c.readReply()
		return err
	})
	if err != nil {
		return nil, err
	}
	if rep.typ == '-' {
		return nil, errors.New(rep.text)
	}
	return parseEntries(rep)
}

// Ack acknowledges the entries ids of streamName for group with XACK and
// returns how many of them were pending.
func (c *Client) Ack(ctx context.Context, streamName, group string, ids ...string) (int, error) {
	args := make([]string, 0, 3+len(ids))
	args = append(args, "XACK", streamName, group)
	args = append(args, ids...)

	c.mu.Lock()
	defer c.mu.Unlock()

	var rep reply
	err := c.withContext(ctx, func() error {
		if err := c.writeCommand(args); err != nil {
			return err
		}
		var err error
		rep, err = c.readReply()
		return err
	})
	if err != nil {
		return 0, err
	}
	if rep.typ == '-' {
		return 0, errors.New(rep.text)
	}
	if rep.typ != ':' {
		return 0, fmt.Errorf("stream: unexpected XACK reply %q", rep.typ)
	}
	return int(rep.num), nil
}

// withContext runs fn while honouring ctx: it installs the context deadline on
// the connection and unblocks a pending read or write when ctx is canceled.
func (c *Client) withContext(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.conn.SetDeadline(deadline)
	} else {
		_ = c.conn.SetDeadline(time.Time{})
	}

	done := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			_ = c.conn.SetDeadline(time.Now().Add(-time.Hour))
		case <-done:
		}
	}()

	err := fn()

	close(done)
	<-watcherDone
	_ = c.conn.SetDeadline(time.Time{})

	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
	}
	return err
}

// writeCommand sends args as a RESP array of bulk strings.
func (c *Client) writeCommand(args []string) error {
	if _, err := fmt.Fprintf(c.w, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, a := range args {
		if _, err := fmt.Fprintf(c.w, "$%d\r\n%s\r\n", len(a), a); err != nil {
			return err
		}
	}
	return c.w.Flush()
}

// reply is one parsed RESP2 value.
type reply struct {
	typ  byte // '+', '-', ':', '$' or '*'
	text string
	num  int64
	arr  []reply
	null bool
}

// readReply parses one RESP2 value from the connection.
func (c *Client) readReply() (reply, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return reply{}, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return reply{}, errors.New("stream: empty RESP line")
	}

	typ, rest := line[0], line[1:]
	switch typ {
	case '+', '-':
		return reply{typ: typ, text: rest}, nil
	case ':':
		n, err := strconv.ParseInt(rest, 10, 64)
		if err != nil {
			return reply{}, fmt.Errorf("stream: bad integer %q: %w", line, err)
		}
		return reply{typ: typ, num: n}, nil
	case '$':
		n, err := strconv.Atoi(rest)
		if err != nil {
			return reply{}, fmt.Errorf("stream: bad bulk length %q: %w", line, err)
		}
		if n < 0 {
			return reply{typ: typ, null: true}, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return reply{}, err
		}
		return reply{typ: typ, text: string(buf[:n])}, nil
	case '*':
		n, err := strconv.Atoi(rest)
		if err != nil {
			return reply{}, fmt.Errorf("stream: bad array length %q: %w", line, err)
		}
		if n < 0 {
			return reply{typ: typ, null: true}, nil
		}
		arr := make([]reply, n)
		for i := range arr {
			arr[i], err = c.readReply()
			if err != nil {
				return reply{}, err
			}
		}
		return reply{typ: typ, arr: arr}, nil
	default:
		return reply{}, fmt.Errorf("stream: unknown RESP type %q", typ)
	}
}

// parseEntries turns an XREAD reply into entries. A nil reply yields an empty,
// non-nil slice.
func parseEntries(rep reply) ([]Entry, error) {
	entries := []Entry{}
	if rep.null {
		return entries, nil
	}
	if rep.typ != '*' {
		return nil, fmt.Errorf("stream: unexpected XREAD reply %q", rep.typ)
	}
	for _, streamReply := range rep.arr {
		if streamReply.typ != '*' || len(streamReply.arr) < 2 {
			return nil, errors.New("stream: malformed XREAD stream reply")
		}
		list := streamReply.arr[1]
		if list.null {
			continue
		}
		if list.typ != '*' {
			return nil, errors.New("stream: malformed XREAD entry list")
		}
		for _, e := range list.arr {
			if e.typ != '*' || len(e.arr) < 2 {
				return nil, errors.New("stream: malformed XREAD entry")
			}
			fields := e.arr[1]
			values := make(map[string]string, len(fields.arr)/2)
			for i := 0; i+1 < len(fields.arr); i += 2 {
				values[fields.arr[i].text] = fields.arr[i+1].text
			}
			entries = append(entries, Entry{ID: e.arr[0].text, Values: values})
		}
	}
	return entries, nil
}
