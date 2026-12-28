package main

// Contract tests for the frontend RAUTHY configuration and the session
// wiring (TASK-34.10; ADR-013, ADR-007 mechanics; SPECS FR-030; TASK-15
// env wiring). Implemented by smith; the pinned seam extends TASK-34.9:
//
//   - config gains the fields
//         rauthyIssuerURL, rauthyClientID, rauthyClientSecret, rauthyRedirectURI string
//   - loadConfig reads RAUTHY_ISSUER_URL, RAUTHY_CLIENT_ID,
//     RAUTHY_CLIENT_SECRET and RAUTHY_REDIRECT_URI. ADR-013 makes login
//     mandatory: RAUTHY_ISSUER_URL, RAUTHY_CLIENT_ID and RAUTHY_REDIRECT_URI
//     are required (missing/blank fails startup, error names the variable,
//     "frontend: ..." convention); issuer and redirect must be http(s) URLs
//     with a host. RAUTHY_CLIENT_SECRET is optional (public PKCE client,
//     TASK-15 env.example) and is carried through unchanged. No defaults
//     are pinned for the RAUTHY values: they are deployment-specific and
//     no project doc fixes one. The PG_DSN check stays first; the existing
//     TASK-34.9 validations keep their order and messages.
//   - type authSession struct { auth *frontend.Auth } implements api.Session:
//     Identity(r) resolves the calc_session cookie through frontend.Auth,
//     maps frontend.Session{Sub,Name,Role} to api.Identity{Sub,Name,Role}
//     and translates frontend.ErrNoSession to api.ErrNoSession (errors.Is).
//     main wires api.Deps.Session = authSession{auth} and
//     api.Deps.Auth = auth.Handler().
//
// The adapter is tested against a real frontend.Auth with an in-memory
// store and a fake clock — no external IdP or service is needed.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/api"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/frontend"
)

const (
	testIssuer       = "https://idp.example/auth/v1"
	testClientID     = "calc-webui"
	testClientSecret = "dummy-client-secret"
	testRedirectURI  = "http://localhost:8080/auth/callback"
)

