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

	handler := api.New(api.Deps{
		Submitter: frontend.NewSOAPSubmitter(backendURL, http.DefaultClient),
		Results:   frontend.NewStreamResults(streamClient, streamName),
		History:   frontend.NewHistory(store.New(db)),
		Health:    frontend.NewHealth(db, redisAddr),
	})

	return serve(addr, handler)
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
