package stream

// Contract tests for the RESP2 Redis Streams client (TASK-34.5, FR-011,
// FR-017, FR-023; SPECS 7.3; ADR-002; TASK-34.6 pending retry, ADR-012).
// The seam is the exported API
// (New/Close/Add/Read/CreateGroup/ReadGroup/ReadGroupPending/AutoClaim/Ack,
// Entry, DefaultReadBlock, ReadBlock) observed against an in-process RESP2
// fake (fake_test.go).
// Command arguments are asserted verbatim; replies are raw RESP2 bytes.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDefaultReadBlockConstant(t *testing.T) {
	if DefaultReadBlock != 5000*time.Millisecond {
		t.Fatalf("DefaultReadBlock = %v, want 5s (FR-017: XREAD BLOCK 5000)", DefaultReadBlock)
	}
}

func TestNewSetsDefaultReadBlock(t *testing.T) {
	c, _ := newFakeRedis(t, nil)
	if c.ReadBlock != DefaultReadBlock {
		t.Fatalf("New client ReadBlock = %v, want DefaultReadBlock (%v)", c.ReadBlock, DefaultReadBlock)
	}
}

// --- Add ---

func TestAddSendsSortedFieldsAndReturnsID(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rBulk("1700000000000-0") })
	id, err := c.Add(context.Background(), "calculations", map[string]string{
		"operator":       "+",
		"calculation_id": "abc-123",
		"left":           "2",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if id != "1700000000000-0" {
		t.Fatalf("Add id = %q, want %q", id, "1700000000000-0")
	}
	wantCommand(t, f, []string{
		"XADD", "calculations", "*",
		"calculation_id", "abc-123", "left", "2", "operator", "+",
	})
}

func TestAddSingleField(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rBulk("1-0") })
	id, err := c.Add(context.Background(), "results", map[string]string{"status": "done"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if id != "1-0" {
		t.Fatalf("Add id = %q, want %q", id, "1-0")
	}
	wantCommand(t, f, []string{"XADD", "results", "*", "status", "done"})
}

func TestAddErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string {
		return rError("ERR wrong number of arguments for 'xadd' command")
	})
	_, err := c.Add(context.Background(), "calculations", map[string]string{"k": "v"})
	if err == nil {
		t.Fatal("Add: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "ERR wrong number of arguments") {
		t.Fatalf("Add error must carry the server message, got: %v", err)
	}
}

func TestAddUnexpectedReplyType(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"integer", rInt(7)},
		{"simple string", rSimple("OK")},
		{"null bulk", rNullBulk},
		{"array", rArray(rBulk("1-0"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				_, err := c.Add(context.Background(), "s", map[string]string{"k": "v"})
				return err
			})
			if err == nil {
				t.Fatalf("Add: want error on unexpected reply %q, got nil", tc.reply)
			}
		})
	}
}

func TestAddMalformedReply(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"bad bulk length", "$abc\r\n"},
		{"negative bulk length", "$-3\r\n"},
		{"bad array length", "*abc\r\n"},
		{"bad integer", ":xyz\r\n"},
		{"unknown type", "^bogus\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				_, err := c.Add(context.Background(), "s", map[string]string{"k": "v"})
				return err
			})
			if err == nil {
				t.Fatalf("Add: want error on malformed reply %q, got nil", tc.reply)
			}
		})
	}
}

func TestAddTruncatedReply(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"short bulk body", "$5\r\nab"},
		{"missing array element", "*2\r\n$1\r\na\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTruncatingFake(t, tc.raw)
			err := callWithTimeout(t, func() error {
				_, err := c.Add(context.Background(), "s", map[string]string{"k": "v"})
				return err
			})
			if err == nil {
				t.Fatalf("Add: want error on truncated reply %q, got nil", tc.raw)
			}
		})
	}
}

// --- Read ---

func TestReadDefaultBlockCommandAndNullReply(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rNullArray })
	entries, err := c.Read(context.Background(), "results", "$", 10)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if entries == nil {
		t.Fatal("Read: null reply must yield a non-nil empty slice")
	}
	if len(entries) != 0 {
		t.Fatalf("Read: null reply yielded %d entries, want 0", len(entries))
	}
	wantCommand(t, f, []string{"XREAD", "COUNT", "10", "BLOCK", "5000", "STREAMS", "results", "$"})
}

