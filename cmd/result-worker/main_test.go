package main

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
		redisAddr:     "localhost:6379",
		jobStream:     "calculations",
		resultStream:  "results",
		consumerGroup: "result-workers",
		consumerName:  "result-worker-1",
		operatorURL:   "http://localhost:8082",
		pgDSN:         testDSN,
	}
	if cfg != want {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	cfg, err := loadConfig(envFrom(map[string]string{
		"REDIS_ADDR":     "redis.example:6380",
		"JOB_STREAM":     "jobs",
		"RESULT_STREAM":  "out",
		"CONSUMER_GROUP": "group-a",
		"CONSUMER_NAME":  "worker-9",
		"OPERATOR_URL":   "http://operator.example:9000",
		"PG_DSN":         testDSN,
	}))
	if err != nil {
		t.Fatalf("loadConfig with overrides = %v, want nil", err)
	}
	want := config{
		redisAddr:     "redis.example:6380",
		jobStream:     "jobs",
		resultStream:  "out",
		consumerGroup: "group-a",
		consumerName:  "worker-9",
		operatorURL:   "http://operator.example:9000",
		pgDSN:         testDSN,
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

func TestLoadConfigRejectsInvalidOperatorURL(t *testing.T) {
	for _, raw := range []string{"://missing-scheme", "http://exa mple.invalid"} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{
				"PG_DSN":       testDSN,
				"OPERATOR_URL": raw,
			}))
			if err == nil {
				t.Fatalf("loadConfig with OPERATOR_URL=%q = nil error, want an error", raw)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidRedisAddr(t *testing.T) {
	for _, raw := range []string{"localhost", "a:b:c"} {
		t.Run(raw, func(t *testing.T) {
			_, err := loadConfig(envFrom(map[string]string{
				"PG_DSN":     testDSN,
				"REDIS_ADDR": raw,
			}))
			if err == nil {
				t.Fatalf("loadConfig with REDIS_ADDR=%q = nil error, want an error", raw)
			}
		})
	}
}

func TestValidateOperatorURLAcceptsHTTPAndHTTPS(t *testing.T) {
	for _, raw := range []string{
		"http://localhost:8082",
		"https://operator.example:9000",
		"HTTP://localhost:8082",
		"HtTpS://operator.example",
	} {
		t.Run(raw, func(t *testing.T) {
			if err := validateOperatorURL(raw); err != nil {
				t.Fatalf("validateOperatorURL(%q) = %v, want nil (scheme is case-insensitive)", raw, err)
			}
		})
	}
}

func TestValidateOperatorURLRejectsNonHTTPSchemeOrMissingHost(t *testing.T) {
	for _, raw := range []string{
		"file:///tmp/operator.sock",
		"file://localhost/tmp/operator.sock",
		"ftp://operator.example",
		"grpc://operator.example:9000",
		"//operator.example:9000",
		"http://",
		"https://",
	} {
		t.Run(raw, func(t *testing.T) {
			if err := validateOperatorURL(raw); err == nil {
				t.Fatalf("validateOperatorURL(%q) = nil, want an error (only http/https with a host)", raw)
			}
		})
	}
}

func TestLoadConfigRejectsFileOperatorURL(t *testing.T) {
	_, err := loadConfig(envFrom(map[string]string{
		"PG_DSN":       testDSN,
		"OPERATOR_URL": "file://localhost/tmp/operator.sock",
	}))
	if err == nil {
		t.Fatal("loadConfig with a file:// OPERATOR_URL = nil error, want an error")
	}
}
