// Command frontend serves the calculator's browser-facing REST API.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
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
	backendGRPCAddr := envOr("BACKEND_GRPC_ADDR", "localhost:8083")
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

	creds, err := grpcTransportCredentials(os.Getenv("BACKEND_GRPC_TLS_CA"), envOr("BACKEND_GRPC_TLS_SERVER_NAME", "backend"))
	if err != nil {
		return err
	}
	grpcConn, err := grpc.NewClient(backendGRPCAddr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return err
	}
	defer func() {
		if err := grpcConn.Close(); err != nil {
			log.Printf("frontend: close backend connection: %v", err)
		}
	}()

	handler := api.New(api.Deps{
		Submitter: frontend.NewGRPCSubmitter(grpcConn),
		Results:   frontend.NewStreamResults(streamClient, resultStream),
		History:   frontend.NewHistory(store.New(db)),
		Health:    frontend.NewHealth(db, redisAddr),
	})

	sessionStore := auth.NewMemoryStore()
	mux := http.NewServeMux()
	mux.Handle("/", auth.OptionalSession(handler, sessionStore))

	authStatus := "disabled"
	if oidc := newOIDCHandler(addr, sessionStore); oidc != nil {
		authStatus = "enabled"
		mux.HandleFunc("GET /auth/login", oidc.Login)
		mux.HandleFunc("GET /auth/callback", oidc.Callback)
		mux.HandleFunc("GET /auth/logout", oidc.Logout)
		mux.HandleFunc("POST /auth/logout", oidc.Logout)
	}

	log.Printf("frontend listening on %s (auth: %s, db role source: %s, stream: %s, result stream: %s, backend: %s)", addr, authStatus, roleSource, streamName, resultStream, backendGRPCAddr)
	return serve(addr, telemetry.Middleware(mux))
}

// newOIDCHandler wires the OIDC client when issuer and client ID are
// configured. The client secret is optional: calc-webui is a public client
// that authenticates with PKCE S256. It returns nil and logs one hint line
// otherwise, so the frontend keeps running anonymously.
func newOIDCHandler(addr string, sessionStore auth.SessionStore) *auth.OIDCHandler {
	issuer := os.Getenv("RAUTHY_ISSUER_URL")
	internalIssuer := os.Getenv("RAUTHY_INTERNAL_URL")
	clientID := os.Getenv("RAUTHY_CLIENT_ID")
	clientSecret := os.Getenv("RAUTHY_CLIENT_SECRET")
	redirectURI := os.Getenv("RAUTHY_REDIRECT_URI")
	if redirectURI == "" {
		redirectURI = selfURL(addr) + "/auth/callback"
	}
	if issuer == "" || clientID == "" {
		log.Printf("auth disabled: set RAUTHY_ISSUER_URL and RAUTHY_CLIENT_ID to enable OIDC")
		return nil
	}
	return auth.NewOIDCHandler(auth.OIDCConfig{
		IssuerURL:         issuer,
		InternalIssuerURL: internalIssuer,
		ClientID:          clientID,
		ClientSecret:      clientSecret,
		RedirectURI:       redirectURI,
	}, sessionStore, nil)
}

// selfURL derives the browser-facing base URL from the listen address.
func selfURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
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

// grpcTransportCredentials builds the transport credentials for the backend
// gRPC connection. When BACKEND_GRPC_TLS_CA points at a CA or server
// certificate, the client verifies it against that trust store and pins the
// server name to BACKEND_GRPC_TLS_SERVER_NAME (default "backend"). Without a
// CA the connection stays plaintext for local development.
func grpcTransportCredentials(caPath, serverName string) (credentials.TransportCredentials, error) {
	if caPath == "" {
		return insecure.NewCredentials(), nil
	}
	pemBytes, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("frontend: read backend TLS CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("frontend: no certificates found in %s", caPath)
	}
	return credentials.NewTLS(&tls.Config{RootCAs: pool, ServerName: serverName}), nil
}

// envOr returns the value of key when set and non-empty, otherwise fallback.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
