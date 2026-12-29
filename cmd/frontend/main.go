// Command frontend is the browser-facing REST/JSON API of the calculator
// pipeline. It accepts calculations over HTTP, forwards them to the backend
// over gRPC with TLS, and waits for the asynchronous result on the Redis
// result stream. It is documented in docs/architecture.md 4.1/5.2/7,
// docs/SPECS.md 7.1/7.2 and ADR-012/ADR-014.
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
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/stream"
)

// config holds the runtime configuration of the frontend, populated from
// environment variables by loadConfig.
type config struct {
	addr             string
	backendAddr      string
	tlsCA            string
	tlsServerName    string
	resultStream     string
	pgDSN            string
	redisAddr        string
	backendHealthURL string

	rauthyIssuerURL    string
	rauthyClientID     string
	rauthyClientSecret string
	rauthyRedirectURI  string
}

// loadConfig reads the frontend configuration from getenv. It applies the
// documented defaults and returns an error when PG_DSN is missing or when an
// overridden value is blank or invalid.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		addr:               orDefault(getenv("FRONTEND_ADDR"), ":8080"),
		backendAddr:        orDefault(getenv("BACKEND_GRPC_ADDR"), "backend:8083"),
		tlsCA:              orDefault(getenv("BACKEND_GRPC_TLS_CA"), "/run/grpc-tls/ca.crt"),
		tlsServerName:      orDefault(getenv("BACKEND_GRPC_TLS_SERVER_NAME"), "backend"),
		pgDSN:              getenv("PG_DSN"),
		redisAddr:          orDefault(getenv("REDIS_ADDR"), "localhost:6379"),
		backendHealthURL:   orDefault(getenv("BACKEND_HEALTH_URL"), "http://backend:8081/health"),
		rauthyIssuerURL:    getenv("RAUTHY_ISSUER_URL"),
		rauthyClientID:     getenv("RAUTHY_CLIENT_ID"),
		rauthyClientSecret: getenv("RAUTHY_CLIENT_SECRET"),
		rauthyRedirectURI:  getenv("RAUTHY_REDIRECT_URI"),
	}

	if cfg.pgDSN == "" {
		return config{}, errors.New("frontend: PG_DSN is required")
	}

	cfg.resultStream = getenv("FRONTEND_RESULT_STREAM")
	if cfg.resultStream == "" {
		cfg.resultStream = orDefault(getenv("RESULT_STREAM"), "results")
	}

	for _, v := range []struct{ name, val string }{
		{"RAUTHY_ISSUER_URL", cfg.rauthyIssuerURL},
		{"RAUTHY_CLIENT_ID", cfg.rauthyClientID},
		{"RAUTHY_REDIRECT_URI", cfg.rauthyRedirectURI},
	} {
		if strings.TrimSpace(v.val) == "" {
			return config{}, fmt.Errorf("frontend: %s is required", v.name)
		}
	}

	for _, a := range []struct{ name, val string }{
		{"FRONTEND_ADDR", cfg.addr},
		{"BACKEND_GRPC_ADDR", cfg.backendAddr},
		{"REDIS_ADDR", cfg.redisAddr},
	} {
		if err := validateHostPort(a.val); err != nil {
			return config{}, fmt.Errorf("frontend: invalid %s: %w", a.name, err)
		}
	}

	for _, v := range []struct{ name, val string }{
		{"BACKEND_GRPC_TLS_CA", cfg.tlsCA},
		{"BACKEND_GRPC_TLS_SERVER_NAME", cfg.tlsServerName},
	} {
		if strings.TrimSpace(v.val) == "" {
			return config{}, fmt.Errorf("frontend: %s must not be blank", v.name)
		}
	}

	if err := validateHTTPURL(cfg.backendHealthURL); err != nil {
		return config{}, fmt.Errorf("frontend: invalid BACKEND_HEALTH_URL: %w", err)
	}

	for _, v := range []struct{ name, val string }{
		{"RAUTHY_ISSUER_URL", cfg.rauthyIssuerURL},
		{"RAUTHY_REDIRECT_URI", cfg.rauthyRedirectURI},
	} {
		if err := validateHTTPURL(v.val); err != nil {
			return config{}, fmt.Errorf("frontend: invalid %s: %w", v.name, err)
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

// validateHostPort rejects addresses without a host:port shape.
func validateHostPort(addr string) error {
	_, _, err := net.SplitHostPort(addr)
	return err
}

// validateHTTPURL rejects values that are not http(s) URLs with a host.
func validateHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("must be an http(s) URL")
	}
	if u.Host == "" {
		return errors.New("must include a host")
	}
	return nil
}

