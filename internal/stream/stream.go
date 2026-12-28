// Package stream implements a minimal RESP2 client for Redis Streams.
//
// It covers the commands the calculator pipeline relies on: XADD, XREAD,
// XGROUP CREATE, XREADGROUP and XACK. The client uses only the standard
// library, keeps a single connection and serializes all operations so that
// replies can never cross between concurrent callers.
package stream

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"
)

// DefaultReadBlock is the blocking timeout sent with XREAD when a caller
// does not override Client.ReadBlock. It matches the FR-017 contract
// (XREAD BLOCK 5000).
const DefaultReadBlock = 5000 * time.Millisecond

const (
	// maxBulkLen is the largest bulk string length the client accepts. It
	// mirrors Redis proto-max-bulk-len (512 MiB) so a hostile or broken
	// reply cannot force a huge allocation before its body arrives.
	maxBulkLen = 512 << 20

	// maxArrayLen bounds the number of elements the client accepts in a
	// single reply array. Stream replies are tiny; the cap exists only to
	// keep a malformed reply from triggering an oversized allocation.
	maxArrayLen = 1 << 20
)

// errClientClosed is returned by every operation once the client has been
// closed or poisoned.
var errClientClosed = errors.New("stream: client is closed")

// Entry is a single stream entry: its monotonically ordered ID and the
// flat field/value map stored with it.
type Entry struct {
	ID     string
	Values map[string]string
}

// Client is a minimal RESP2 client for Redis Streams. It owns a single
// net.Conn and serializes all commands over a mutex so that concurrent
// callers can never observe crossed replies.
type Client struct {
	// ReadBlock is the BLOCK timeout, in milliseconds, sent with XREAD by
	// Read. A value of zero omits the BLOCK argument, which makes Read
	// return immediately instead of blocking. ReadGroup never sends BLOCK.
	ReadBlock time.Duration

	conn   net.Conn
	r      *bufio.Reader
	w      *bufio.Writer
	mu     sync.Mutex
	closed bool
}

// New wraps conn in a Client with ReadBlock defaulting to DefaultReadBlock.
func New(conn net.Conn) *Client {
	return &Client{
		ReadBlock: DefaultReadBlock,
		conn:      conn,
		r:         bufio.NewReader(conn),
		w:         bufio.NewWriter(conn),
	}
}

// Close closes the underlying connection. Further calls return an error;
// repeated Close calls are a no-op and always succeed.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.poisonLocked()
}

// poisonLocked marks the client as closed and closes the underlying
// connection. It is idempotent and must be called with c.mu held.
func (c *Client) poisonLocked() error {
	if c.closed {
		return nil
	}
	c.closed = true
	return c.conn.Close()
}

// Add appends one entry with the given fields to stream and returns the
// server-assigned entry ID. Field order is deterministic (keys sorted).
func (c *Client) Add(ctx context.Context, stream string, fields map[string]string) (string, error) {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	args := []string{"XADD", stream, "*"}
	for _, k := range keys {
		args = append(args, k, fields[k])
	}
	v, err := c.do(ctx, args)
	if err != nil {
		return "", err
	}
	return expectBulk(v)
}

// Read consumes up to count new entries from stream, blocking up to
// ReadBlock if the stream is empty. A null reply yields a non-nil empty
// slice.
func (c *Client) Read(ctx context.Context, stream string, id string, count int) ([]Entry, error) {
	args := []string{"XREAD", "COUNT", strconv.Itoa(count)}
	if c.ReadBlock > 0 {
		args = append(args, "BLOCK", strconv.FormatInt(int64(c.ReadBlock/time.Millisecond), 10))
	}
	args = append(args, "STREAMS", stream, id)
	return c.readReply(ctx, args)
}

// CreateGroup creates consumer group group on stream, starting at id, and
// creates the stream if it does not exist yet (MKSTREAM).
func (c *Client) CreateGroup(ctx context.Context, stream, group, id string) error {
	args := []string{"XGROUP", "CREATE", stream, group, id, "MKSTREAM"}
	v, err := c.do(ctx, args)
	if err != nil {
		return err
	}
	return expectSimple(v)
}

