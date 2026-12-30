// Command history-worker prunes retained calculation history on a fixed
// interval, keeping the newest HISTORY_KEEP rows per owner. It is documented
// in docs/architecture.md 4.1 and 4.3.
package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/worker"
)

// config holds the runtime configuration of the history worker, populated
// from environment variables by loadConfig.
type config struct {
	pgDSN    string
	keep     int
	interval time.Duration
}

// loadConfig reads the worker configuration from getenv. PG_DSN is required;
// HISTORY_KEEP defaults to 10 and HISTORY_INTERVAL to 1m, and both must be
// positive when overridden.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{pgDSN: getenv("PG_DSN")}
	if cfg.pgDSN == "" {
		return config{}, errors.New("history-worker: PG_DSN is required")
	}

	cfg.keep = 10
	if raw := getenv("HISTORY_KEEP"); raw != "" {
		keep, err := strconv.Atoi(raw)
		if err != nil || keep <= 0 {
			return config{}, errors.New("history-worker: HISTORY_KEEP must be a positive integer")
		}
		cfg.keep = keep
	}

	cfg.interval = time.Minute
	if raw := getenv("HISTORY_INTERVAL"); raw != "" {
		interval, err := time.ParseDuration(raw)
		if err != nil || interval <= 0 {
			return config{}, errors.New("history-worker: HISTORY_INTERVAL must be a positive duration")
		}
		cfg.interval = interval
	}

	return cfg, nil
}

func main() {
	log.SetPrefix("history-worker: ")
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

	log.Printf("pruning every %s, keeping %d rows per owner", cfg.interval, cfg.keep)
	if err := worker.RetentionLoop(ctx, store.New(db), cfg.keep, cfg.interval, func(err error) {
		log.Printf("prune: %v", err)
	}); err != nil {
		log.Fatalf("retention: %v", err)
	}
	log.Printf("shutting down")
}