// authSession adapts frontend.Auth to the api.Session seam: it resolves the
// calc_session cookie and maps frontend.Session{Sub,Name,Role} to
// api.Identity{Sub,Name,Role}, translating frontend.ErrNoSession to
// api.ErrNoSession.
type authSession struct {
	auth *frontend.Auth
}

// Identity resolves the request's authenticated identity.
func (s authSession) Identity(r *http.Request) (api.Identity, error) {
	sess, err := s.auth.Identity(r)
	if err != nil {
		if errors.Is(err, frontend.ErrNoSession) {
			return api.Identity{}, api.ErrNoSession
		}
		return api.Identity{}, err
	}
	return api.Identity{Sub: sess.Sub, Name: sess.Name, Role: sess.Role}, nil
}

// postgresChecker reports whether PostgreSQL answers.
type postgresChecker struct {
	db *sql.DB
}

// Check pings the database.
func (c postgresChecker) Check(ctx context.Context) error {
	return c.db.PingContext(ctx)
}

// redisChecker reports whether Redis answers a PING.
type redisChecker struct {
	addr string
}

// Check issues a PING command over a fresh connection.
func (c redisChecker) Check(ctx context.Context) error {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+PONG") {
		return fmt.Errorf("frontend: unexpected redis PING reply %q", strings.TrimSpace(line))
	}
	return nil
}

// backendHealthChecker reports whether the backend health endpoint answers.
type backendHealthChecker struct {
	url    string
	client *http.Client
}

// Check issues a GET to the backend health endpoint.
func (c backendHealthChecker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("frontend: backend health returned %d", resp.StatusCode)
	}
	return nil
}

func main() {
	log.SetPrefix("frontend: ")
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

	redisConn, err := net.Dial("tcp", cfg.redisAddr)
	if err != nil {
		log.Fatalf("dial redis: %v", err)
	}
	redisClient := stream.New(redisConn)
	defer func() { _ = redisClient.Close() }()

	backendClient, err := frontend.DialBackend(cfg.backendAddr, cfg.tlsCA, cfg.tlsServerName)
	if err != nil {
		log.Fatalf("backend client: %v", err)
	}
	defer func() { _ = backendClient.Close() }()

	secret := cfg.rauthyClientSecret
	auth, err := frontend.NewAuth(frontend.AuthConfig{
		IssuerURL:    cfg.rauthyIssuerURL,
		ClientID:     cfg.rauthyClientID,
		ClientSecret: secret,
		RedirectURI:  cfg.rauthyRedirectURI,
	}, frontend.AuthDeps{Sessions: frontend.NewMemoryStore()})
	if err != nil {
		log.Fatalf("auth: %v", err)
	}

	router := newHTTPHandler(api.Deps{
		Session:   authSession{auth: auth},
		Auth:      auth.Handler(),
		Submitter: backendClient,
		Results:   frontend.NewStreamConsumer(redisClient, cfg.resultStream),
		Store:     store.New(db),
		Health: api.HealthCheckers{
			Backend:    backendHealthChecker{url: cfg.backendHealthURL, client: &http.Client{Timeout: 3 * time.Second}},
			PostgreSQL: postgresChecker{db: db},
			Redis:      redisChecker{addr: cfg.redisAddr},
		},
	})

	server := &http.Server{
		Addr:    cfg.addr,
		Handler: router,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server: %v", err)
		}
	}()

	log.Printf("serving on %s", cfg.addr)
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	log.Printf("shutting down")
}