// ReadGroup consumes up to count new entries from stream on behalf of
// consumer in consumer group group. New entries are marked pending and are
// only delivered to this consumer again via explicit retry or XAUTOCLAIM.
func (c *Client) ReadGroup(ctx context.Context, stream, group, consumer string, count int) ([]Entry, error) {
	return c.readGroup(ctx, stream, group, consumer, count, ">")
}

// ReadGroupPending re-reads up to count entries already delivered to consumer
// in consumer group group but not yet acknowledged, i.e. the consumer's
// pending entries. It requests the XREADGROUP range starting at ID 0.
func (c *Client) ReadGroupPending(ctx context.Context, stream, group, consumer string, count int) ([]Entry, error) {
	return c.readGroup(ctx, stream, group, consumer, count, "0")
}

// readGroup issues one XREADGROUP command with the given starting ID and
// parses the returned entry list via readReply.
func (c *Client) readGroup(ctx context.Context, stream, group, consumer string, count int, id string) ([]Entry, error) {
	args := []string{"XREADGROUP", "GROUP", group, consumer, "COUNT", strconv.Itoa(count), "STREAMS", stream, id}
	return c.readReply(ctx, args)
}

// AutoClaim claims up to count entries that have been pending in consumer
// group group for at least minIdle, starting the scan at start, and transfers
// ownership to consumer. It returns the claimed entries and the next cursor
// ("next-start-id") to pass to a subsequent call. minIdle is sent in
// milliseconds.
func (c *Client) AutoClaim(ctx context.Context, stream, group, consumer string, minIdle time.Duration, start string, count int) ([]Entry, string, error) {
	args := []string{
		"XAUTOCLAIM", stream, group, consumer,
		strconv.FormatInt(minIdle.Milliseconds(), 10),
		start,
		"COUNT", strconv.Itoa(count),
	}
	v, err := c.do(ctx, args)
	if err != nil {
		return nil, "", err
	}
	return parseAutoClaimReply(v)
}

// parseAutoClaimReply decodes the three-element array returned by XAUTOCLAIM:
// [next-start-id, [entry, ...], [deleted-id, ...]]. The deleted-id array is
// validated but its contents are ignored.
func parseAutoClaimReply(v respValue) ([]Entry, string, error) {
	if v.typ == '-' {
		return nil, "", errors.New(v.str)
	}
	if v.typ != '*' || v.null {
		return nil, "", fmt.Errorf("stream: unexpected reply type %q", v.typ)
	}
	if len(v.array) != 3 {
		return nil, "", errors.New("stream: autoclaim reply must have 3 elements")
	}
	next, err := expectBulk(v.array[0])
	if err != nil {
		return nil, "", err
	}
	entriesArr := v.array[1]
	if entriesArr.typ != '*' || entriesArr.null {
		return nil, "", errors.New("stream: autoclaim entries are not an array")
	}
	entries := []Entry{}
	for _, e := range entriesArr.array {
		entry, err := parseEntry(e)
		if err != nil {
			return nil, "", err
		}
		entries = append(entries, entry)
	}
	if deleted := v.array[2]; deleted.typ != '*' || deleted.null {
		return nil, "", errors.New("stream: autoclaim deleted ids are not an array")
	}
	return entries, next, nil
}

// Ack acknowledges one or more entry IDs as processed by consumer group
// group on stream and returns how many entries were actually acknowledged.
func (c *Client) Ack(ctx context.Context, stream, group string, ids ...string) (int, error) {
	args := []string{"XACK", stream, group}
	args = append(args, ids...)
	v, err := c.do(ctx, args)
	if err != nil {
		return 0, err
	}
	return expectInt(v)
}

// readReply issues a command that answers with an array of stream entries
// (XREAD/XREADGROUP) and parses the reply.
func (c *Client) readReply(ctx context.Context, args []string) ([]Entry, error) {
	v, err := c.do(ctx, args)
	if err != nil {
		return nil, err
	}
	return parseStreamReply(v)
}

