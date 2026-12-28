package frontend

// OIDC authorization-code flow with PKCE (S256) against the configured IdP
// (ADR-013, ADR-007 mechanics; SPECS FR-030, US-007; architecture 9 "tokens
// are not logged"). The authorization code, PKCE verifier, client secret,
// access token and ID token never appear in logs, error bodies or redirect
// URLs; the single spec-mandated exception is the ID token as id_token_hint
// on RP-initiated logout.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// SessionCookie names the browser cookie that carries the opaque session ID.
const SessionCookie = "calc_session"

// ErrNoSession reports that the request carries no valid session. It is
// matchable with errors.Is.
var ErrNoSession = errors.New("frontend: no session")

// AuthConfig is the IdP client configuration. ClientSecret is optional for a
// public PKCE client and is carried through unchanged.
type AuthConfig struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// Clock supplies the current time so expiry is testable.
type Clock interface {
	Now() time.Time
}

// Session is the authenticated identity resolved from the IdP, kept
// server-side. IDToken is retained only for the RP-initiated logout hint.
type Session struct {
	Sub       string
	Name      string
	Role      string
	IDToken   string
	ExpiresAt time.Time
}

// SessionStore stores server-side sessions keyed by the opaque cookie ID.
type SessionStore interface {
	Get(ctx context.Context, id string) (Session, bool)
	Put(ctx context.Context, id string, sess Session)
	Delete(ctx context.Context, id string)
}

// maxMemorySessions caps the number of simultaneously held server-side
// sessions (paladin F1: a memory DoS bound).
const maxMemorySessions = 4096

// MemoryStore is a concurrency-safe, self-cleaning in-memory SessionStore.
type MemoryStore struct {
	mu    sync.Mutex
	m     map[string]Session
	clock Clock
}

// NewMemoryStore returns an empty MemoryStore using the system clock.
func NewMemoryStore() *MemoryStore {
	return NewMemoryStoreWithClock(nil)
}

// NewMemoryStoreWithClock returns an empty MemoryStore using c for expiry
// checks; nil selects the system clock.
func NewMemoryStoreWithClock(c Clock) *MemoryStore {
	clock := c
	if clock == nil {
		clock = systemClock{}
	}
	return &MemoryStore{m: make(map[string]Session), clock: clock}
}

// Get returns the session stored under id. An expired session is deleted and
// reported as missing.
func (s *MemoryStore) Get(_ context.Context, id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	if !ok {
		return Session{}, false
	}
	if sess.ExpiresAt.Before(s.clock.Now()) {
		delete(s.m, id)
		return Session{}, false
	}
	return sess, true
}

// Put purges expired sessions, evicts the oldest live session when the map is
// at capacity, then stores sess under id.
func (s *MemoryStore) Put(_ context.Context, id string, sess Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	for k, e := range s.m {
		if e.ExpiresAt.Before(now) {
			delete(s.m, k)
		}
	}
	if len(s.m) >= maxMemorySessions {
		var oldest string
		for k, e := range s.m {
			if oldest == "" || e.ExpiresAt.Before(s.m[oldest].ExpiresAt) {
				oldest = k
			}
		}
		delete(s.m, oldest)
	}
	s.m[id] = sess
}

// Delete removes the session stored under id.
func (s *MemoryStore) Delete(_ context.Context, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}

// AuthDeps holds the injectable dependencies of Auth.
type AuthDeps struct {
	Sessions SessionStore // required
	Clock    Clock        // nil -> system clock
	Client   *http.Client // nil -> private client with a finite timeout
	Logger   *log.Logger  // nil -> discard
}

// Auth drives the OIDC/PKCE login flow and resolves sessions.
type Auth struct {
	cfg      AuthConfig
	sessions SessionStore
	clock    Clock
	client   *http.Client
	logger   *log.Logger

	mu      sync.Mutex
	pending map[string]pendingLogin
}