func TestReadZeroReadBlockOmitsBlock(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rNullArray })
	c.ReadBlock = 0
	entries, err := c.Read(context.Background(), "results", "0-0", 3)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Fatalf("Read: want non-nil empty slice, got %#v", entries)
	}
	wantCommand(t, f, []string{"XREAD", "COUNT", "3", "STREAMS", "results", "0-0"})
}

func TestReadCustomReadBlock(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rNullArray })
	c.ReadBlock = 1500 * time.Millisecond
	if _, err := c.Read(context.Background(), "results", "$", 1); err != nil {
		t.Fatalf("Read: %v", err)
	}
	wantCommand(t, f, []string{"XREAD", "COUNT", "1", "BLOCK", "1500", "STREAMS", "results", "$"})
}

func TestReadEmptyArrayReply(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return "*0\r\n" })
	entries, err := c.Read(context.Background(), "results", "$", 10)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if entries == nil {
		t.Fatal("Read: empty array reply must yield a non-nil empty slice")
	}
	if len(entries) != 0 {
		t.Fatalf("Read: got %d entries, want 0", len(entries))
	}
}

func TestReadParsesEntries(t *testing.T) {
	reply := streamReply("results",
		entryReply("1700000000000-0", "status", "done", "result", "42"),
		entryReply("1700000000001-0", "status", "error"),
	)
	c, f := newFakeRedis(t, func([]string) string { return reply })
	entries, err := c.Read(context.Background(), "results", "1700000000000-0", 10)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := []Entry{
		{ID: "1700000000000-0", Values: map[string]string{"status": "done", "result": "42"}},
		{ID: "1700000000001-0", Values: map[string]string{"status": "error"}},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("Read entries = %#v, want %#v", entries, want)
	}
	wantCommand(t, f, []string{
		"XREAD", "COUNT", "10", "BLOCK", "5000", "STREAMS", "results", "1700000000000-0",
	})
}

func TestReadErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return rError("ERR syntax error") })
	_, err := c.Read(context.Background(), "results", "$", 10)
	if err == nil {
		t.Fatal("Read: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "ERR syntax error") {
		t.Fatalf("Read error must carry the server message, got: %v", err)
	}
}

func TestReadMalformedReply(t *testing.T) {
	oddFields := rArray(rArray(rBulk("results"), rArray(
		rArray(rBulk("1-0"), rArray(rBulk("onlykey"))),
	)))
	cases := []struct {
		name string
		raw  string
	}{
		{"bad array length", "*abc\r\n"},
		{"stream pair missing entries", "*1\r\n*2\r\n$7\r\nresults\r\n"},
		{"stream pair not an array", "*1\r\n$7\r\nresults\r\n"},
		{"odd field/value count", oddFields},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTruncatingFake(t, tc.raw)
			err := callWithTimeout(t, func() error {
				_, err := c.Read(context.Background(), "results", "$", 10)
				return err
			})
			if err == nil {
				t.Fatalf("Read: want error on malformed reply %q, got nil", tc.raw)
			}
		})
	}
}

// --- CreateGroup ---

func TestCreateGroupOK(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rSimple("OK") })
	if err := c.CreateGroup(context.Background(), "calculations", "result-workers", "0"); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	wantCommand(t, f, []string{"XGROUP", "CREATE", "calculations", "result-workers", "0", "MKSTREAM"})
}

func TestCreateGroupErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string {
		return rError("BUSYGROUP Consumer Group name already exists")
	})
	err := c.CreateGroup(context.Background(), "calculations", "result-workers", "0")
	if err == nil {
		t.Fatal("CreateGroup: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "BUSYGROUP") {
		t.Fatalf("CreateGroup error must carry the server message, got: %v", err)
	}
}

func TestCreateGroupUnexpectedReplyType(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"integer", rInt(1)},
		{"bulk", rBulk("OK")},
		{"null array", rNullArray},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				return c.CreateGroup(context.Background(), "s", "g", "0")
			})
			if err == nil {
				t.Fatalf("CreateGroup: want error on unexpected reply %q, got nil", tc.reply)
			}
		})
	}
}

// --- ReadGroup ---

