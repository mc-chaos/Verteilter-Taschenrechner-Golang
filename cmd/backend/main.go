// Command backend is the gRPC entry point of the calculator pipeline. It
// validates submitted calculations, persists them as pending rows and queues
// them to the job stream; the result worker performs the calculation
// asynchronously. It is documented in docs/architecture.md 4.1 and 5,
// docs/SPECS.md 7.2 and ADR-014.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/backend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// healthAddr is the HTTP health listener (SPECS 7.2: fixed at :8081).
const healthAddr = ":8081"

// config holds the runtime configuration of the backend, populated from
// environment variables by loadConfig.
type config struct {
	grpcAddr      string
	calcStream    string
	maxConcurrent int
	maxWaiting    int
	tlsCert       string
	tlsKey        string
	tlsCA         string
	tlsServerName string
	pgDSN         string
	redisAddr     string
}

// loadConfig reads the backend configuration from getenv. It applies the
// documented defaults and returns an error when PG_DSN is missing or when an
// overridden value is blank or invalid.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		grpcAddr:      orDefault(getenv("BACKEND_GRPC_ADDR"), ":8083"),
		calcStream:    orDefault(getenv("CALCULATION_STREAM"), "calculations"),
		tlsCert:       orDefault(getenv("BACKEND_GRPC_TLS_CERT"), "/run/grpc-tls/backend.crt"),
		tlsKey:        orDefault(getenv("BACKEND_GRPC_TLS_KEY"), "/run/grpc-tls/backend.key"),
		tlsCA:         orDefault(getenv("BACKEND_GRPC_TLS_CA"), "/run/grpc-tls/ca.crt"),
		tlsServerName: orDefault(getenv("BACKEND_GRPC_TLS_SERVER_NAME"), "backend"),
		redisAddr:     orDefault(getenv("REDIS_ADDR"), "localhost:6379"),
		pgDSN:         getenv("PG_DSN"),
	}

	if cfg.pgDSN == "" {
		return config{}, errors.New("backend: PG_DSN is required")
	}

	var err error
	if cfg.maxConcurrent, err = positiveInt(getenv("BACKEND_MAX_CONCURRENT"), 16, "BACKEND_MAX_CONCURRENT"); err != nil {
		return config{}, err
	}
	if cfg.maxWaiting, err = positiveInt(getenv("BACKEND_MAX_WAITING"), 128, "BACKEND_MAX_WAITING"); err != nil {
		return config{}, err
	}

	if err := validateHostPort(cfg.grpcAddr); err != nil {
		return config{}, errors.New("backend: invalid BACKEND_GRPC_ADDR: " + err.Error())
	}
	if err := validateHostPort(cfg.redisAddr); err != nil {
		return config{}, errors.New("backend: invalid REDIS_ADDR: " + err.Error())
	}

	for _, v := range []struct {
		name, val string
	}{
		{"BACKEND_GRPC_TLS_CERT", cfg.tlsCert},
		{"BACKEND_GRPC_TLS_KEY", cfg.tlsKey},
		{"BACKEND_GRPC_TLS_CA", cfg.tlsCA},
		{"BACKEND_GRPC_TLS_SERVER_NAME", cfg.tlsServerName},
	} {
		if strings.TrimSpace(v.val) == "" {
			return config{}, fmt.Errorf("backend: %s must not be blank", v.name)
		}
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

// positiveInt parses raw as a positive integer, falling back to def when raw
// is unset. An empty-or-blank, malformed or non-positive value is rejected.
func positiveInt(raw string, def int, name string) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("backend: %s must be a positive integer", name)
	}
	return n, nil
}

// validateHostPort rejects addresses without a host:port shape.
func validateHostPort(addr string) error {
	_, _, err := net.SplitHostPort(addr)
	return err
}

// streamPublisher adapts a stream.Client for the backend.Publisher interface.
type streamPublisher struct {
	c *stream.Client
}

// Publish adds values as a new entry to streamName.
func (p streamPublisher) Publish(ctx context.Context, streamName string, values map[string]string) error {
	_, err := p.c.Add(ctx, streamName, values)
	return err
}

// postgresChecker reports whether PostgreSQL answers.
type postgresChecker struct {
	db      *sql.DB
	timeout time.Duration
}

// Check pings the database with a deadline so a hung backend cannot block the
// health endpoint indefinitely.
func (c postgresChecker) Check(ctx context.Context) error {
	timeout := c.timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.db.PingContext(ctx)
}

// redisChecker reports whether Redis answers a PING.
type redisChecker struct {
	addr    string
	timeout time.Duration
}

// Check issues a PING command over a fresh connection.
func (c redisChecker) Check(ctx context.Context) error {
	timeout := c.timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}
	if _, err := conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+PONG") {
		return fmt.Errorf("backend: unexpected redis PING reply %q", strings.TrimSpace(line))
	}
	return nil
}

func main() {
	log.SetPrefix("backend: ")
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

	if err := backend.GenerateCertificates(cfg.tlsCert, cfg.tlsKey, cfg.tlsCA, cfg.tlsServerName); err != nil {
		log.Fatalf("generate certificates: %v", err)
	}
	tlsCfg, err := backend.LoadServerTLS(cfg.tlsCert, cfg.tlsKey)
	if err != nil {
		log.Fatalf("load TLS: %v", err)
	}

	lim, err := backend.NewLimiter(cfg.maxConcurrent, cfg.maxWaiting)
	if err != nil {
		log.Fatalf("limiter: %v", err)
	}

	svc := backend.NewService(store.New(db), streamPublisher{c: client}, cfg.calcStream, lim)
	grpcSrv := backend.NewGRPCServer(svc, tlsCfg)

	lis, err := net.Listen("tcp", cfg.grpcAddr)
	if err != nil {
		log.Fatalf("listen gRPC: %v", err)
	}

	healthSrv := &http.Server{
		Addr:    healthAddr,
		Handler: newHealthHandler(postgresChecker{db: db}, redisChecker{addr: cfg.redisAddr}),
	}
	go func() {
		if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("health server: %v", err)
		}
	}()

	log.Printf("serving gRPC on %s", cfg.grpcAddr)
	if err := backend.Serve(ctx, grpcSrv, lis); err != nil {
		log.Fatalf("serve: %v", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = healthSrv.Shutdown(shutdownCtx)
	log.Printf("shutting down")
}
