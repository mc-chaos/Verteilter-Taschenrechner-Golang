package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sync"
	"testing"
)

// memStore is a minimal in-memory SessionStore for the tests.
type memStore struct {
	mu       sync.Mutex
	sessions map[string]Session
}

func newMemStore() *memStore {
	return &memStore{sessions: make(map[string]Session)}
}

func (s *memStore) Get(_ context.Context, id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	return sess, ok
}

func (s *memStore) Put(_ context.Context, id string, sess Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = sess
}

func (s *memStore) Delete(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

// verifierCharset is the RFC 7636 unreserved set for a code verifier.
var verifierCharset = regexp.MustCompile(`^[A-Za-z0-9\-._~]+$`)

func TestNewPKCE(t *testing.T) {
	verifier, challenge, err := NewPKCE()
	if err != nil {
		t.Fatalf("NewPKCE() returned error: %v", err)
	}

	t.Run("verifier length and charset", func(t *testing.T) {
		if n := len(verifier); n < 43 || n > 128 {
			t.Errorf("verifier length = %d, want 43..128", n)
		}
		if !verifierCharset.MatchString(verifier) {
			t.Errorf("verifier %q contains characters outside the allowed set", verifier)
		}
	})

	t.Run("challenge is unpadded base64url of sha256", func(t *testing.T) {
		sum := sha256.Sum256([]byte(verifier))
		want := base64.RawURLEncoding.EncodeToString(sum[:])
		if challenge != want {
			t.Errorf("challenge = %q, want %q", challenge, want)
		}
		if regexp.MustCompile(`=`).MatchString(challenge) {
			t.Errorf("challenge %q is padded, want no padding", challenge)
		}
	})

	t.Run("two calls differ", func(t *testing.T) {
		v2, c2, err := NewPKCE()
		if err != nil {
			t.Fatalf("second NewPKCE() returned error: %v", err)
		}
		if v2 == verifier {
			t.Error("two calls produced the same verifier")
		}
		if c2 == challenge {
			t.Error("two calls produced the same challenge")
		}
	})
}

func TestAuthURL(t *testing.T) {
	const (
		baseURL     = "https://idp.example.test/auth/v1/authorize"
		clientID    = "calc-frontend"
		redirectURI = "https://calc.example.test/auth/callback"
		state       = "state-123"
		challenge   = "challenge-abc"
	)

	got := AuthURL(baseURL, clientID, redirectURI, state, challenge)

	if len(got) < len(baseURL) || got[:len(baseURL)] != baseURL {
		t.Errorf("AuthURL() = %q, want it to start with base URL %q", got, baseURL)
	}

	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("AuthURL() is not a valid URL: %v", err)
	}
	q := u.Query()

	want := map[string]string{
		"response_type":         "code",
		"client_id":             clientID,
		"redirect_uri":          redirectURI,
		"state":                 state,
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	}
	for key, value := range want {
		if got := q.Get(key); got != value {
			t.Errorf("query %q = %q, want %q", key, got, value)
		}
	}
}

func TestMiddleware_NoCookie(t *testing.T) {
	store := newMemStore()
	called := false
	handler := Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}), store)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/history", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if called {
		t.Error("handler was called without a session cookie")
	}
}

func TestMiddleware_ValidSession(t *testing.T) {
	store := newMemStore()
	want := Session{Sub: "sub-1", Name: "Ada", Role: "user"}
	store.Put(context.Background(), "sess-1", want)

	var seen Session
	var ok bool
	handler := Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen, ok = SessionFrom(r.Context())
	}), store)

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !ok {
		t.Fatal("SessionFrom(ctx) reported no session")
	}
	if seen != want {
		t.Errorf("SessionFrom(ctx) = %+v, want %+v", seen, want)
	}
}

func TestMiddleware_UnknownSession(t *testing.T) {
	store := newMemStore()
	called := false
	handler := Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}), store)

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "does-not-exist"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if called {
		t.Error("handler was called with an unknown session ID")
	}
}

// roleChain composes middleware and role check, the way a real route would.
func roleChain(store SessionStore, roles ...string) http.Handler {
	return Middleware(RequireRole(roles...)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})), store)
}

func TestRequireRole_UserForbidden(t *testing.T) {
	store := newMemStore()
	store.Put(context.Background(), "sess-1", Session{Sub: "sub-1", Name: "Ada", Role: "user"})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	roleChain(store, "admin").ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestRequireRole_AdminAllowed(t *testing.T) {
	store := newMemStore()
	store.Put(context.Background(), "sess-1", Session{Sub: "sub-1", Name: "Root", Role: "admin"})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	roleChain(store, "admin").ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequireRole_NoSession(t *testing.T) {
	store := newMemStore()

	req := httptest.NewRequest(http.MethodGet, "/api/admin/history", nil)
	rec := httptest.NewRecorder()
	roleChain(store, "admin").ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestOptionalSession_NoCookie(t *testing.T) {
	store := newMemStore()
	called := false
	var ok bool
	handler := OptionalSession(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		_, ok = SessionFrom(r.Context())
	}), store)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/history", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !called {
		t.Error("handler was not called without a session cookie")
	}
	if ok {
		t.Error("SessionFrom(ctx) reported a session without a cookie")
	}
}

func TestOptionalSession_ValidSession(t *testing.T) {
	store := newMemStore()
	want := Session{Sub: "sub-1", Name: "Ada", Role: "user"}
	store.Put(context.Background(), "sess-1", want)

	var seen Session
	var ok bool
	handler := OptionalSession(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen, ok = SessionFrom(r.Context())
	}), store)

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !ok {
		t.Fatal("SessionFrom(ctx) reported no session for a valid cookie")
	}
	if seen != want {
		t.Errorf("SessionFrom(ctx) = %+v, want %+v", seen, want)
	}
}

func TestOptionalSession_UnknownSession(t *testing.T) {
	store := newMemStore()
	called := false
	var ok bool
	handler := OptionalSession(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		_, ok = SessionFrom(r.Context())
	}), store)

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "does-not-exist"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d (OptionalSession must not reject)", rec.Code, http.StatusOK)
	}
	if !called {
		t.Error("handler was not called for an unknown session ID")
	}
	if ok {
		t.Error("SessionFrom(ctx) reported a session for an unknown session ID")
	}
}
