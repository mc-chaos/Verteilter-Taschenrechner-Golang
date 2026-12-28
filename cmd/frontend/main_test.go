package main

// Contract tests for the frontend command configuration (TASK-34.9; SPECS
// 7.1/7.2, FR-015, FR-017; architecture 4.1/5.2/7; ADR-012/ADR-014).
// TASK-34.10 extends the contract: ADR-013 makes login mandatory, so
// loadConfig additionally requires RAUTHY_ISSUER_URL, RAUTHY_CLIENT_ID and
// RAUTHY_REDIRECT_URI (RAUTHY_CLIENT_SECRET stays optional); the pinned
// fields and the authSession adapter are documented in auth_test.go.
// Implemented by smith; the pinned seam follows the cmd/backend convention:
//
//   - type config struct with the fields below
//   - func loadConfig(getenv func(string) string) (config, error)
//
// Environment contract:
//
//	FRONTEND_ADDR                default ":8080"
//	BACKEND_GRPC_ADDR            default "backend:8083"
//	BACKEND_GRPC_TLS_CA          default "/run/grpc-tls/ca.crt"
//	BACKEND_GRPC_TLS_SERVER_NAME default "backend"
//	FRONTEND_RESULT_STREAM       no default; falls back to RESULT_STREAM
//	RESULT_STREAM                default "results"
//	PG_DSN                       required (read-only role, service convention)
//	REDIS_ADDR                   default "localhost:6379"
//	BACKEND_HEALTH_URL           default "http://backend:8081/health"
//
// Pinned choices where the docs leave details open (smallest
// spec-conformant solution):
//   - rest.yaml fixes port 8080 and architecture 5.1/7 says the frontend
//     dials backend:8083 and the backend health endpoint is HTTP on :8081;
//     no variable names or listen host are documented for the frontend, so
//     FRONTEND_ADDR=":8080", BACKEND_GRPC_ADDR="backend:8083" and
//     BACKEND_HEALTH_URL="http://backend:8081/health" are pinned here.
//   - Stream selection (architecture 5.2, ADR-012): FRONTEND_RESULT_STREAM
//     first, fallback RESULT_STREAM, default "results". Empty values select
//     the fallback/default per the repository's orDefault convention; like
//     cmd/backend's CALCULATION_STREAM, stream names get no blank check.
//   - Unset (empty) variables with defaults select the default; a set but
//     blank (whitespace-only) TLS value is rejected, addresses must have
//     host:port form, and BACKEND_HEALTH_URL must be an http(s) URL with a
//     host (cmd/result-worker OPERATOR_URL convention).
//
// Wiring/startup beyond loadConfig needs real external services and is out
// of scope for this unit suite (AC #4 "without external services"); the
// session implementation itself belongs to TASK-34.10.

import "testing"

// envFrom turns a map into a getenv function; missing keys read as empty.
func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

