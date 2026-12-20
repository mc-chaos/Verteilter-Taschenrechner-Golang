// Command backend serves the calculator's SOAP backend.
package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	startupTimeout  = 5 * time.Second
	shutdownTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("backend: %v", err)
	}
}

func run() error {
	addr := envOr("BACKEND_ADDR", ":8081")
	redisAddr := envOr("REDIS_ADDR", "localhost:6379")
	streamName := envOr("CALCULATION_STREAM", "calculations")

	shutdownTelemetry, telErr := telemetry.Setup(context.Background(), "calc-backend", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if telErr != nil {
		log.Printf("calc-backend: telemetry setup: %v", telErr)
	} else {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownTelemetry(shutdownCtx); err != nil {
				log.Printf("calc-backend: telemetry shutdown: %v", err)
			}
		}()
	}

	dsn := os.Getenv("PG_DSN")
	if dsn == "" {
		return errors.New("PG_DSN is required")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return err
	}

	conn, err := net.DialTimeout("tcp", redisAddr, startupTimeout)
	if err != nil {
		return err
	}
	streamClient := stream.New(conn)
	defer streamClient.Close()

	handler := backend.New(backend.Deps{
		Store:     calculationStore{store: store.New(db)},
		Publisher: streamPublisher{client: streamClient, stream: streamName},
	})

	log.Printf("backend listening on %s (db: %t, redis: %s, stream: %s)", addr, dsn != "", redisAddr, streamName)
	return serve(addr, handler)
}

// calculationStore adapts the PostgreSQL store to the backend's Store contract.
type calculationStore struct {
	store *store.Postgres
}

func (s calculationStore) Save(ctx context.Context, c backend.Calculation) error {
	return s.store.Save(ctx, store.Calculation{
		ID:        c.ID,
		Operator:  c.Operator,
		Left:      c.Left,
		Right:     c.Right,
		Result:    c.Result,
		Status:    c.Status,
		CreatedAt: c.CreatedAt,
	})
}

// streamPublisher queues a calculation on the Redis calculation stream.
type streamPublisher struct {
	client *stream.Client
	stream string
}

func (p streamPublisher) Publish(ctx context.Context, id string, payload []byte) error {
	_, err := p.client.Add(ctx, p.stream, map[string]string{
		"calculation_id": id,
		"payload":        string(payload),
	})
	return err
}

// serve runs handler on addr until SIGINT or SIGTERM, then shuts it down.
func serve(addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
