// Package auth provides the OIDC/PKCE helpers and the session middleware of
// the frontend.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"sync"
)

// SessionCookie is the name of the browser cookie that carries the session ID.
const SessionCookie = "calc_session"

// Session is the authenticated user as resolved from a session store.
type Session struct {
	Sub  string
	Name string
	Role string
	// IDToken is the OpenID Connect ID token from the token response. It is
	// kept server-side only and never written to the browser cookie.
	IDToken string
}

// SessionStore keeps sessions by ID.
type SessionStore interface {
	Get(ctx context.Context, id string) (Session, bool)
	Put(ctx context.Context, id string, sess Session)
	Delete(ctx context.Context, id string)
}

// MemoryStore is a concurrency-safe in-memory SessionStore.
type MemoryStore struct {
	mu       sync.Mutex
	sessions map[string]Session
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{sessions: make(map[string]Session)}
}

// Get returns the session stored under id.
func (s *MemoryStore) Get(_ context.Context, id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	return sess, ok
}

// Put stores sess under id.
func (s *MemoryStore) Put(_ context.Context, id string, sess Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = sess
}

// Delete removes the session stored under id.
func (s *MemoryStore) Delete(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

type sessionKey struct{}

type resolvedKey struct{}

// SessionFrom returns the session placed in ctx by Middleware or
// OptionalSession.
func SessionFrom(ctx context.Context) (Session, bool) {
	sess, ok := ctx.Value(sessionKey{}).(Session)
	return sess, ok
}

// SessionResolved reports whether a session middleware (Middleware or
// OptionalSession) handled the request. Callers that must distinguish a
// missing session from an unresolved one use it: the API enforces a login
// only when a session source is actually wired in front of it.
func SessionResolved(ctx context.Context) bool {
	resolved, _ := ctx.Value(resolvedKey{}).(bool)
	return resolved
}

func withResolved(ctx context.Context) context.Context {
	return context.WithValue(ctx, resolvedKey{}, true)
}

// Middleware resolves the session cookie and puts the session into the
// request context. Requests without a valid session receive 401.
func Middleware(next http.Handler, store SessionStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(withResolved(r.Context()))
		cookie, err := r.Cookie(SessionCookie)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		sess, ok := store.Get(r.Context(), cookie.Value)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OptionalSession resolves the session cookie if present and puts the session
// into the request context. Unlike Middleware it never rejects: a missing or
// unknown session simply passes the request on without a session in the
// context.
func OptionalSession(next http.Handler, store SessionStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(withResolved(r.Context()))
		cookie, err := r.Cookie(SessionCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		sess, ok := store.Get(r.Context(), cookie.Value)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireRole allows the request only if its session has one of roles.
// It answers 401 without a session and 403 for a wrong role. It must run
// after Middleware.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess, ok := SessionFrom(r.Context())
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if _, ok := allowed[sess.Role]; !ok {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NewPKCE returns a code verifier and its S256 challenge (RFC 7636).
func NewPKCE() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// AuthURL builds the authorization endpoint URL for the code flow with PKCE.
func AuthURL(baseURL, clientID, redirectURI, state, challenge string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return baseURL
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}
