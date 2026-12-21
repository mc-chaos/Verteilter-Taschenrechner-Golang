// Command result-worker consumes calculation jobs from a Redis Stream
// consumer group, evaluates them and publishes the results.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

const (
	startupTimeout = 5 * time.Second
	readCount      = 100
	idlePause      = 100 * time.Millisecond
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("result-worker: %v", err)
	}
}

func run() error {
	redisAddr := envOr("REDIS_ADDR", "localhost:6379")
	jobStream := envOr("JOB_STREAM", "calculations")
	resultStream := envOr("RESULT_STREAM", "results")
	group := envOr("CONSUMER_GROUP", "result-workers")
	consumer := envOr("CONSUMER_NAME", "result-worker-1")
	operatorURL := envOr("OPERATOR_URL", "http://localhost:8082")

	dsn := os.Getenv("PG_DSN")
	if dsn == "" {
		return errors.New("PG_DSN is required")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("result-worker: close database: %v", err)
		}
	}()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return err
	}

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

	if err := client.CreateGroup(ctx, jobStream, group, "0"); err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("create group: %w", err)
	}

	publisher := streamPublisher{client: client}
	handler := func(e stream.Entry) error {
		err := worker.ProcessJob(ctx, operator.NewClient(operatorURL, nil), store.New(db), publisher, resultStream, e)
		status := "done"
		if err != nil {
			status = "error"
		}
		telemetry.RecordCalculation(ctx, status)
		return err
	}

	log.Printf("result-worker starting (redis: %s, job stream: %s, result stream: %s, group: %s, consumer: %s, operator: %s)",
		redisAddr, jobStream, resultStream, group, consumer, operatorURL)
	return consumeGroup(ctx, client, jobStream, group, consumer, handler)
}

// streamPublisher adapts the stream client to worker.ResultPublisher.
type streamPublisher struct {
	client *stream.Client
}

func (p streamPublisher) Publish(ctx context.Context, streamName string, values map[string]string) error {
	_, err := p.client.Add(ctx, streamName, values)
	return err
}

// consumeGroup reads entries for consumer of group, hands them to fn and acks
// each one after success. Cancellation returns nil.
func consumeGroup(ctx context.Context, client *stream.Client, streamName, group, consumer string, fn func(stream.Entry) error) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		entries, err := client.ReadGroup(ctx, streamName, group, consumer, readCount)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		if len(entries) == 0 {
			if !sleep(ctx, idlePause) {
				return nil
			}
			continue
		}

		for _, e := range entries {
			if err := fn(e); err != nil {
				return err
			}
			if _, err := client.Ack(ctx, streamName, group, e.ID); err != nil {
				return err
			}
		}
	}
}

// sleep waits for d or ctx cancellation, reporting false when canceled.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