// pendingLogin is a single-use server-side login state.
type pendingLogin struct {
	nonce     string
	verifier  string
	expiresAt time.Time
}

// pendingTTL is the lifetime of a pending login (single-use, 10 min).
const pendingTTL = 10 * time.Minute

// maxPendingLogins caps the number of simultaneously held pending logins
// (paladin F1: a memory DoS bound on the open login route).
const maxPendingLogins = 1024

// sessionTTL is the server-side session lifetime (24 h).
const sessionTTL = 24 * time.Hour

// systemClock is the production clock.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// NewAuth validates cfg and returns an Auth. ClientSecret is optional.
func NewAuth(cfg AuthConfig, d AuthDeps) (*Auth, error) {
	if strings.TrimSpace(cfg.IssuerURL) == "" {
		return nil, errors.New("frontend: issuer URL is required")
	}
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, errors.New("frontend: client ID is required")
	}
	if strings.TrimSpace(cfg.RedirectURI) == "" {
		return nil, errors.New("frontend: redirect URI is required")
	}
	if err := validateAuthURL(cfg.IssuerURL); err != nil {
		return nil, err
	}
	if err := validateAuthURL(cfg.RedirectURI); err != nil {
		return nil, err
	}
	clock := d.Clock
	if clock == nil {
		clock = systemClock{}
	}
	client := d.Client
	if client == nil {
		// F4: a hung IdP must not pile up goroutines on the open login
		// route, so the default client carries a finite timeout rather than
		// reusing http.DefaultClient.
		client = &http.Client{Timeout: 10 * time.Second}
	}
	logger := d.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Auth{
		cfg:      cfg,
		sessions: d.Sessions,
		clock:    clock,
		client:   client,
		logger:   logger,
		pending:  make(map[string]pendingLogin),
	}, nil
}

// validateAuthURL rejects values that are not http(s) URLs with a host.
func validateAuthURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("frontend: must be an http(s) URL")
	}
	if u.Host == "" {
		return errors.New("frontend: must include a host")
	}
	return nil
}

// discoveryDoc is the subset of the OIDC discovery document the flow uses.
type discoveryDoc struct {
	authorizationEndpoint string
	tokenEndpoint         string
	userinfoEndpoint      string
	endSessionEndpoint    string
}

