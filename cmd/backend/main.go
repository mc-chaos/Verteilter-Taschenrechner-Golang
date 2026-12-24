// Command backend serves the calculator's gRPC backend.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

const (
	startupTimeout  = 5 * time.Second
	shutdownTimeout = 10 * time.Second
	// maxRecvMsgSize bounds a single gRPC request to 64 KiB.
	maxRecvMsgSize = 64 * 1024
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("backend: %v", err)
	}
}

func run() error {
	addr := envOr("BACKEND_ADDR", ":8081")
	grpcAddr := envOr("BACKEND_GRPC_ADDR", ":8083")
	redisAddr := envOr("REDIS_ADDR", "localhost:6379")
	streamName := envOr("CALCULATION_STREAM", "calculations")
	maxConcurrent, err := envInt("BACKEND_MAX_CONCURRENT", backend.DefaultCapacity.MaxConcurrent)
	if err != nil {
		return err
	}
	maxWaiting, err := envInt("BACKEND_MAX_WAITING", backend.DefaultCapacity.MaxWaiting)
	if err != nil {
		return err
	}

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

	shutdownMetrics, _, metricsErr := telemetry.SetupMetrics(context.Background(), "calc-backend", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if metricsErr != nil {
		log.Printf("calc-backend: metrics setup: %v", metricsErr)
	} else {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := shutdownMetrics(shutdownCtx); err != nil {
				log.Printf("calc-backend: metrics shutdown: %v", err)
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
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("backend: close database: %v", err)
		}
	}()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return err
	}

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelMigrate()
	if err := store.Migrate(migrateCtx, db, store.Migrations); err != nil {
		return err
	}

	conn, err := net.DialTimeout("tcp", redisAddr, startupTimeout)
	if err != nil {
		return err
	}
	streamClient := stream.New(conn)
	defer func() {
		if err := streamClient.Close(); err != nil {
			log.Printf("backend: close stream client: %v", err)
		}
	}()

	deps := backend.Deps{
		Store:     calculationStore{store: store.New(db)},
		Publisher: streamPublisher{client: streamClient, stream: streamName},
		Limiter:   &backend.Limiter{MaxConcurrent: maxConcurrent, MaxWaiting: maxWaiting},
	}

	grpcOpts, err := grpcServerOptions(os.Getenv("BACKEND_GRPC_TLS_CERT"), os.Getenv("BACKEND_GRPC_TLS_KEY"))
	if err != nil {
		return err
	}
	grpcOpts = append(grpcOpts, grpc.MaxRecvMsgSize(maxRecvMsgSize))
	grpcSrv := grpc.NewServer(grpcOpts...)
	grpcapi.RegisterCalculatorServer(grpcSrv, backend.NewService(deps))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", backendHealth)

	log.Printf("backend listening on %s (grpc: %s, db: %t, redis: %s, stream: %s, capacity: %d/%d)", addr, grpcAddr, dsn != "", redisAddr, streamName, maxConcurrent, maxWaiting)
	return serve(addr, telemetry.Middleware(mux), grpcAddr, grpcSrv)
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
		OwnerSub:  c.OwnerSub,
		OwnerName: c.OwnerName,
	})
}

// streamPublisher queues a calculation on the Redis calculation stream.
type streamPublisher struct {
	client *stream.Client
	stream string
}

// Publish writes the job fields both flat and as the JSON payload, so a
// consumer can read either representation.
func (p streamPublisher) Publish(ctx context.Context, id string, payload []byte) error {
	var job struct {
		Operator string `json:"operator"`
		Left     string `json:"left"`
		Right    string `json:"right"`
	}
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("backend: decode job payload: %w", err)
	}
	_, err := p.client.Add(ctx, p.stream, map[string]string{
		"calculation_id": id,
		"operator":       job.Operator,
		"left":           job.Left,
		"right":          job.Right,
		"payload":        string(payload),
	})
	return err
}

// serve runs the HTTP handler on addr and the gRPC server on grpcAddr until
// SIGINT or SIGTERM, then shuts both down.
func serve(addr string, handler http.Handler, grpcAddr string, grpcSrv *grpc.Server) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 2)
	go func() { errCh <- srv.ListenAndServe() }()
	go func() { errCh <- grpcSrv.Serve(lis) }()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		if errors.Is(err, grpc.ErrServerStopped) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	grpcSrv.GracefulStop()
	return srv.Shutdown(shutdownCtx)
}

// grpcServerOptions returns the gRPC server options for the configured
// transport security. When both BACKEND_GRPC_TLS_CERT and BACKEND_GRPC_TLS_KEY
// are set, the server speaks TLS with that certificate; when neither is set,
// it stays plaintext for local development. Setting only one is an error, as
// is a certificate that cannot be loaded.
func grpcServerOptions(certPath, keyPath string) ([]grpc.ServerOption, error) {
	if certPath == "" && keyPath == "" {
		return nil, nil
	}
	if certPath == "" || keyPath == "" {
		return nil, errors.New("backend: BACKEND_GRPC_TLS_CERT and BACKEND_GRPC_TLS_KEY must be set together")
	}
	creds, err := credentials.NewServerTLSFromFile(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("backend: load gRPC TLS credentials: %w", err)
	}
	return []grpc.ServerOption{grpc.Creds(creds)}, nil
}

// backendHealth answers the liveness probe. Startup already fails fast when
// the database or Redis is unreachable, so a running backend is healthy.
func backendHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// envInt reads key as an integer, falling back to fallback when unset. An
// invalid value is an error.
func envInt(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q: %w", key, raw, err)
	}
	return n, nil
}