func TestReadGroupCommandAndEntries(t *testing.T) {
	reply := streamReply("calculations",
		entryReply("5-0", "calculation_id", "abc", "left", "2", "right", "3", "operator", "+"),
	)
	c, f := newFakeRedis(t, func([]string) string { return reply })
	entries, err := c.ReadGroup(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err != nil {
		t.Fatalf("ReadGroup: %v", err)
	}
	want := []Entry{
		{ID: "5-0", Values: map[string]string{
			"calculation_id": "abc", "left": "2", "right": "3", "operator": "+",
		}},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("ReadGroup entries = %#v, want %#v", entries, want)
	}
	wantCommand(t, f, []string{
		"XREADGROUP", "GROUP", "result-workers", "worker-1", "COUNT", "5", "STREAMS", "calculations", ">",
	})
}

func TestReadGroupNullReply(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return rNullArray })
	entries, err := c.ReadGroup(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err != nil {
		t.Fatalf("ReadGroup: %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Fatalf("ReadGroup: want non-nil empty slice on null reply, got %#v", entries)
	}
}

func TestReadGroupErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string {
		return rError("NOGROUP No such consumer group 'result-workers'")
	})
	_, err := c.ReadGroup(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err == nil {
		t.Fatal("ReadGroup: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "NOGROUP") {
		t.Fatalf("ReadGroup error must carry the server message, got: %v", err)
	}
}

// --- ReadGroupPending ---

func TestReadGroupPendingCommandAndEntries(t *testing.T) {
	reply := streamReply("calculations",
		entryReply("5-0", "calculation_id", "abc", "payload", `{"operator":"+","left":"2","right":"3"}`),
	)
	c, f := newFakeRedis(t, func([]string) string { return reply })
	entries, err := c.ReadGroupPending(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err != nil {
		t.Fatalf("ReadGroupPending: %v", err)
	}
	want := []Entry{
		{ID: "5-0", Values: map[string]string{
			"calculation_id": "abc", "payload": `{"operator":"+","left":"2","right":"3"}`,
		}},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("ReadGroupPending entries = %#v, want %#v", entries, want)
	}
	wantCommand(t, f, []string{
		"XREADGROUP", "GROUP", "result-workers", "worker-1", "COUNT", "5", "STREAMS", "calculations", "0",
	})
}

func TestReadGroupPendingNullReply(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return rNullArray })
	entries, err := c.ReadGroupPending(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err != nil {
		t.Fatalf("ReadGroupPending: %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Fatalf("ReadGroupPending: want non-nil empty slice on null reply, got %#v", entries)
	}
}

func TestReadGroupPendingErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string {
		return rError("NOGROUP No such consumer group 'result-workers'")
	})
	_, err := c.ReadGroupPending(context.Background(), "calculations", "result-workers", "worker-1", 5)
	if err == nil {
		t.Fatal("ReadGroupPending: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "NOGROUP") {
		t.Fatalf("ReadGroupPending error must carry the server message, got: %v", err)
	}
}

func TestReadGroupPendingMalformedReply(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"stream pair missing entries", rArray(rArray(rBulk("calculations")))},
		{"entry missing fields", rArray(rArray(rBulk("calculations"), rArray(rArray(rBulk("5-0")))))},
		{"odd field/value count", streamReply("calculations", rArray(rBulk("5-0"), rArray(rBulk("calculation_id"))))},
		{"unexpected simple string", rSimple("OK")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				_, err := c.ReadGroupPending(context.Background(), "calculations", "result-workers", "worker-1", 5)
				return err
			})
			if err == nil {
				t.Fatalf("ReadGroupPending: want error on malformed reply %q, got nil", tc.reply)
			}
		})
	}
}

// --- AutoClaim ---

func TestAutoClaimCommandAndEntries(t *testing.T) {
	entriesArr := rArray(entryReply("5-0", "calculation_id", "abc", "payload", `{"operator":"+","left":"2","right":"3"}`))
	deletedArr := rArray(rBulk("4-0"))
	reply := rArray(rBulk("7-0"), entriesArr, deletedArr)
	c, f := newFakeRedis(t, func([]string) string { return reply })
	entries, next, err := c.AutoClaim(context.Background(), "calculations", "result-workers", "worker-1", 30*time.Second, "0-0", 5)
	if err != nil {
		t.Fatalf("AutoClaim: %v", err)
	}
	if next != "7-0" {
		t.Fatalf("AutoClaim next = %q, want 7-0", next)
	}
	want := []Entry{
		{ID: "5-0", Values: map[string]string{
			"calculation_id": "abc", "payload": `{"operator":"+","left":"2","right":"3"}`,
		}},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("AutoClaim entries = %#v, want %#v (deleted ids ignored)", entries, want)
	}
	wantCommand(t, f, []string{
		"XAUTOCLAIM", "calculations", "result-workers", "worker-1", "30000", "0-0", "COUNT", "5",
	})
}