// fetchDiscovery GETs the IdP discovery document and returns its raw JSON.
func (a *Auth) fetchDiscovery(ctx context.Context) ([]byte, error) {
	u := strings.TrimSuffix(a.cfg.IssuerURL, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("frontend: discovery returned non-200")
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// discover fetches and parses the discovery document. authorization_endpoint,
// token_endpoint and userinfo_endpoint are required; end_session_endpoint is
// optional.
func (a *Auth) discover(ctx context.Context) (*discoveryDoc, error) {
	raw, err := a.fetchDiscovery(ctx)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	doc := &discoveryDoc{
		authorizationEndpoint: m["authorization_endpoint"],
		tokenEndpoint:         m["token_endpoint"],
		userinfoEndpoint:      m["userinfo_endpoint"],
		endSessionEndpoint:    m["end_session_endpoint"],
	}
	if doc.authorizationEndpoint == "" || doc.tokenEndpoint == "" || doc.userinfoEndpoint == "" {
		return nil, errors.New("frontend: incomplete discovery document")
	}
	return doc, nil
}

// Handler returns the auth routes: GET /auth/login, GET /auth/callback,
// GET+POST /auth/logout and GET /auth/discovery. Wrong methods answer 405 and
// unknown /auth/* paths 404 (net/http ServeMux semantics).
func (a *Auth) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/login", a.Login)
	mux.HandleFunc("GET /auth/callback", a.Callback)
	mux.HandleFunc("GET /auth/logout", a.Logout)
	mux.HandleFunc("POST /auth/logout", a.Logout)
	mux.HandleFunc("GET /auth/discovery", a.Discovery)
	return mux
}

// Login starts the authorization-code flow: it redirects to the discovered
// authorization endpoint with PKCE S256 and a server-side pending login.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	doc, err := a.discover(r.Context())
	if err != nil {
		a.logger.Printf("auth: login discovery failed")
		http.Error(w, "identity provider unavailable", http.StatusBadGateway)
		return
	}
	state, err := randomString(32)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	nonce, err := randomString(32)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	verifier, err := randomString(32)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	a.storePending(state, pendingLogin{
		nonce:     nonce,
		verifier:  verifier,
		expiresAt: a.clock.Now().Add(pendingTTL),
	})

	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", a.cfg.ClientID)
	q.Set("redirect_uri", a.cfg.RedirectURI)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", s256Challenge(verifier))
	q.Set("code_challenge_method", "S256")
	http.Redirect(w, r, doc.authorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

// Callback completes the authorization-code flow: it validates state and
// nonce, exchanges the code, resolves the userinfo claims and stores a
// server-side session.
func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	pending, ok := a.consumePending(state)
	if !ok {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}

	doc, err := a.discover(r.Context())
	if err != nil {
		a.logger.Printf("auth: callback discovery failed")
		http.Error(w, "identity provider unavailable", http.StatusBadGateway)
		return
	}

	access, idToken, err := a.exchangeCode(r.Context(), doc.tokenEndpoint, code, pending.verifier)
	if err != nil {
		a.logger.Printf("auth: token exchange failed")
		http.Error(w, "token exchange failed", http.StatusBadGateway)
		return
	}

	nonce, err := idTokenNonce(idToken)
	if err != nil || nonce != pending.nonce {
		http.Error(w, "invalid nonce", http.StatusBadRequest)
		return
	}

	sub, name, roles, err := a.userinfo(r.Context(), doc.userinfoEndpoint, access)
	if err != nil {
		a.logger.Printf("auth: userinfo failed")
		http.Error(w, "userinfo failed", http.StatusBadGateway)
		return
	}

	role := "user"
	for _, rl := range roles {
		if rl == "admin" {
			role = "admin"
			break
		}
	}

	sid, err := randomString(32)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	sess := Session{
		Sub:       sub,
		Name:      name,
		Role:      role,
		ExpiresAt: a.clock.Now().Add(sessionTTL),
	}
	sess.IDToken = idToken
	a.sessions.Put(r.Context(), sid, sess)
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL / time.Second),
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

// Logout ends the server-side session, expires the cookie and redirects to
// the IdP end-session endpoint (or "/" as fallback). The local session is
// invalidated regardless.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	var idTokenHint string
	if cookie, err := r.Cookie(SessionCookie); err == nil {
		if sess, ok := a.sessions.Get(r.Context(), cookie.Value); ok {
			idTokenHint = sess.IDToken
		}
		a.sessions.Delete(r.Context(), cookie.Value)
	}
	expireSessionCookie(w)

	doc, err := a.discover(r.Context())
	if err != nil || doc.endSessionEndpoint == "" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	q := url.Values{}
	q.Set("client_id", a.cfg.ClientID)
	q.Set("post_logout_redirect_uri", requestBaseURL(r))
	if idTokenHint != "" {
		q.Set("id_token_hint", idTokenHint)
	}
	http.Redirect(w, r, doc.endSessionEndpoint+"?"+q.Encode(), http.StatusFound)
}

