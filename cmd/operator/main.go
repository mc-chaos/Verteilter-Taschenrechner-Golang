// Command operator runs the operator HTTP service: a thin HTTP front for the
// arithmetic core in internal/calc. It listens on OPERATOR_ADDR (default
// ":8082") and shuts down gracefully on SIGINT or SIGTERM.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/operator"
)

func main() {
	addr := os.Getenv("OPERATOR_ADDR")
	if addr == "" {
		addr = ":8082"
	}

	shutdownTelemetry, err := setupTelemetry(context.Background(), os.Getenv)
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}
	defer func() { _ = shutdownTelemetry(context.Background()) }()

	srv := &http.Server{
		Addr:              addr,
		Handler:           operator.New(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("operator service listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("operator service: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("operator service: shutdown: %v", err)
	}
}