func TestAutoClaimMinIdleIsMilliseconds(t *testing.T) {
	reply := rArray(rBulk("0-0"), rArray(), rArray())
	c, f := newFakeRedis(t, func([]string) string { return reply })
	_, _, err := c.AutoClaim(context.Background(), "calculations", "result-workers", "worker-1", 1500*time.Millisecond, "0-0", 5)
	if err != nil {
		t.Fatalf("AutoClaim: %v", err)
	}
	wantCommand(t, f, []string{
		"XAUTOCLAIM", "calculations", "result-workers", "worker-1", "1500", "0-0", "COUNT", "5",
	})
}

func TestAutoClaimEmptyEntries(t *testing.T) {
	reply := rArray(rBulk("0-0"), rArray(), rArray())
	c, _ := newFakeRedis(t, func([]string) string { return reply })
	entries, next, err := c.AutoClaim(context.Background(), "calculations", "result-workers", "worker-1", 30*time.Second, "0-0", 5)
	if err != nil {
		t.Fatalf("AutoClaim: %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Fatalf("AutoClaim: want non-nil empty slice on empty entries, got %#v", entries)
	}
	if next != "0-0" {
		t.Fatalf("AutoClaim next = %q, want 0-0", next)
	}
}

func TestAutoClaimErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string {
		return rError("NOGROUP No such consumer group 'result-workers'")
	})
	_, _, err := c.AutoClaim(context.Background(), "calculations", "result-workers", "worker-1", 30*time.Second, "0-0", 5)
	if err == nil {
		t.Fatal("AutoClaim: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "NOGROUP") {
		t.Fatalf("AutoClaim error must carry the server message, got: %v", err)
	}
}

func TestAutoClaimMalformedReply(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"two-element array", rArray(rBulk("0-0"), rArray())},
		{"next not a bulk string", rArray(rInt(0), rArray(), rArray())},
		{"entries not an array", rArray(rBulk("0-0"), rSimple("OK"), rArray())},
		{"entry with odd field count", rArray(rBulk("0-0"), rArray(rArray(rBulk("5-0"), rArray(rBulk("k")))), rArray())},
		{"deleted not an array", rArray(rBulk("0-0"), rArray(), rSimple("OK"))},
		{"unexpected simple string", rSimple("OK")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				_, _, err := c.AutoClaim(context.Background(), "calculations", "result-workers", "worker-1", 30*time.Second, "0-0", 5)
				return err
			})
			if err == nil {
				t.Fatalf("AutoClaim: want error on malformed reply %q, got nil", tc.reply)
			}
		})
	}
}

func TestAutoClaimCanceledContext(t *testing.T) {
	c, _ := newFakeRedis(t, nil) // server never answers
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := callWithTimeout(t, func() error {
		_, _, err := c.AutoClaim(ctx, "calculations", "result-workers", "worker-1", 30*time.Second, "0-0", 5)
		return err
	})
	if err == nil {
		t.Fatal("AutoClaim with canceled context: want error, got nil")
	}
}

// --- Ack ---

func TestAckMultipleIDs(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rInt(2) })
	n, err := c.Ack(context.Background(), "calculations", "result-workers", "1-0", "2-0")
	if err != nil {
		t.Fatalf("Ack: %v", err)
	}
	if n != 2 {
		t.Fatalf("Ack = %d, want 2", n)
	}
	wantCommand(t, f, []string{"XACK", "calculations", "result-workers", "1-0", "2-0"})
}

func TestAckSingleID(t *testing.T) {
	c, f := newFakeRedis(t, func([]string) string { return rInt(1) })
	n, err := c.Ack(context.Background(), "calculations", "result-workers", "1-0")
	if err != nil {
		t.Fatalf("Ack: %v", err)
	}
	if n != 1 {
		t.Fatalf("Ack = %d, want 1", n)
	}
	wantCommand(t, f, []string{"XACK", "calculations", "result-workers", "1-0"})
}

func TestAckErrorResponse(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return rError("ERR Invalid stream ID specified") })
	_, err := c.Ack(context.Background(), "calculations", "result-workers", "bogus")
	if err == nil {
		t.Fatal("Ack: want error on RESP error reply, got nil")
	}
	if !strings.Contains(err.Error(), "ERR Invalid stream ID specified") {
		t.Fatalf("Ack error must carry the server message, got: %v", err)
	}
}