const testDSN = "postgres://localhost/testdb"

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(envFrom(withRauthy(map[string]string{"PG_DSN": testDSN})))
	if err != nil {
		t.Fatalf("loadConfig with defaults = %v, want nil", err)
	}
	want := config{
		addr:               ":8080",
		backendAddr:        "backend:8083",
		tlsCA:              "/run/grpc-tls/ca.crt",
		tlsServerName:      "backend",
		resultStream:       "results",
		pgDSN:              testDSN,
		redisAddr:          "localhost:6379",
		backendHealthURL:   "http://backend:8081/health",
		rauthyIssuerURL:    testIssuer,
		rauthyClientID:     testClientID,
		rauthyClientSecret: testClientSecret, // dummy fixture, not a real secret
		rauthyRedirectURI:  testRedirectURI,
	}
	if cfg != want {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	cfg, err := loadConfig(envFrom(withRauthy(map[string]string{
		"PG_DSN":                       testDSN,
		"FRONTEND_ADDR":                ":9080",
		"BACKEND_GRPC_ADDR":            "backend.internal:9083",
		"BACKEND_GRPC_TLS_CA":          "/tmp/tls/ca.crt",
		"BACKEND_GRPC_TLS_SERVER_NAME": "backend.internal",
		"FRONTEND_RESULT_STREAM":       "front-results",
		"RESULT_STREAM":                "worker-results",
		"REDIS_ADDR":                   "redis.example:6380",
		"BACKEND_HEALTH_URL":           "http://backend.internal:9081/health",
		"RAUTHY_ISSUER_URL":            "https://idp.internal/auth/v1",
		"RAUTHY_CLIENT_ID":             "calc-internal",
		"RAUTHY_CLIENT_SECRET":         "dummy-other-secret",
		"RAUTHY_REDIRECT_URI":          "http://calc.internal:9080/auth/callback",
	})))
	if err != nil {
		t.Fatalf("loadConfig with overrides = %v, want nil", err)
	}
	want := config{
		addr:               ":9080",
		backendAddr:        "backend.internal:9083",
		tlsCA:              "/tmp/tls/ca.crt",
		tlsServerName:      "backend.internal",
		resultStream:       "front-results",
		pgDSN:              testDSN,
		redisAddr:          "redis.example:6380",
		backendHealthURL:   "http://backend.internal:9081/health",
		rauthyIssuerURL:    "https://idp.internal/auth/v1",
		rauthyClientID:     "calc-internal",
		rauthyClientSecret: "dummy-other-secret",
		rauthyRedirectURI:  "http://calc.internal:9080/auth/callback",
	}
	if cfg != want {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigStreamFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		vars map[string]string
		want string
	}{
		{"frontend wins", map[string]string{"FRONTEND_RESULT_STREAM": "front", "RESULT_STREAM": "worker"}, "front"},
		{"fallback", map[string]string{"RESULT_STREAM": "worker"}, "worker"},
		{"default", map[string]string{}, "results"},
		{"empty frontend selects fallback", map[string]string{"FRONTEND_RESULT_STREAM": "", "RESULT_STREAM": "worker"}, "worker"},
		{"both empty select default", map[string]string{"FRONTEND_RESULT_STREAM": "", "RESULT_STREAM": ""}, "results"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vars := withRauthy(map[string]string{"PG_DSN": testDSN})
			for k, v := range tc.vars {
				vars[k] = v
			}
			cfg, err := loadConfig(envFrom(vars))
			if err != nil {
				t.Fatalf("loadConfig = %v, want nil", err)
			}
			if cfg.resultStream != tc.want {
				t.Fatalf("resultStream = %q, want %q", cfg.resultStream, tc.want)
			}
		})
	}
}

func TestLoadConfigRequiresPGDSN(t *testing.T) {
	if _, err := loadConfig(envFrom(map[string]string{})); err == nil {
		t.Fatal("loadConfig without PG_DSN = nil error, want an error")
	}
}

func TestLoadConfigRejectsInvalidAddrs(t *testing.T) {
	for _, key := range []string{"FRONTEND_ADDR", "BACKEND_GRPC_ADDR", "REDIS_ADDR"} {
		for _, raw := range []string{"no-port", "a:b:c", "   "} {
			t.Run(key+"="+raw, func(t *testing.T) {
				_, err := loadConfig(envFrom(withRauthy(map[string]string{"PG_DSN": testDSN, key: raw})))
				if err == nil {
					t.Fatalf("loadConfig with %s=%q = nil error, want an error", key, raw)
				}
			})
		}
	}
}

func TestLoadConfigRejectsBlankTLSValues(t *testing.T) {
	for _, key := range []string{"BACKEND_GRPC_TLS_CA", "BACKEND_GRPC_TLS_SERVER_NAME"} {
		t.Run(key, func(t *testing.T) {
			_, err := loadConfig(envFrom(withRauthy(map[string]string{"PG_DSN": testDSN, key: "   "})))
			if err == nil {
				t.Fatalf("loadConfig with %s=blank = nil error, want an error", key)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidHealthURL(t *testing.T) {
	for _, raw := range []string{"backend:8081", "ftp://backend:8081/health", "http://", "not a url", "   "} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(withRauthy(map[string]string{"PG_DSN": testDSN, "BACKEND_HEALTH_URL": raw})))
			if err == nil {
				t.Fatalf("loadConfig with BACKEND_HEALTH_URL=%q = nil error, want an error", raw)
			}
		})
	}
}
