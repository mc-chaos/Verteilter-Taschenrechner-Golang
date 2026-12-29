// Command result-worker consumes calculation jobs from a Redis Stream in a
// consumer group, evaluates each job over the operator service and publishes
// the result to a second stream. It is documented in docs/architecture.md
// 4.1-4.2 and 5.2.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

// consumeBatch is the number of entries read from the job stream per
// XREADGROUP round.
const consumeBatch = 10

// operatorTimeout bounds a single HTTP call to the operator service.
const operatorTimeout = 30 * time.Second

// config holds the runtime configuration of the result worker, populated from
// environment variables by loadConfig.
type config struct {
	redisAddr     string
	jobStream     string
	resultStream  string
	consumerGroup string
	consumerName  string
	operatorURL   string
	pgDSN         string
}

// loadConfig reads the worker configuration from getenv. It applies the
// documented defaults and returns an error when PG_DSN is missing or when an
// overridden value is invalid.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		redisAddr:     orDefault(getenv("REDIS_ADDR"), "localhost:6379"),
		jobStream:     orDefault(getenv("JOB_STREAM"), "calculations"),
		resultStream:  orDefault(getenv("RESULT_STREAM"), "results"),
		consumerGroup: orDefault(getenv("CONSUMER_GROUP"), "result-workers"),
		consumerName:  orDefault(getenv("CONSUMER_NAME"), "result-worker-1"),
		operatorURL:   orDefault(getenv("OPERATOR_URL"), "http://localhost:8082"),
		pgDSN:         getenv("PG_DSN"),
	}
	if cfg.pgDSN == "" {
		return config{}, errors.New("result-worker: PG_DSN is required")
	}
	if err := validateOperatorURL(cfg.operatorURL); err != nil {
		return config{}, err
	}
	if err := validateRedisAddr(cfg.redisAddr); err != nil {
		return config{}, err
	}
	return cfg, nil
}

// orDefault returns value when it is non-empty, otherwise fallback.
func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// validateOperatorURL rejects URLs whose scheme is not http or https (case
// insensitive) and requires a host.
func validateOperatorURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("result-worker: invalid OPERATOR_URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return errors.New("result-worker: OPERATOR_URL scheme must be http or https")
	}
	if u.Host == "" {
		return errors.New("result-worker: OPERATOR_URL must include a host")
	}
	return nil
}

// validateRedisAddr rejects addresses without a host:port shape.
func validateRedisAddr(addr string) error {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("result-worker: invalid REDIS_ADDR: %w", err)
	}
	return nil
}

// streamPublisher adapts a stream.Client for the worker.ResultPublisher
// interface by mapping the extra entry-ID return value away.
type streamPublisher struct {
	c *stream.Client
}

// Publish adds values as a new entry to streamName.
func (p streamPublisher) Publish(ctx context.Context, streamName string, values map[string]string) error {
	_, err := p.c.Add(ctx, streamName, values)
	return err
}

// jobHandler adapts ProcessJob to the worker.Handler interface for the
// ConsumeLoop.
type jobHandler struct {
	dispatcher   worker.JobDispatcher
	store        worker.ResultStore
	publisher    worker.ResultPublisher
	resultStream string
}

// Handle processes one job stream entry.
func (h jobHandler) Handle(ctx context.Context, entry stream.Entry) error {
	return worker.ProcessJob(ctx, h.dispatcher, h.store, h.publisher, h.resultStream, entry)
}

func main() {
	log.SetPrefix("result-worker: ")
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTelemetry, err := setupTelemetry(ctx, os.Getenv)
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}
	defer func() { _ = shutdownTelemetry(context.Background()) }()

	db, err := sql.Open("pgx", cfg.pgDSN)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("ping database: %v", err)
	}

	conn, err := net.Dial("tcp", cfg.redisAddr)
	if err != nil {
		log.Fatalf("dial redis: %v", err)
	}
	client := stream.New(conn)
	defer func() { _ = client.Close() }()

	if err := client.CreateGroup(ctx, cfg.jobStream, cfg.consumerGroup, "0"); err != nil && !isBusyGroupErr(err) {
		log.Fatalf("create consumer group: %v", err)
	}

	dispatcher := operator.NewClient(cfg.operatorURL, &http.Client{Timeout: operatorTimeout})
	handler := jobHandler{
		dispatcher:   dispatcher,
		store:        store.New(db),
		publisher:    streamPublisher{c: client},
		resultStream: cfg.resultStream,
	}

	log.Printf("consuming %q as %q in group %q", cfg.jobStream, cfg.consumerName, cfg.consumerGroup)
	if err := worker.ConsumeLoop(ctx, client, handler, cfg.jobStream, cfg.consumerGroup, cfg.consumerName, consumeBatch, func(err error) {
		log.Printf("job error: %v", err)
	}); err != nil {
		log.Fatalf("consume: %v", err)
	}
	log.Printf("shutting down")
}

// isBusyGroupErr reports whether err is the Redis BUSYGROUP error returned by
// XGROUP CREATE when the consumer group already exists, which is considered
// an idempotent success.
func isBusyGroupErr(err error) bool {
	return strings.Contains(err.Error(), "BUSYGROUP")
}