func TestAckUnexpectedReplyType(t *testing.T) {
	cases := []struct {
		name  string
		reply string
	}{
		{"simple string", rSimple("OK")},
		{"bulk", rBulk("2")},
		{"null array", rNullArray},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, func([]string) string { return tc.reply })
			err := callWithTimeout(t, func() error {
				_, err := c.Ack(context.Background(), "s", "g", "1-0")
				return err
			})
			if err == nil {
				t.Fatalf("Ack: want error on unexpected reply %q, got nil", tc.reply)
			}
		})
	}
}

// --- Overflow safety (CodeQL: unchecked int64->int conversion) ---

// TestAckIntegerReplyAtInt64Boundary pins the conversion safety of integer
// replies. On platforms where int is narrower than int64 the value below
// cannot be represented: the client must return an error, never a wrapped
// (negative) count and never a panic. Where int is 64 bits wide, either an
// error or the exact value is acceptable.
func TestAckIntegerReplyAtInt64Boundary(t *testing.T) {
	t.Run("max int64", func(t *testing.T) {
		c, _ := newFakeRedis(t, func([]string) string { return ":9223372036854775807\r\n" })
		var n int
		err := callNoPanic(t, func() error {
			var err error
			n, err = c.Ack(context.Background(), "s", "g", "1-0")
			return err
		})
		if err != nil {
			return // rejecting an unrepresentable count is acceptable
		}
		if int64(n) != math.MaxInt64 {
			t.Fatalf("Ack count wrapped: got %d, want an error or exactly %d", n, int64(math.MaxInt64))
		}
	})
	t.Run("beyond int64", func(t *testing.T) {
		c, _ := newFakeRedis(t, func([]string) string { return ":9223372036854775808\r\n" })
		err := callNoPanic(t, func() error {
			_, err := c.Ack(context.Background(), "s", "g", "1-0")
			return err
		})
		if err == nil {
			t.Fatal("Ack: want error for integer reply beyond int64, got nil")
		}
	})
}

// TestAckOverflowingArrayLength requires an error, not an allocation panic,
// for an array length that no real reply can have.
func TestAckOverflowingArrayLength(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return "*9223372036854775807\r\n" })
	err := callNoPanic(t, func() error {
		_, err := c.Ack(context.Background(), "s", "g", "1-0")
		return err
	})
	if err == nil {
		t.Fatal("Ack: want error for overflowing array length, got nil")
	}
}

// TestAckOverflowingBulkLength requires an error, not an allocation panic,
// for a bulk length whose body can never arrive.
func TestAckOverflowingBulkLength(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return "$9223372036854775807\r\n" })
	err := callNoPanic(t, func() error {
		_, err := c.Ack(context.Background(), "s", "g", "1-0")
		return err
	})
	if err == nil {
		t.Fatal("Ack: want error for overflowing bulk length, got nil")
	}
}

// --- Aborted blocking read (F1: connection desync) ---

