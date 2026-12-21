// Command frontend serves the calculator's browser-facing REST API.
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

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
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
		log.Fatalf("frontend: %v", err)
	}
}

func run() error {
	addr := envOr("FRONTEND_ADDR", ":8080")
	backendURL := envOr("BACKEND_URL", "http://localhost:8081/ws/calculator")
	redisAddr := envOr("REDIS_ADDR", "localhost:6379")
	streamName := envOr("CALCULATION_STREAM", "calculations")
	resultStream := envOr("FRONTEND_RESULT_STREAM", envOr("RESULT_STREAM", "results"))

	shutdownTelemetry, telErr := telemetry.Setup(context.Background(), "calc-frontend", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if telErr != nil {
		log.Printf("calc-frontend: telemetry setup: %v", telErr)
	} else {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownTelemetry(shutdownCtx); err != nil {
				log.Printf("calc-frontend: telemetry shutdown: %v", err)
			}
		}()
	}

	shutdownMetrics, _, metricsErr := telemetry.SetupMetrics(context.Background(), "calc-frontend", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if metricsErr != nil {
		log.Printf("calc-frontend: metrics setup: %v", metricsErr)
	} else {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownMetrics(shutdownCtx); err != nil {
				log.Printf("calc-frontend: metrics shutdown: %v", err)
			}
		}()
	}

	dsn := os.Getenv("PG_DSN_READONLY")
	roleSource := "readonly"
	if dsn == "" {
		roleSource = "fallback"
		dsn = os.Getenv("PG_DSN")
		if dsn != "" {
			log.Printf("frontend: PG_DSN_READONLY is empty, falling back to PG_DSN")
		}
	}
	if dsn == "" {
		return errors.New("PG_DSN_READONLY or PG_DSN is required")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("frontend: close database: %v", err)
		}
	}()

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
	defer func() {
		if err := streamClient.Close(); err != nil {
			log.Printf("frontend: close stream client: %v", err)
		}
	}()

	handler := api.New(api.Deps{
		Submitter: frontend.NewSOAPSubmitter(backendURL, http.DefaultClient),
		Results:   frontend.NewStreamResults(streamClient, resultStream),
		History:   frontend.NewHistory(store.New(db)),
		Health:    frontend.NewHealth(db, redisAddr),
	})

	log.Printf("frontend listening on %s (db role source: %s, stream: %s, result stream: %s, backend: %s)", addr, roleSource, streamName, resultStream, backendURL)
	return serve(addr, telemetry.Middleware(handler))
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