// Discovery serves the upstream OIDC discovery document.
func (a *Auth) Discovery(w http.ResponseWriter, r *http.Request) {
	raw, err := a.fetchDiscovery(r.Context())
	if err != nil {
		a.logger.Printf("auth: discovery failed")
		http.Error(w, "identity provider unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// Identity resolves the calc_session cookie via the store. A missing cookie,
// an unknown ID or an expired session answers ErrNoSession.
func (a *Auth) Identity(r *http.Request) (Session, error) {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return Session{}, ErrNoSession
	}
	sess, ok := a.sessions.Get(r.Context(), cookie.Value)
	if !ok {
		return Session{}, ErrNoSession
	}
	if sess.ExpiresAt.Before(a.clock.Now()) {
		return Session{}, ErrNoSession
	}
	return sess, nil
}

// exchangeCode POSTs the authorization code to the token endpoint and returns
// the access token and ID token.
func (a *Auth) exchangeCode(ctx context.Context, tokenEndpoint, code, verifier string) (string, string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("client_id", a.cfg.ClientID)
	form.Set("redirect_uri", a.cfg.RedirectURI)
	if a.cfg.ClientSecret != "" {
		form.Set("client_secret", a.cfg.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("frontend: token endpoint returned non-200")
	}
	var body struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", "", err
	}
	if body.IDToken == "" {
		return "", "", errors.New("frontend: no id_token")
	}
	return body.AccessToken, body.IDToken, nil
}

// userinfo fetches the sub, name and roles claims with the bearer access
// token.
func (a *Auth) userinfo(ctx context.Context, endpoint, accessToken string) (string, string, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", nil, errors.New("frontend: userinfo returned non-200")
	}
	var body struct {
		Sub   string   `json:"sub"`
		Name  string   `json:"name"`
		Roles []string `json:"roles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", "", nil, err
	}
	return body.Sub, body.Name, body.Roles, nil
}

// idTokenNonce extracts the nonce claim from a three-part JWS payload. The
// signature is not verified (out of scope; transport is TLS + PKCE).
func idTokenNonce(idToken string) (string, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return "", errors.New("frontend: malformed id_token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", err
	}
	nonce, _ := claims["nonce"].(string)
	return nonce, nil
}

// storePending records a pending login under state, purging expired entries
// and evicting the oldest when the map is at capacity (paladin F1).
func (a *Auth) storePending(state string, p pendingLogin) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.purgePendingLocked(a.clock.Now())
	if len(a.pending) >= maxPendingLogins {
		var oldest string
		for s, e := range a.pending {
			if oldest == "" || e.expiresAt.Before(a.pending[oldest].expiresAt) {
				oldest = s
			}
		}
		delete(a.pending, oldest)
	}
	a.pending[state] = p
}

// purgePendingLocked removes expired pending logins. The caller must hold a.mu.
func (a *Auth) purgePendingLocked(now time.Time) {
	for state, p := range a.pending {
		if p.expiresAt.Before(now) {
			delete(a.pending, state)
		}
	}
}

// consumePending returns and removes the pending login for state, rejecting
// unknown, expired and replayed states. Expired entries are purged first.
func (a *Auth) consumePending(state string) (pendingLogin, bool) {
	a.mu.Lock()
	now := a.clock.Now()
	a.purgePendingLocked(now)
	p, ok := a.pending[state]
	if ok {
		delete(a.pending, state)
	}
	a.mu.Unlock()
	if !ok || p.expiresAt.Before(now) {
		return pendingLogin{}, false
	}
	return p, true
}

// expireSessionCookie writes the logout cookie with the login attributes and
// a literal Max-Age=-1 (net/http collapses MaxAge<0 to "Max-Age=0", so the
// header is written directly).
func expireSessionCookie(w http.ResponseWriter) {
	h := SessionCookie + "=; Path=/; HttpOnly; SameSite=Lax; Max-Age=-1; Expires=" +
		time.Unix(1, 0).UTC().Format(http.TimeFormat)
	w.Header().Add("Set-Cookie", h)
}

// requestBaseURL returns the absolute URL of "/" on the request host. The
// scheme comes from X-Forwarded-Proto, else TLS, else http.
func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if xf := r.Header.Get("X-Forwarded-Proto"); xf != "" {
		scheme = xf
	} else if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/"
}

// s256Challenge returns the base64url SHA-256 PKCE challenge of verifier.
func s256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// randomString returns n crypto-random bytes as a base64url string.
func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
