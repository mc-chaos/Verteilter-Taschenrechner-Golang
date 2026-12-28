package main

// Contract tests for the backend command configuration (TASK-34.8; SPECS
// 7.2, FR-018, FR-022; architecture 5.2/7). Implemented by smith; the pinned
// seam follows the cmd/result-worker and cmd/history-worker convention:
//
//   - type config struct with the fields below
//   - func loadConfig(getenv func(string) string) (config, error)
//   - const healthAddr = ":8081" (SPECS 7.2 fixes the health port; no env
//     override is documented, so none is invented here)
//
// Environment contract:
//
//	BACKEND_GRPC_ADDR          default ":8083"
//	CALCULATION_STREAM         default "calculations"
//	BACKEND_MAX_CONCURRENT     default 16, positive integer
//	BACKEND_MAX_WAITING        default 128, positive integer
//	BACKEND_GRPC_TLS_CERT      default "/run/grpc-tls/backend.crt"
//	BACKEND_GRPC_TLS_KEY       default "/run/grpc-tls/backend.key"
//	BACKEND_GRPC_TLS_CA        default "/run/grpc-tls/ca.crt"
//	BACKEND_GRPC_TLS_SERVER_NAME default "backend"
//	PG_DSN                     required (service convention, cmd/result-worker)
//	REDIS_ADDR                 default "localhost:6379" (service convention)
//
// Interpretation of "empty is invalid": an unset (empty) variable selects the
// documented default, per the repository's orDefault convention; a set but
// blank (whitespace-only) or malformed value is rejected. The concrete TLS
// file names are not fixed by the docs; the smallest spec-conformant choice
// (backend.crt/backend.key/ca.crt under /run/grpc-tls) is pinned here.
// AC #3's "env validation is documented" is the chronicler's documentation
// gate, not a unit-test assertion.

import "testing"

// envFrom turns a map into a getenv function; missing keys read as empty.
func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

const testDSN = "postgres://localhost/testdb"

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(envFrom(map[string]string{"PG_DSN": testDSN}))
	if err != nil {
		t.Fatalf("loadConfig with defaults = %v, want nil", err)
	}
	want := config{
		grpcAddr:      ":8083",
		calcStream:    "calculations",
		maxConcurrent: 16,
		maxWaiting:    128,
		tlsCert:       "/run/grpc-tls/backend.crt",
		tlsKey:        "/run/grpc-tls/backend.key",
		tlsCA:         "/run/grpc-tls/ca.crt",
		tlsServerName: "backend",
		pgDSN:         testDSN,
		redisAddr:     "localhost:6379",
	}
	if cfg != want {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	cfg, err := loadConfig(envFrom(map[string]string{
		"PG_DSN":                       testDSN,
		"BACKEND_GRPC_ADDR":            ":9093",
		"CALCULATION_STREAM":           "jobs-x",
		"BACKEND_MAX_CONCURRENT":       "4",
		"BACKEND_MAX_WAITING":          "8",
		"BACKEND_GRPC_TLS_CERT":        "/tmp/tls/backend.crt",
		"BACKEND_GRPC_TLS_KEY":         "/tmp/tls/backend.key",
		"BACKEND_GRPC_TLS_CA":          "/tmp/tls/ca.crt",
		"BACKEND_GRPC_TLS_SERVER_NAME": "backend.internal",
		"REDIS_ADDR":                   "redis.example:6380",
	}))
	if err != nil {
		t.Fatalf("loadConfig with overrides = %v, want nil", err)
	}
	want := config{
		grpcAddr:      ":9093",
		calcStream:    "jobs-x",
		maxConcurrent: 4,
		maxWaiting:    8,
		tlsCert:       "/tmp/tls/backend.crt",
		tlsKey:        "/tmp/tls/backend.key",
		tlsCA:         "/tmp/tls/ca.crt",
		tlsServerName: "backend.internal",
		pgDSN:         testDSN,
		redisAddr:     "redis.example:6380",
	}
	if cfg != want {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigRequiresPGDSN(t *testing.T) {
	if _, err := loadConfig(envFrom(map[string]string{})); err == nil {
		t.Fatal("loadConfig without PG_DSN = nil error, want an error")
	}
}

func TestLoadConfigRejectsInvalidLimits(t *testing.T) {
	for _, key := range []string{"BACKEND_MAX_CONCURRENT", "BACKEND_MAX_WAITING"} {
		for _, raw := range []string{"0", "-1", "abc", "1.5", "  "} {
			t.Run(key+"="+raw, func(t *testing.T) {
				_, err := loadConfig(envFrom(map[string]string{"PG_DSN": testDSN, key: raw}))
				if err == nil {
					t.Fatalf("loadConfig with %s=%q = nil error, want an error", key, raw)
				}
			})
		}
	}
}

func TestLoadConfigRejectsInvalidGRPCAddr(t *testing.T) {
	for _, raw := range []string{"no-port", "a:b:c", "   "} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{"PG_DSN": testDSN, "BACKEND_GRPC_ADDR": raw}))
			if err == nil {
				t.Fatalf("loadConfig with BACKEND_GRPC_ADDR=%q = nil error, want an error", raw)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidRedisAddr(t *testing.T) {
	for _, raw := range []string{"localhost", "a:b:c", "   "} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{"PG_DSN": testDSN, "REDIS_ADDR": raw}))
			if err == nil {
				t.Fatalf("loadConfig with REDIS_ADDR=%q = nil error, want an error", raw)
			}
		})
	}
}

func TestLoadConfigRejectsBlankTLSValues(t *testing.T) {
	for _, key := range []string{
		"BACKEND_GRPC_TLS_CERT",
		"BACKEND_GRPC_TLS_KEY",
		"BACKEND_GRPC_TLS_CA",
		"BACKEND_GRPC_TLS_SERVER_NAME",
	} {
		t.Run(key, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{"PG_DSN": testDSN, key: "   "}))
			if err == nil {
				t.Fatalf("loadConfig with %s=blank = nil error, want an error", key)
			}
		})
	}
}

func TestHealthAddrIs8081(t *testing.T) {
	// SPECS 7.2: the backend health endpoint remains HTTP on :8081.
	if healthAddr != ":8081" {
		t.Fatalf("healthAddr = %q, want :8081", healthAddr)
	}
}