// TestAbortedBlockingReadPoisonsConnection requires that a Read aborted by
// its context leaves the connection closed/poisoned: the next call must fail
// fast instead of reading the late XREAD reply (desync) or hanging. The fake
// confirms receipt of the XREAD command before the cancel, so the ordering
// is deterministic, and it must observe the connection close.
//
// The abort uses explicit cancel, not deadline expiry: cancel sets ctx.Err()
// before Done() closes, so the client's poison decision is deterministic.
// Deadline expiry races the pipe read timer against the context timer inside
// the client (finding F5, reported to the orchestrator): the raw timeout can
// win with ctx.Err() still nil, skipping the poison. Until F5 is fixed a
// deadline-based poison test would be flaky; deadline abort itself stays
// covered by TestContextDeadlineAbortsBlockingRead.
func TestAbortedBlockingReadPoisonsConnection(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	cmdSeen := make(chan []string, 1)
	release := make(chan struct{})
	serverErr := make(chan error, 1)
	go func() {
		r := bufio.NewReader(serverConn)
		cmd, err := readCommand(r)
		if err != nil {
			serverErr <- err
			return
		}
		cmdSeen <- cmd
		<-release // deliberately hold the XREAD reply past the abort
		if _, err := io.WriteString(serverConn, rNullArray); err != nil {
			serverErr <- err // late reply undeliverable: client closed the conn
			return
		}
		_, err = readCommand(r)
		serverErr <- err // expect EOF/closed error, never a clean next command
	}()
	c := New(clientConn)
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = c.Close()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	readErr := make(chan error, 1)
	go func() {
		_, err := c.Read(ctx, "results", "$", 10)
		readErr <- err
	}()
	select {
	case cmd := <-cmdSeen:
		if cmd[0] != "XREAD" {
			t.Fatalf("fake server saw %q, want XREAD", cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake server never received the XREAD command")
	}
	// Let the client settle into the blocking read, past the watcher spawn
	// window, so the cancel hits a blocked read deterministically.
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-readErr:
		if err == nil {
			t.Fatal("Read: want error when the context is canceled during a blocking read")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not abort the blocking read within 10s")
	}
	close(release) // the server now sends the late XREAD reply

	err := callWithGuard(t, 10*time.Second, func() error {
		_, err := c.Add(context.Background(), "results", map[string]string{"k": "v"})
		return err
	})
	if err == nil {
		t.Fatal("Add after aborted blocking read: want error (poisoned conn), got nil")
	}
	select {
	case serr := <-serverErr:
		if serr == nil {
			t.Fatal("fake server: want EOF/error after the abort, got a clean next command")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake server did not observe the connection close within 5s")
	}
}

// TestCancelWithoutDeadlineAbortsBlockingRead is the regression guard for F4
// (watcher spawned before the read deadline is set): a cancel without a
// deadline must abort a blocking read with context.Canceled and poison the
// connection.
//
// Finding: the F4 defect itself is a spawn-window race — the watcher must
// fire between its goroutine start and the main goroutine's deadline clear,
// a microsecond window that cannot be forced deterministically from the
// public seam (no hook exists between those two statements, and GOMAXPROCS=1
// hides the race entirely). A test aiming at that window would be flaky, so
// this guard instead cancels while the read is provably blocked (200ms after
// the fake confirmed the command). It is green on 7a51434 and must stay
// green after the ordering fix; it fails if cancel-without-deadline ever
// stops aborting, returns the wrong error, or leaves the conn reusable.
func TestCancelWithoutDeadlineAbortsBlockingRead(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	cmdSeen := make(chan []string, 1)
	release := make(chan struct{})
	serverErr := make(chan error, 1)
	go func() {
		r := bufio.NewReader(serverConn)
		cmd, err := readCommand(r)
		if err != nil {
			serverErr <- err
			return
		}
		cmdSeen <- cmd
		<-release // hold the reply until after the cancel
		if _, err := io.WriteString(serverConn, rNullArray); err != nil {
			serverErr <- err // late reply undeliverable: conn must be poisoned
			return
		}
		_, err = readCommand(r)
		serverErr <- err // expect EOF/closed error, never a clean next command
	}()
	c := New(clientConn)
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = c.Close()
	})

	ctx, cancel := context.WithCancel(context.Background()) // no deadline
	defer cancel()
	type readResult struct {
		entries []Entry
		err     error
	}
	ch := make(chan readResult, 1)
	go func() {
		e, err := c.Read(ctx, "results", "$", 10)
		ch <- readResult{e, err}
	}()
	select {
	case cmd := <-cmdSeen:
		if cmd[0] != "XREAD" {
			t.Fatalf("fake server saw %q, want XREAD", cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake server never received the XREAD command")
	}
	// Let the client settle into the blocking read, past the watcher spawn
	// window, so the cancel hits a blocked read deterministically.
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case r := <-ch:
		if !errors.Is(r.err, context.Canceled) {
			t.Fatalf("Read err = %v, want context.Canceled", r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel without deadline did not abort the blocking read within 10s")
	}
	close(release)
	select {
	case serr := <-serverErr:
		if serr == nil {
			t.Fatal("fake server: want EOF/error after cancel, got a clean next command")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake server did not observe the connection close within 5s")
	}
	err := callWithGuard(t, 10*time.Second, func() error {
		_, err := c.Add(context.Background(), "results", map[string]string{"k": "v"})
		return err
	})
	if err == nil {
		t.Fatal("Add after canceled blocking read: want error (poisoned conn), got nil")
	}
}

// TestReadTimeoutBeforeContextExpiryPoisonsConn is the deterministic F5
// regression test: a read that fails with a timeout while the context is
// still valid (the pipe read timer can beat the context timer at the same
// deadline) must poison the connection — a late reply may still arrive, so
// reuse would desync. The scripted conn forces exactly that interleaving:
// first Read times out, ctx has 5s left, a stale reply is queued behind it.
// The second call must fail immediately, never read the stale reply.
func TestReadTimeoutBeforeContextExpiryPoisonsConn(t *testing.T) {
	conn := &timeoutOnceConn{}
	conn.replies.WriteString(rBulk("stale-1")) // reply to call 1, arrives late
	c := New(conn)
	t.Cleanup(func() { _ = c.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := c.Add(ctx, "results", map[string]string{"k": "v"})
	if err == nil {
		t.Fatal("first Add: want the injected read timeout error, got nil")
	}
	// ctx is still valid here; the client must nonetheless treat the
	// connection as poisoned after a read timeout.
	var id2 string
	err = callWithTimeout(t, func() error {
		var err error
		id2, err = c.Add(ctx, "results", map[string]string{"k": "v2"})
		return err
	})
	if err == nil {
		t.Fatalf("second Add after read timeout: want error (poisoned conn), got stale reply %q", id2)
	}
}

// --- Oversized but in-range RESP lengths (F2: unbounded allocation) ---

// TestAckOversizedBulkLength sends only the header line of a bulk reply one
// byte beyond Redis proto-max-bulk-len (512 MiB). The client must reject the
// length before allocating or reading the payload. The old implementation
// allocates ~512 MiB and then blocks on a body that never arrives; the
// timeout guard turns that hang into a failure.
func TestAckOversizedBulkLength(t *testing.T) {
	c, _ := newFakeRedis(t, func([]string) string { return "$536870913\r\n" })
	err := callWithTimeout(t, func() error {
		_, err := c.Ack(context.Background(), "s", "g", "1-0")
		return err
	})
	if err == nil {
		t.Fatal("Ack: want error for bulk length beyond proto-max-bulk-len, got nil")
	}
}

// TestAckOversizedArrayLength sends only the header line of an array reply
// with 1<<30+1 elements — far beyond any legitimate need, but inside int
// range. The client must reject the length without allocating the element
// slice. The old implementation attempts a ~64 GiB allocation: depending on
// the host it either crashes the process (fatal OOM, not recoverable) or
// hangs waiting for elements. The scenario therefore runs in a child process
// so neither outcome can take down the test binary.
func TestAckOversizedArrayLength(t *testing.T) {
	const childEnv = "STREAM_TEST_OVERSIZED_ARRAY_CHILD"
	if os.Getenv(childEnv) == "1" {
		c, _ := newFakeRedis(t, func([]string) string { return "*1073741825\r\n" })
		err := callWithTimeout(t, func() error {
			_, err := c.Ack(context.Background(), "s", "g", "1-0")
			return err
		})
		if err == nil {
			t.Fatal("Ack: want error for oversized array length, got nil")
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAckOversizedArrayLength$")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatal("Ack with oversized array length hung (child killed after 10s)")
	}
	if err != nil {
		t.Fatalf("Ack with oversized array length: child failed instead of returning an error: %v\n%s",
			err, firstLines(stderr.String(), 3))
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// --- Close ---

func TestCloseClosesConnectionAndRejectsFurtherCalls(t *testing.T) {
	c, f := newFakeRedis(t, nil)
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-f.done: // server observed EOF on the underlying connection
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not close the underlying connection")
	}
	err := callWithTimeout(t, func() error {
		_, err := c.Add(context.Background(), "s", map[string]string{"k": "v"})
		return err
	})
	if err == nil {
		t.Fatal("Add after Close: want error, got nil")
	}
}

// --- Context handling ---

func TestCanceledContextBeforeCall(t *testing.T) {
	calls := []struct {
		name string
		fn   func(c *Client, ctx context.Context) error
	}{
		{"Add", func(c *Client, ctx context.Context) error {
			_, err := c.Add(ctx, "s", map[string]string{"k": "v"})
			return err
		}},
		{"Read", func(c *Client, ctx context.Context) error {
			_, err := c.Read(ctx, "s", "$", 10)
			return err
		}},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFakeRedis(t, nil) // server never answers
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			err := callWithTimeout(t, func() error { return tc.fn(c, ctx) })
			if err == nil {
				t.Fatalf("%s with canceled context: want error, got nil", tc.name)
			}
		})
	}
}

func TestContextDeadlineAbortsBlockingRead(t *testing.T) {
	c, f := newFakeRedis(t, nil) // server reads the command but never answers
	// Deadline starts inside the call goroutine so load cannot consume it
	// before the command is sent (same decoupling as the poison test).
	err := callWithGuard(t, 10*time.Second, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		_, err := c.Read(ctx, "results", "$", 10)
		return err
	})
	if err == nil {
		t.Fatal("Read: want error when context deadline expires during blocking read, got nil")
	}
	cmd := nextCommand(t, f)
	if cmd[0] != "XREAD" {
		t.Fatalf("want XREAD, got %q", cmd)
	}
	foundBlock := false
	for i, arg := range cmd {
		if arg == "BLOCK" && i+1 < len(cmd) && cmd[i+1] == "5000" {
			foundBlock = true
		}
	}
	if !foundBlock {
		t.Fatalf("blocking read must send BLOCK 5000, got %q", cmd)
	}
}

func TestDeadlineIsResetAfterCall(t *testing.T) {
	var mu sync.Mutex
	delayed := false
	c, _ := newFakeRedis(t, func([]string) string {
		mu.Lock()
		d := delayed
		mu.Unlock()
		if d {
			time.Sleep(400 * time.Millisecond)
		}
		return rBulk("1-0")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	_, err := c.Add(ctx, "s", map[string]string{"k": "v"})
	cancel()
	if err != nil {
		t.Fatalf("first Add: %v", err)
	}
	mu.Lock()
	delayed = true
	mu.Unlock()
	// The second reply takes longer than the first call's deadline. If the
	// connection deadline from the first call leaked, this read fails.
	id, err := c.Add(context.Background(), "s", map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("second Add: deadline leaked across calls: %v", err)
	}
	if id != "1-0" {
		t.Fatalf("second Add id = %q, want %q", id, "1-0")
	}
}

// --- Connection reuse and concurrency ---

func TestSequentialOperationsShareConnection(t *testing.T) {
	c, f := newFakeRedis(t, func(cmd []string) string {
		switch cmd[0] {
		case "XADD":
			return rBulk("9-0")
		case "XGROUP":
			return rSimple("OK")
		case "XREAD":
			return streamReply("results", entryReply("9-0", "status", "done"))
		case "XACK":
			return rInt(1)
		default:
			return rError("ERR unexpected command")
		}
	})
	ctx := context.Background()
	id, err := c.Add(ctx, "calculations", map[string]string{"k": "v"})
	if err != nil || id != "9-0" {
		t.Fatalf("Add #1 = (%q, %v), want (\"9-0\", nil)", id, err)
	}
	if err := c.CreateGroup(ctx, "calculations", "g", "0"); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	entries, err := c.Read(ctx, "results", "$", 10)
	if err != nil || len(entries) != 1 || entries[0].ID != "9-0" {
		t.Fatalf("Read = (%#v, %v), want one entry 9-0", entries, err)
	}
	n, err := c.Ack(ctx, "calculations", "g", "9-0")
	if err != nil || n != 1 {
		t.Fatalf("Ack = (%d, %v), want (1, nil)", n, err)
	}
	id, err = c.Add(ctx, "calculations", map[string]string{"k": "v2"})
	if err != nil || id != "9-0" {
		t.Fatalf("Add #2 = (%q, %v), want (\"9-0\", nil)", id, err)
	}
	for _, want := range [][]string{
		{"XADD", "calculations", "*", "k", "v"},
		{"XGROUP", "CREATE", "calculations", "g", "0", "MKSTREAM"},
		{"XREAD", "COUNT", "10", "BLOCK", "5000", "STREAMS", "results", "$"},
		{"XACK", "calculations", "g", "9-0"},
		{"XADD", "calculations", "*", "k", "v2"},
	} {
		wantCommand(t, f, want)
	}
}

func TestConcurrentAddsAreSerialized(t *testing.T) {
	c, _ := newFakeRedis(t, func(cmd []string) string {
		if cmd[0] != "XADD" {
			return rError("ERR want XADD")
		}
		for i := 3; i+1 < len(cmd); i += 2 {
			if cmd[i] == "worker" {
				return rBulk("id-" + cmd[i+1])
			}
		}
		return rError("ERR missing worker field")
	})
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				v := fmt.Sprintf("w%d-%d", w, i)
				id, err := c.Add(context.Background(), "jobs", map[string]string{"worker": v})
				if err != nil {
					t.Errorf("worker %d iter %d: Add: %v", w, i, err)
					return
				}
				if id != "id-"+v {
					t.Errorf("worker %d iter %d: id = %q, want %q (replies crossed)", w, i, id, "id-"+v)
					return
				}
			}
		}(w)
	}
	wg.Wait()
}
