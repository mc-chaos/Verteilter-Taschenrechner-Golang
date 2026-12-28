package main

import (
	"testing"
	"time"
)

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
	if cfg.pgDSN != testDSN {
		t.Fatalf("pgDSN = %q, want %q", cfg.pgDSN, testDSN)
	}
	if cfg.keep != 10 {
		t.Fatalf("keep = %d, want default 10", cfg.keep)
	}
	if cfg.interval != time.Minute {
		t.Fatalf("interval = %v, want default 1m", cfg.interval)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	cfg, err := loadConfig(envFrom(map[string]string{
		"PG_DSN":           testDSN,
		"HISTORY_KEEP":     "25",
		"HISTORY_INTERVAL": "30s",
	}))
	if err != nil {
		t.Fatalf("loadConfig with overrides = %v, want nil", err)
	}
	if cfg.keep != 25 {
		t.Fatalf("keep = %d, want 25", cfg.keep)
	}
	if cfg.interval != 30*time.Second {
		t.Fatalf("interval = %v, want 30s", cfg.interval)
	}
}

func TestLoadConfigRequiresPGDSN(t *testing.T) {
	if _, err := loadConfig(envFrom(map[string]string{})); err == nil {
		t.Fatal("loadConfig without PG_DSN = nil error, want an error")
	}
}

func TestLoadConfigRejectsInvalidHistoryKeep(t *testing.T) {
	for _, raw := range []string{"0", "-3", "abc", "1.5"} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{
				"PG_DSN":       testDSN,
				"HISTORY_KEEP": raw,
			}))
			if err == nil {
				t.Fatalf("loadConfig with HISTORY_KEEP=%q = nil error, want an error", raw)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidHistoryInterval(t *testing.T) {
	for _, raw := range []string{"0s", "-5s", "abc", "10"} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{
				"PG_DSN":           testDSN,
				"HISTORY_INTERVAL": raw,
			}))
			if err == nil {
				t.Fatalf("loadConfig with HISTORY_INTERVAL=%q = nil error, want an error", raw)
			}
		})
	}
}
