package frontend

// Round-2 contract tests for TASK-34.10 (paladin findings F1 and F4;
// ADR-013 open login route, architecture 9). Implemented by smith; the
// pinned seams extend auth_test.go without weakening any round-1 assertion:
//
//   - const maxPendingLogins = 1024   // cap on simultaneously held pending logins
//   - const maxMemorySessions = 4096  // cap on simultaneously held sessions
//   - func NewMemoryStoreWithClock(c Clock) *MemoryStore
//     // injectable clock for expiry tests; nil selects the system clock.
//     // NewMemoryStore() keeps its signature and uses the system clock.
//   - NewAuth with AuthDeps.Client == nil installs a private *http.Client
//     with a finite timeout: 0 < Timeout <= 30 s (10 s is the suggested
//     value). http.DefaultClient is neither reused nor mutated. An injected
//     Client is carried through unchanged.
//
// Pinned behavior:
//
//   - F1 pending logins: Login and Callback purge expired pending entries
//     before storing/consuming. The pending map never holds more than
//     maxPendingLogins entries; when full of live entries the oldest is
//     evicted (smallest spec-conformant choice) and Login still answers 302.
//     Evicted or expired states fail the callback with "invalid state"
//     (round-1 contract unchanged).
//   - F1 MemoryStore: Get returns !ok for an expired session and deletes it;
//     Put purges expired entries before storing. The map never holds more
//     than maxMemorySessions entries (oldest evicted when full; smallest
//     spec-conformant choice). Auth.Identity keeps its own expiry check.
//   - F4: the default client timeout bounds discovery, token and userinfo
//     calls so a hung IdP cannot pile up goroutines on the open login route.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// pendingCount reads the pending map under the Auth mutex.
func pendingCount(a *Auth) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.pending)
}

// memoryCount reads the MemoryStore map under its mutex.
func memoryCount(s *MemoryStore) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

// doLogin issues one GET /auth/login and requires the 302 answer.
func doLogin(t *testing.T, rig *authRig) {
	t.Helper()
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	if rec.Result().StatusCode != http.StatusFound {
		t.Fatalf("login status = %d, want 302 (body %s)", rec.Result().StatusCode, readBody(t, rec.Result()))
	}
}

// --- F1: bounded pending logins ----------------------------------------

func TestPendingLoginsPurgedOnLogin(t *testing.T) {
	rig := newAuthRig(t, nil)
	for i := 0; i < 5; i++ {
		doLogin(t, rig)
	}
	if got := pendingCount(rig.auth); got != 5 {
		t.Fatalf("pending after 5 logins = %d, want 5", got)
	}
	rig.clock.Advance(pendingTTL + time.Second)
	doLogin(t, rig)
	if got := pendingCount(rig.auth); got != 1 {
		t.Fatalf("pending after expiry + new login = %d, want 1 (expired entries purged on login)", got)
	}
}

func TestPendingLoginsPurgedOnCallback(t *testing.T) {
	rig := newAuthRig(t, nil)
	beginLogin(t, rig)
	beginLogin(t, rig)
	rig.clock.Advance(pendingTTL + time.Second)
	q := beginLogin(t, rig)
	resp := doCallback(t, rig, q)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d, want 302 (body %s)", resp.StatusCode, readBody(t, resp))
	}
	if got := pendingCount(rig.auth); got != 0 {
		t.Fatalf("pending after callback = %d, want 0 (consumed state plus purged expired entries)", got)
	}
}

func TestPendingLoginsCapped(t *testing.T) {
	rig := newAuthRig(t, nil)
	for i := 0; i < maxPendingLogins+50; i++ {
		doLogin(t, rig)
	}
	if got := pendingCount(rig.auth); got > maxPendingLogins {
		t.Fatalf("pending = %d, want <= maxPendingLogins (%d)", got, maxPendingLogins)
	}
	// The cap must not break the open login route.
	doLogin(t, rig)
	if got := pendingCount(rig.auth); got > maxPendingLogins {
		t.Fatalf("pending after one more login = %d, want <= %d", got, maxPendingLogins)
	}
}