// withRauthy adds valid RAUTHY values to an env map (TASK-34.10: login is
// mandatory, so every loadConfig success case needs them). Keys already
// present in m keep their value, so explicit overrides win (F2).
func withRauthy(m map[string]string) map[string]string {
	out := make(map[string]string, len(m)+4)
	for k, v := range m {
		out[k] = v
	}
	for k, v := range map[string]string{
		"RAUTHY_ISSUER_URL":    testIssuer,
		"RAUTHY_CLIENT_ID":     testClientID,
		"RAUTHY_CLIENT_SECRET": testClientSecret,
		"RAUTHY_REDIRECT_URI":  testRedirectURI,
	} {
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return out
}

// --- loadConfig RAUTHY contract ----------------------------------------

func TestLoadConfigRequiresRauthy(t *testing.T) {
	for _, key := range []string{"RAUTHY_ISSUER_URL", "RAUTHY_CLIENT_ID", "RAUTHY_REDIRECT_URI"} {
		t.Run(key, func(t *testing.T) {
			vars := withRauthy(map[string]string{"PG_DSN": testDSN})
			delete(vars, key)
			_, err := loadConfig(envFrom(vars))
			if err == nil {
				t.Fatalf("loadConfig without %s = nil error, want an error (ADR-013 login is mandatory)", key)
			}
			if !strings.Contains(err.Error(), key) {
				t.Fatalf("error %q must name %s", err, key)
			}
		})
	}
}

func TestLoadConfigRauthyValues(t *testing.T) {
	cfg, err := loadConfig(envFrom(withRauthy(map[string]string{"PG_DSN": testDSN})))
	if err != nil {
		t.Fatalf("loadConfig = %v, want nil", err)
	}
	if cfg.rauthyIssuerURL != testIssuer || cfg.rauthyClientID != testClientID ||
		cfg.rauthyClientSecret != testClientSecret || cfg.rauthyRedirectURI != testRedirectURI {
		t.Fatalf("rauthy config = %+v, want the environment values", cfg)
	}
}

func TestLoadConfigRauthySecretOptional(t *testing.T) {
	vars := withRauthy(map[string]string{"PG_DSN": testDSN})
	vars["RAUTHY_CLIENT_SECRET"] = ""
	cfg, err := loadConfig(envFrom(vars))
	if err != nil {
		t.Fatalf("loadConfig without client secret = %v, want nil (public PKCE client)", err)
	}
	if cfg.rauthyClientSecret != "" {
		t.Fatalf("rauthyClientSecret = %q, want empty", cfg.rauthyClientSecret)
	}
}

func TestLoadConfigRejectsInvalidRauthyURLs(t *testing.T) {
	for _, tc := range []struct{ key, raw string }{
		{"RAUTHY_ISSUER_URL", "not a url"},
		{"RAUTHY_ISSUER_URL", "ftp://idp.example"},
		{"RAUTHY_ISSUER_URL", "http://"},
		{"RAUTHY_ISSUER_URL", "   "},
		{"RAUTHY_REDIRECT_URI", "not a url"},
		{"RAUTHY_REDIRECT_URI", "http://"},
		{"RAUTHY_REDIRECT_URI", "   "},
	} {
		t.Run(tc.key+"="+tc.raw, func(t *testing.T) {
			vars := withRauthy(map[string]string{"PG_DSN": testDSN})
			vars[tc.key] = tc.raw
			_, err := loadConfig(envFrom(vars))
			if err == nil {
				t.Fatalf("loadConfig with %s=%q = nil error, want an error", tc.key, tc.raw)
			}
		})
	}
}

// --- authSession adapter -----------------------------------------------

type cmdSessions struct {
	mu sync.Mutex
	m  map[string]frontend.Session
}

func (s *cmdSessions) Get(_ context.Context, id string) (frontend.Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	return sess, ok
}

func (s *cmdSessions) Put(_ context.Context, id string, sess frontend.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = sess
}

func (s *cmdSessions) Delete(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}

type cmdClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *cmdClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *cmdClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newCmdAuth(t *testing.T) (*frontend.Auth, *cmdSessions, *cmdClock) {
	t.Helper()
	store := &cmdSessions{m: make(map[string]frontend.Session)}
	clock := &cmdClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	auth, err := frontend.NewAuth(frontend.AuthConfig{
		IssuerURL:   testIssuer,
		ClientID:    testClientID,
		RedirectURI: testRedirectURI,
	}, frontend.AuthDeps{Sessions: store, Clock: clock})
	if err != nil {
		t.Fatalf("frontend.NewAuth = %v, want nil", err)
	}
	return auth, store, clock
}

func TestAuthSessionIdentity(t *testing.T) {
	auth, store, _ := newCmdAuth(t)
	store.Put(context.Background(), "sess-1", frontend.Session{
		Sub: "sub-123", Name: "Alice", Role: "admin",
		ExpiresAt: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC),
	})
	var s api.Session = authSession{auth: auth}

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(&http.Cookie{Name: frontend.SessionCookie, Value: "sess-1"})
	id, err := s.Identity(req)
	if err != nil {
		t.Fatalf("Identity with session = %v, want nil", err)
	}
	want := api.Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	if id != want {
		t.Fatalf("Identity = %+v, want %+v (sub, name and role must pass through)", id, want)
	}

	if _, err := s.Identity(httptest.NewRequest(http.MethodGet, "/api/session", nil)); !errors.Is(err, api.ErrNoSession) {
		t.Fatalf("Identity without cookie = %v, want api.ErrNoSession", err)
	}

	unknown := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	unknown.AddCookie(&http.Cookie{Name: frontend.SessionCookie, Value: "unknown"})
	if _, err := s.Identity(unknown); !errors.Is(err, api.ErrNoSession) {
		t.Fatalf("Identity with unknown session = %v, want api.ErrNoSession", err)
	}
}

func TestAuthSessionExpiry(t *testing.T) {
	auth, store, clock := newCmdAuth(t)
	store.Put(context.Background(), "sess-1", frontend.Session{
		Sub: "sub-123", Name: "Alice", Role: "user",
		ExpiresAt: clock.Now().Add(24 * time.Hour),
	})
	var s api.Session = authSession{auth: auth}
	clock.Advance(24*time.Hour + time.Second)
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(&http.Cookie{Name: frontend.SessionCookie, Value: "sess-1"})
	if _, err := s.Identity(req); !errors.Is(err, api.ErrNoSession) {
		t.Fatalf("Identity after expiry = %v, want api.ErrNoSession", err)
	}
}
