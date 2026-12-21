// Command result-worker consumes calculation stream entries.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

const (
	startupTimeout = 5 * time.Second
	maxFieldLen    = 120
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("result-worker: %v", err)
	}
}

func run() error {
	redisAddr := envOr("REDIS_ADDR", "localhost:6379")
	streamName := envOr("CALCULATION_STREAM", "calculations")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := net.DialTimeout("tcp", redisAddr, startupTimeout)
	if err != nil {
		return err
	}
	client := stream.New(conn)
	defer func() {
		if err := client.Close(); err != nil {
			log.Printf("result-worker: close stream client: %v", err)
		}
	}()

	log.Printf("result-worker starting (redis: %s, stream: %s)", redisAddr, streamName)
	return worker.ConsumeLoop(ctx, client, streamName, handleEntry)
}

// handleEntry logs one stream entry with short fields.
func handleEntry(e stream.Entry) error {
	fields := make([]string, 0, len(e.Values))
	for k, v := range e.Values {
		if k == "calculation_id" {
			continue
		}
		fields = append(fields, fmt.Sprintf("%s=%q", k, truncate(v, maxFieldLen)))
	}
	sort.Strings(fields)

	// TODO: async compute split is a later milestone step
	log.Printf("result-worker: entry id=%s calculation_id=%s fields={%s}",
		e.ID, e.Values["calculation_id"], strings.Join(fields, " "))
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