// --- F1: bounded, self-cleaning MemoryStore ----------------------------

func TestMemoryStoreGetDropsExpired(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	s := NewMemoryStoreWithClock(clock)
	s.Put(context.Background(), "sess-1", Session{Sub: "sub-123", ExpiresAt: clock.Now().Add(time.Hour)})
	if _, ok := s.Get(context.Background(), "sess-1"); !ok {
		t.Fatal("live session must be returned")
	}
	clock.Advance(2 * time.Hour)
	if _, ok := s.Get(context.Background(), "sess-1"); ok {
		t.Fatal("expired session must not be returned")
	}
	if got := memoryCount(s); got != 0 {
		t.Fatalf("map size after expired Get = %d, want 0 (expired entry deleted)", got)
	}
}

func TestMemoryStorePutPurgesExpired(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	s := NewMemoryStoreWithClock(clock)
	s.Put(context.Background(), "old", Session{Sub: "sub-123", ExpiresAt: clock.Now().Add(time.Hour)})
	clock.Advance(2 * time.Hour)
	s.Put(context.Background(), "new", Session{Sub: "sub-456", ExpiresAt: clock.Now().Add(time.Hour)})
	if got := memoryCount(s); got != 1 {
		t.Fatalf("map size after Put = %d, want 1 (expired entry purged)", got)
	}
	if _, ok := s.Get(context.Background(), "old"); ok {
		t.Fatal("expired entry must be gone")
	}
	if _, ok := s.Get(context.Background(), "new"); !ok {
		t.Fatal("live entry must survive")
	}
}

func TestMemoryStoreCapped(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	s := NewMemoryStoreWithClock(clock)
	for i := 0; i < maxMemorySessions+50; i++ {
		s.Put(context.Background(), fmt.Sprintf("sess-%d", i), Session{
			Sub:       "sub-123",
			ExpiresAt: clock.Now().Add(24 * time.Hour),
		})
	}
	if got := memoryCount(s); got > maxMemorySessions {
		t.Fatalf("map size = %d, want <= maxMemorySessions (%d)", got, maxMemorySessions)
	}
}

func TestNewMemoryStoreKeepsSignature(t *testing.T) {
	s := NewMemoryStore()
	s.Put(context.Background(), "sess-1", Session{Sub: "sub-123", ExpiresAt: time.Now().Add(time.Hour)})
	if _, ok := s.Get(context.Background(), "sess-1"); !ok {
		t.Fatal("NewMemoryStore() must keep working with the system clock")
	}
}

// --- F4: default HTTP client timeout -----------------------------------

func TestNewAuthDefaultClientTimeout(t *testing.T) {
	cfg := AuthConfig{
		IssuerURL:   "https://idp.example/auth/v1",
		ClientID:    "calc-webui",
		RedirectURI: "http://localhost:8080/auth/callback",
	}
	a, err := NewAuth(cfg, AuthDeps{Sessions: newFakeSessions()})
	if err != nil {
		t.Fatalf("NewAuth = %v, want nil", err)
	}
	if a.client == nil {
		t.Fatal("NewAuth must install a client when AuthDeps.Client is nil")
	}
	if a.client.Timeout <= 0 || a.client.Timeout > 30*time.Second {
		t.Fatalf("default client Timeout = %v, want 0 < Timeout <= 30s", a.client.Timeout)
	}
	if a.client == http.DefaultClient {
		t.Fatal("the default client must be private, not http.DefaultClient")
	}
	if http.DefaultClient.Timeout != 0 {
		t.Fatal("http.DefaultClient must not be mutated")
	}
	injected := &http.Client{Timeout: 5 * time.Second}
	b, err := NewAuth(cfg, AuthDeps{Sessions: newFakeSessions(), Client: injected})
	if err != nil {
		t.Fatalf("NewAuth with injected client = %v, want nil", err)
	}
	if b.client != injected {
		t.Fatal("an injected client must be carried through unchanged")
	}
}