// do writes one command and reads one reply under the client mutex. It
// honors ctx by refusing to run when already canceled and by unblocking the
// reply read as soon as the context is canceled or its deadline expires.
// If the context aborts a read, the connection is poisoned: a late reply
// may still be in flight, so the connection cannot be reused safely.
func (c *Client) do(ctx context.Context, args []string) (respValue, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return respValue{}, errClientClosed
	}
	if err := ctx.Err(); err != nil {
		return respValue{}, err
	}

	if err := writeCommand(c.w, args); err != nil {
		_ = c.poisonLocked()
		return respValue{}, err
	}
	if err := c.w.Flush(); err != nil {
		_ = c.poisonLocked()
		return respValue{}, err
	}

	// Set the read deadline before starting the watcher. If the watcher fired
	// a cancel (setting the deadline to now) before this point, the clear
	// for a deadline-less context below would overwrite it and the read could
	// block past the cancel.
	if dl, ok := ctx.Deadline(); ok {
		_ = c.conn.SetReadDeadline(dl)
	} else {
		_ = c.conn.SetReadDeadline(time.Time{})
	}

	// Watch the context so a cancel without a deadline also unblocks the
	// read. The stop channel is closed after the read and drained before the
	// deadline is reset, so the goroutine can never touch the connection
	// after do returns.
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-ctx.Done():
			_ = c.conn.SetReadDeadline(time.Now())
		case <-stop:
		}
	}()

	v, err := readReply(c.r)
	close(stop)
	<-done
	_ = c.conn.SetReadDeadline(time.Time{})

	if err != nil {
		// A read error after the command was sent makes the protocol state
		// uncertain: a late reply may still arrive and desync the next call,
		// so the connection is always poisoned.
		_ = c.poisonLocked()
		if cerr := ctx.Err(); cerr != nil {
			return respValue{}, cerr
		}
		return respValue{}, err
	}
	return v, nil
}

// respValue is a decoded RESP2 value. typ is the reply prefix byte
// ('+', '-', ':', '$', '*'); null marks null bulk/array replies.
type respValue struct {
	typ   byte
	str   string
	array []respValue
	null  bool
}

// writeCommand writes args as a RESP2 array of bulk strings.
func writeCommand(w *bufio.Writer, args []string) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	_, err := w.Write(b.Bytes())
	return err
}

// readReply reads and decodes a single RESP2 value.
func readReply(r *bufio.Reader) (respValue, error) {
	line, err := readLine(r)
	if err != nil {
		return respValue{}, err
	}
	if len(line) == 0 {
		return respValue{}, errors.New("stream: empty reply")
	}
	switch line[0] {
	case '+':
		return respValue{typ: '+', str: line[1:]}, nil
	case '-':
		return respValue{typ: '-', str: line[1:]}, nil
	case ':':
		// Store the raw decimal form; expectInt converts it with strconv.Atoi
		// so no narrowing int64->int cast is needed. ParseInt only validates
		// that the reply is a well-formed integer.
		if _, err := strconv.ParseInt(line[1:], 10, 64); err != nil {
			return respValue{}, fmt.Errorf("stream: bad integer reply %q", line[1:])
		}
		return respValue{typ: ':', str: line[1:]}, nil
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return respValue{}, fmt.Errorf("stream: bad bulk length %q", line[1:])
		}
		if n < 0 {
			if n == -1 {
				return respValue{typ: '$', null: true}, nil
			}
			return respValue{}, fmt.Errorf("stream: negative bulk length %d", n)
		}
		if n > maxBulkLen {
			return respValue{}, fmt.Errorf("stream: bulk length %d exceeds maximum %d", n, maxBulkLen)
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return respValue{}, err
		}
		if buf[n] != '\r' || buf[n+1] != '\n' {
			return respValue{}, errors.New("stream: bulk body not terminated by CRLF")
		}
		return respValue{typ: '$', str: string(buf[:n])}, nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return respValue{}, fmt.Errorf("stream: bad array length %q", line[1:])
		}
		if n < 0 {
			if n == -1 {
				return respValue{typ: '*', null: true}, nil
			}
			return respValue{}, fmt.Errorf("stream: negative array length %d", n)
		}
		if n > maxArrayLen {
			return respValue{}, fmt.Errorf("stream: array length %d exceeds maximum %d", n, maxArrayLen)
		}
		arr := make([]respValue, n)
		for i := range arr {
			v, err := readReply(r)
			if err != nil {
				return respValue{}, err
			}
			arr[i] = v
		}
		return respValue{typ: '*', array: arr}, nil
	default:
		return respValue{}, fmt.Errorf("stream: unknown reply type %q", line[0])
	}
}

// readLine reads one RESP2 line terminated by CRLF and strips the CRLF.
func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	if len(line) >= 1 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	if len(line) >= 1 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return line, nil
}

// expectBulk decodes a reply that must be a non-null bulk string. A server
// error reply is surfaced as a Go error carrying the server message.
func expectBulk(v respValue) (string, error) {
	if v.typ == '-' {
		return "", errors.New(v.str)
	}
	if v.typ != '$' || v.null {
		return "", fmt.Errorf("stream: unexpected reply type %q", v.typ)
	}
	return v.str, nil
}

// expectSimple decodes a reply that must be a simple string ("OK").
func expectSimple(v respValue) error {
	if v.typ == '-' {
		return errors.New(v.str)
	}
	if v.typ != '+' {
		return fmt.Errorf("stream: unexpected reply type %q", v.typ)
	}
	return nil
}

// expectInt decodes a reply that must be an integer.
func expectInt(v respValue) (int, error) {
	if v.typ == '-' {
		return 0, errors.New(v.str)
	}
	if v.typ != ':' {
		return 0, fmt.Errorf("stream: unexpected reply type %q", v.typ)
	}
	n, err := strconv.Atoi(v.str)
	if err != nil {
		return 0, fmt.Errorf("stream: integer reply out of range: %s", v.str)
	}
	return n, nil
}

// parseStreamReply decodes the top-level array returned by XREAD and
// XREADGROUP: a list of stream pairs [stream, [entry, ...]].
func parseStreamReply(v respValue) ([]Entry, error) {
	if v.typ == '-' {
		return nil, errors.New(v.str)
	}
	if v.typ != '*' {
		return nil, fmt.Errorf("stream: unexpected reply type %q", v.typ)
	}
	if v.null {
		return []Entry{}, nil
	}

	entries := []Entry{}
	for _, stream := range v.array {
		if stream.typ != '*' || stream.null {
			return nil, errors.New("stream: stream pair is not an array")
		}
		if len(stream.array) != 2 {
			return nil, errors.New("stream: stream pair missing entries")
		}
		name, err := expectBulk(stream.array[0])
		if err != nil {
			return nil, err
		}
		if name == "" {
			return nil, errors.New("stream: empty stream name")
		}
		list := stream.array[1]
		if list.typ != '*' || list.null {
			return nil, errors.New("stream: entry list is not an array")
		}
		for _, e := range list.array {
			entry, err := parseEntry(e)
			if err != nil {
				return nil, err
			}
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// parseEntry decodes one entry: [id, [field, value, ...]].
func parseEntry(e respValue) (Entry, error) {
	if e.typ != '*' || e.null {
		return Entry{}, errors.New("stream: entry is not an array")
	}
	if len(e.array) != 2 {
		return Entry{}, errors.New("stream: malformed entry")
	}
	id, err := expectBulk(e.array[0])
	if err != nil {
		return Entry{}, err
	}
	fields := e.array[1]
	if fields.typ != '*' || fields.null {
		return Entry{}, errors.New("stream: entry fields are not an array")
	}
	if len(fields.array)%2 != 0 {
		return Entry{}, errors.New("stream: odd field/value count")
	}
	m := make(map[string]string, len(fields.array)/2)
	for i := 0; i+1 < len(fields.array); i += 2 {
		k, err := expectBulk(fields.array[i])
		if err != nil {
			return Entry{}, err
		}
		val, err := expectBulk(fields.array[i+1])
		if err != nil {
			return Entry{}, err
		}
		m[k] = val
	}
	return Entry{ID: id, Values: m}, nil
}
