package frontend

// Contract tests for the OIDC/PKCE auth of the frontend (TASK-34.10;
// ADR-013, ADR-007 mechanics; SPECS FR-030, US-007; architecture 9 "tokens
// are not logged"). Implemented by smith in internal/frontend; the pinned
// seam is:
//
//   - const SessionCookie = "calc_session"
//   - var ErrNoSession = errors.New(...)        // matchable with errors.Is
//   - type AuthConfig struct { IssuerURL, ClientID, ClientSecret, RedirectURI string }
//   - type Clock interface { Now() time.Time }
//   - type Session struct {
//         Sub, Name, Role, IDToken string
//         ExpiresAt                time.Time
//     }
//   - type SessionStore interface {
//         Get(ctx context.Context, id string) (Session, bool)
//         Put(ctx context.Context, id string, sess Session)
//         Delete(ctx context.Context, id string)
//     }
//   - func NewMemoryStore() *MemoryStore        // concurrency-safe default
//   - type AuthDeps struct {
//         Sessions SessionStore                // required
//         Clock    Clock                       // nil -> system clock
//         Client   *http.Client                // nil -> http.DefaultClient
//         Logger   *log.Logger                 // nil -> discard
//     }
//   - func NewAuth(cfg AuthConfig, d AuthDeps) (*Auth, error)
//   - func (a *Auth) Login(w http.ResponseWriter, r *http.Request)
//   - func (a *Auth) Callback(w http.ResponseWriter, r *http.Request)
//   - func (a *Auth) Logout(w http.ResponseWriter, r *http.Request)
//   - func (a *Auth) Identity(r *http.Request) (Session, error)
//   - func (a *Auth) Handler() http.Handler
//
// Pinned behavior (ADR-013 + the proven TASK-15/16/17 flow mechanics):
//
//   - NewAuth rejects a missing/blank IssuerURL, ClientID or RedirectURI and
//     non-http(s) URLs without a host. ClientSecret is optional (public PKCE
//     client, TASK-15 env.example); when set it is sent in the token exchange.
//   - Discovery: server-to-server GET TrimSuffix(IssuerURL,"/") +
//     "/.well-known/openid-configuration". The document must carry
//     authorization_endpoint, token_endpoint and userinfo_endpoint;
//     end_session_endpoint is optional. No internal-issuer variable is
//     required by TASK-34.10, so none is pinned.
//   - GET /auth/login: 302 to the discovered authorization_endpoint with
//     response_type=code, client_id, redirect_uri, state, nonce,
//     code_challenge and code_challenge_method=S256. State, nonce and the
//     PKCE verifier are kept server-side (pending login, TTL 10 min,
//     single-use); no state cookie is pinned. The redirect URL carries the
//     challenge, never the verifier, and never tokens or the client secret.
//   - GET /auth/callback?code&state: validates state against the pending
//     login (missing/unknown/tampered/expired/replayed state -> 400
//     "invalid state"; missing code -> 400 "missing code"), consumes the
//     pending login exactly once, exchanges the code at the token_endpoint
//     (form: grant_type=authorization_code, code, code_verifier, client_id,
//     redirect_uri, client_secret when configured) and verifies
//     S256(code_verifier) == the login challenge on the IdP side. The
//     id_token is a three-part JWS whose base64url JSON payload carries the
//     nonce; the payload nonce must equal the login nonce (mismatch -> 400
//     "invalid nonce"). Signature verification against JWKS is not required
//     by any project doc and is deliberately out of scope (smallest
//     spec-conformant choice; transport is TLS + PKCE). Claims sub, name and
//     roles come from the userinfo_endpoint with "Bearer <access_token>"
//     (proven TASK-15 mechanics). Role is "admin" when roles contains
//     "admin", else "user". IdP failures answer 502 with
//     "identity provider unavailable" (discovery), "token exchange failed"
//     (exchange, including a missing id_token) or "userinfo failed".
//   - Success stores a server-side Session (Sub, Name, Role, IDToken kept
//     server-side only, ExpiresAt = now + 24 h) under a fresh opaque random
//     ID and answers 302 to "/". The calc_session cookie carries only that
//     ID: Path=/, HttpOnly, SameSite=Lax, MaxAge=86400. Secure is NOT set:
//     rest.yaml pins the local deployment to http://localhost:8080, so a
//     Secure cookie would break the documented deployment (smallest
//     spec-conformant choice).
//   - Identity(r): resolves the calc_session cookie via the store; missing
//     cookie, unknown ID or ExpiresAt before Clock.Now() answer ErrNoSession.
//   - GET and POST /auth/logout: delete the server-side session, expire the
//     cookie (Path=/, HttpOnly, SameSite=Lax, MaxAge=-1, Expires in the
//     past) and answer 302. With a discovered end_session_endpoint the
//     Location is that endpoint plus client_id, id_token_hint (the stored
//     ID token, when present) and post_logout_redirect_uri = the absolute
//     URL of "/" on the request host (scheme from X-Forwarded-Proto, else
//     TLS, else http). Without end_session_endpoint, on discovery failure
//     or without a session the fallback Location is "/"; the local session
//     is invalidated either way.
//   - Handler() serves GET /auth/login, GET /auth/callback, GET+POST
//     /auth/logout and GET /auth/discovery; wrong methods answer 405,
//     unknown /auth/* paths 404. GET /auth/discovery is the open discovery
//     route of ADR-013: it answers 200 application/json with the upstream
//     discovery document, or 502 "identity provider unavailable".
//   - Tokens (access token, ID token, authorization code), the code verifier
//     and the client secret never appear in logs, error bodies or redirect
//     URLs — with the single spec-mandated exception that the ID token is
//     the id_token_hint of the end-session redirect (OIDC RP-initiated
//     logout, TASK-17). Error bodies are the exact plain-text strings above
//     (http.Error convention).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- fakes -------------------------------------------------------------

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeSessions struct {
	mu      sync.Mutex
	m       map[string]Session
	puts    int
	deletes int
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{m: make(map[string]Session)}
}

func (f *fakeSessions) Get(_ context.Context, id string) (Session, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.m[id]
	return s, ok
}

func (f *fakeSessions) Put(_ context.Context, id string, s Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	f.m[id] = s
}

func (f *fakeSessions) Delete(_ context.Context, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes++
	delete(f.m, id)
}

func (f *fakeSessions) snapshot() map[string]Session {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]Session, len(f.m))
	for k, v := range f.m {
		out[k] = v
	}
	return out
}

// fakeIDP is an in-memory OIDC provider: discovery, authorize, token,
// userinfo and end-session endpoints under the issuer path /auth/v1.
type fakeIDP struct {
	srv *httptest.Server

	clientID     string
	clientSecret string
	redirectURI  string

	mu             sync.Mutex
	sub            string
	name           string
	roles          []string
	omitEndSession bool
	wrongNonce     bool
	omitIDToken    bool
	failDiscovery  bool
	failToken      bool
	failUserinfo   bool
	seq            int
	codes          map[string]idpCode
	authzQueries   []url.Values
	tokenForms     []url.Values
	endSessionQ    []url.Values
	userinfoAuthz  []string
	lastAccessTok  string
}

type idpCode struct {
	state     string
	nonce     string
	challenge string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	idp := &fakeIDP{
		clientID:     "calc-webui",
		clientSecret: "dummy-client-secret",
		redirectURI:  "http://localhost:8080/auth/callback",
		sub:          "sub-123",
		name:         "Alice",
		roles:        []string{"user"},
		codes:        make(map[string]idpCode),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/v1/.well-known/openid-configuration", idp.discovery)
	mux.HandleFunc("GET /auth/v1/authorize", idp.authorize)
	mux.HandleFunc("POST /auth/v1/token", idp.token)
	mux.HandleFunc("GET /auth/v1/userinfo", idp.userinfo)
	mux.HandleFunc("GET /auth/v1/end-session", idp.endSession)
	idp.srv = httptest.NewServer(mux)
	t.Cleanup(idp.srv.Close)
	return idp
}

func (f *fakeIDP) issuer() string { return f.srv.URL + "/auth/v1" }

func (f *fakeIDP) endpoint(name string) string { return f.issuer() + "/" + name }

func (f *fakeIDP) discovery(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	fail := f.failDiscovery
	f.mu.Unlock()
	if fail {
		http.Error(w, "discovery down", http.StatusInternalServerError)
		return
	}
	doc := map[string]string{
		"issuer":                 f.issuer(),
		"authorization_endpoint": f.endpoint("authorize"),
		"token_endpoint":         f.endpoint("token"),
		"userinfo_endpoint":      f.endpoint("userinfo"),
	}
	f.mu.Lock()
	if !f.omitEndSession {
		doc["end_session_endpoint"] = f.endpoint("end-session")
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (f *fakeIDP) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f.mu.Lock()
	f.authzQueries = append(f.authzQueries, q)
	f.seq++
	code := fmt.Sprintf("code-%d", f.seq)
	f.codes[code] = idpCode{
		state:     q.Get("state"),
		nonce:     q.Get("nonce"),
		challenge: q.Get("code_challenge"),
	}
	f.mu.Unlock()
	cb, err := url.Parse(f.redirectURI)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusInternalServerError)
		return
	}
	cq := cb.Query()
	cq.Set("code", code)
	cq.Set("state", q.Get("state"))
	cb.RawQuery = cq.Encode()
	http.Redirect(w, r, cb.String(), http.StatusFound)
}

func (f *fakeIDP) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	form := r.PostForm
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenForms = append(f.tokenForms, form)
	if f.failToken {
		http.Error(w, "token down", http.StatusInternalServerError)
		return
	}
	code := form.Get("code")
	bound, ok := f.codes[code]
	if !ok || form.Get("grant_type") != "authorization_code" {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != bound.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	if form.Get("client_id") != f.clientID || form.Get("redirect_uri") != f.redirectURI {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusBadRequest)
		return
	}
	if f.clientSecret != "" && form.Get("client_secret") != f.clientSecret {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusBadRequest)
		return
	}
	nonce := bound.nonce
	if f.wrongNonce {
		nonce = "wrong-nonce"
	}
	f.seq++
	access := fmt.Sprintf("access-token-%d", f.seq)
	f.lastAccessTok = access
	resp := map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   3600,
	}
	if !f.omitIDToken {
		resp["id_token"] = unsignedJWT(map[string]any{
			"iss":   f.issuer(),
			"sub":   f.sub,
			"aud":   f.clientID,
			"nonce": nonce,
			"iat":   1766923200,
			"exp":   1766926800,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (f *fakeIDP) userinfo(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userinfoAuthz = append(f.userinfoAuthz, r.Header.Get("Authorization"))
	if f.failUserinfo {
		http.Error(w, "userinfo down", http.StatusInternalServerError)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+f.lastAccessTok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"sub":   f.sub,
		"name":  f.name,
		"roles": f.roles,
	})
}

func (f *fakeIDP) endSession(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.endSessionQ = append(f.endSessionQ, r.URL.Query())
	f.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (f *fakeIDP) lastAuthz(t *testing.T) url.Values {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.authzQueries) == 0 {
		t.Fatal("IdP saw no authorize request")
	}
	return f.authzQueries[len(f.authzQueries)-1]
}

func (f *fakeIDP) lastTokenForm(t *testing.T) url.Values {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.tokenForms) == 0 {
		t.Fatal("IdP saw no token request")
	}
	return f.tokenForms[len(f.tokenForms)-1]
}

// unsignedJWT builds a three-part JWS with a base64url JSON payload. The
// signature is a placeholder: the pinned contract parses the payload and
// does not verify signatures (see header).
func unsignedJWT(claims map[string]any) string {
	header, _ := json.Marshal(map[string]string{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	return base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload) + ".test-signature"
}

// --- rig ---------------------------------------------------------------

type authRig struct {
	auth  *Auth
	h     http.Handler
	idp   *fakeIDP
	store *fakeSessions
	clock *fakeClock
	logs  *bytes.Buffer
}

func newAuthRig(t *testing.T, tune func(*fakeIDP)) *authRig {
	t.Helper()
	idp := newFakeIDP(t)
	if tune != nil {
		tune(idp)
	}
	store := newFakeSessions()
	clock := &fakeClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	auth, err := NewAuth(AuthConfig{
		IssuerURL:    idp.issuer(),
		ClientID:     idp.clientID,
		ClientSecret: idp.clientSecret, // dummy fixture, not a real secret
		RedirectURI:  idp.redirectURI,
	}, AuthDeps{
		Sessions: store,
		Clock:    clock,
		Client:   idp.srv.Client(),
		Logger:   log.New(&logs, "", 0),
	})
	if err != nil {
		t.Fatalf("NewAuth = %v, want nil", err)
	}
	return &authRig{auth: auth, h: auth.Handler(), idp: idp, store: store, clock: clock, logs: &logs}
}

// beginLogin drives GET /auth/login and the IdP authorize redirect and
// returns the callback query (code, state) the IdP produced.
func beginLogin(t *testing.T, rig *authRig) url.Values {
	t.Helper()
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	resp := rec.Result()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d, want 302 (body %s)", resp.StatusCode, readBody(t, resp))
	}
	loc := resp.Header.Get("Location")
	// The IdP answers with a 302 to the callback URI; keep that response
	// instead of following the redirect into the callback host (F1).
	noRedirect := *rig.idp.srv.Client()
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	azResp, err := noRedirect.Get(loc)
	if err != nil {
		t.Fatalf("GET authorize %q: %v", loc, err)
	}
	defer func() { _ = azResp.Body.Close() }()
	if azResp.StatusCode != http.StatusFound {
		t.Fatalf("authorize status = %d, want 302", azResp.StatusCode)
	}
	cb, err := url.Parse(azResp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("authorize Location is no URL: %v", err)
	}
	return cb.Query()
}

func doCallback(t *testing.T, rig *authRig, q url.Values) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/callback?"+q.Encode(), nil))
	return rec.Result()
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func sessionCookie(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == SessionCookie {
			return c
		}
	}
	t.Fatalf("response has no %s cookie", SessionCookie)
	return nil
}

// loginOK runs the full happy flow and returns the callback response.
func loginOK(t *testing.T, rig *authRig) *http.Response {
	t.Helper()
	q := beginLogin(t, rig)
	resp := doCallback(t, rig, q)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d, want 302 (body %s)", resp.StatusCode, readBody(t, resp))
	}
	return resp
}

func wantPlainError(t *testing.T, resp *http.Response, status int, detail string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("status = %d, want %d (body %s)", resp.StatusCode, status, readBody(t, resp))
	}
	if got := strings.TrimSpace(readBody(t, resp)); got != detail {
		t.Fatalf("error body = %q, want %q", got, detail)
	}
}

// --- config ------------------------------------------------------------

func TestNewAuthRejectsInvalidConfig(t *testing.T) {
	valid := AuthConfig{
		IssuerURL:   "https://idp.example/auth/v1",
		ClientID:    "calc-webui",
		RedirectURI: "http://localhost:8080/auth/callback",
	}
	for _, tc := range []struct {
		name   string
		mutate func(*AuthConfig)
	}{
		{"missing issuer", func(c *AuthConfig) { c.IssuerURL = "" }},
		{"missing client id", func(c *AuthConfig) { c.ClientID = "" }},
		{"missing redirect", func(c *AuthConfig) { c.RedirectURI = "" }},
		{"issuer not a URL", func(c *AuthConfig) { c.IssuerURL = "not a url" }},
		{"issuer wrong scheme", func(c *AuthConfig) { c.IssuerURL = "ftp://idp.example" }},
		{"issuer without host", func(c *AuthConfig) { c.IssuerURL = "http://" }},
		{"redirect not a URL", func(c *AuthConfig) { c.RedirectURI = "not a url" }},
		{"redirect without host", func(c *AuthConfig) { c.RedirectURI = "http://" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if _, err := NewAuth(cfg, AuthDeps{Sessions: newFakeSessions()}); err == nil {
				t.Fatalf("NewAuth(%+v) = nil error, want an error", cfg)
			}
		})
	}
	if _, err := NewAuth(valid, AuthDeps{Sessions: newFakeSessions()}); err != nil {
		t.Fatalf("NewAuth without client secret = %v, want nil (public PKCE client)", err)
	}
}

// --- login -------------------------------------------------------------

func TestLoginRedirectPKCES256(t *testing.T) {
	rig := newAuthRig(t, nil)
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	resp := rec.Result()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login status = %d, want 302 (body %s)", resp.StatusCode, readBody(t, resp))
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("login Location is no URL: %v", err)
	}
	if loc.Scheme+"://"+loc.Host+loc.Path != rig.idp.endpoint("authorize") {
		t.Fatalf("Location = %q, want the discovered authorize endpoint %q", loc, rig.idp.endpoint("authorize"))
	}
	q := loc.Query()
	for _, tc := range []struct{ key, want string }{
		{"response_type", "code"},
		{"client_id", rig.idp.clientID},
		{"redirect_uri", rig.idp.redirectURI},
		{"code_challenge_method", "S256"},
	} {
		if q.Get(tc.key) != tc.want {
			t.Fatalf("login query %s = %q, want %q", tc.key, q.Get(tc.key), tc.want)
		}
	}
	if q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge") == "" {
		t.Fatalf("login query must carry non-empty state, nonce and code_challenge: %v", q)
	}
	if strings.Contains(resp.Header.Get("Location"), rig.idp.clientSecret) {
		t.Fatal("login redirect leaks the client secret")
	}
	if q.Get("code_verifier") != "" {
		t.Fatal("login redirect must carry the challenge, never the verifier")
	}
}

func TestLoginIdPUnavailable(t *testing.T) {
	rig := newAuthRig(t, func(f *fakeIDP) { f.failDiscovery = true })
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	wantPlainError(t, rec.Result(), http.StatusBadGateway, "identity provider unavailable")
}

// --- callback ----------------------------------------------------------

func TestCallbackCreatesSession(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	if loc := resp.Header.Get("Location"); loc != "/" {
		t.Fatalf("callback Location = %q, want /", loc)
	}
	c := sessionCookie(t, resp)
	if c.Value == "" {
		t.Fatal("calc_session cookie value is empty")
	}
	if !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 86400 {
		t.Fatalf("cookie attributes = %+v, want HttpOnly, Path=/, SameSite=Lax, MaxAge=86400", c)
	}
	if c.Secure {
		t.Fatal("Secure must not be set: the documented deployment is http://localhost:8080")
	}
	sess, ok := rig.store.Get(context.Background(), c.Value)
	if !ok {
		t.Fatalf("no server-side session under the cookie ID %q", c.Value)
	}
	if sess.Sub != "sub-123" || sess.Name != "Alice" || sess.Role != "user" {
		t.Fatalf("session identity = %+v, want sub-123/Alice/user from userinfo", sess)
	}
	wantExpiry := rig.clock.Now().Add(24 * time.Hour)
	if !sess.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("session ExpiresAt = %v, want %v (24 h TTL)", sess.ExpiresAt, wantExpiry)
	}
	if sess.IDToken == "" {
		t.Fatal("session must keep the ID token server-side for the logout hint")
	}
	if strings.Contains(c.Value, sess.IDToken) {
		t.Fatal("the cookie value must be the opaque session ID, never the ID token")
	}
	if got := rig.idp.userinfoAuthz; len(got) != 1 || got[0] != "Bearer "+rig.idp.lastAccessTok {
		t.Fatalf("userinfo Authorization = %v, want one Bearer access-token call", got)
	}
}

func TestCallbackRoleMapping(t *testing.T) {
	for _, tc := range []struct {
		name  string
		roles []string
		want  string
	}{
		{"admin among roles", []string{"user", "admin"}, "admin"},
		{"only user", []string{"user"}, "user"},
		{"no roles", nil, "user"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newAuthRig(t, func(f *fakeIDP) { f.roles = tc.roles })
			resp := loginOK(t, rig)
			c := sessionCookie(t, resp)
			sess, ok := rig.store.Get(context.Background(), c.Value)
			if !ok {
				t.Fatal("no session stored")
			}
			if sess.Role != tc.want {
				t.Fatalf("role = %q, want %q", sess.Role, tc.want)
			}
		})
	}
}

func TestCallbackRejectsInvalidState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(url.Values)
		detail string
	}{
		{"missing state", func(q url.Values) { q.Del("state") }, "invalid state"},
		{"tampered state", func(q url.Values) { q.Set("state", "tampered-state") }, "invalid state"},
		{"missing code", func(q url.Values) { q.Del("code") }, "missing code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newAuthRig(t, nil)
			q := beginLogin(t, rig)
			tc.mutate(q)
			wantPlainError(t, doCallback(t, rig, q), http.StatusBadRequest, tc.detail)
			if len(rig.store.snapshot()) != 0 {
				t.Fatal("a rejected callback must not create a session")
			}
		})
	}
}

func TestCallbackWithoutLogin(t *testing.T) {
	rig := newAuthRig(t, nil)
	q := url.Values{"code": {"code-x"}, "state": {"never-issued"}}
	wantPlainError(t, doCallback(t, rig, q), http.StatusBadRequest, "invalid state")
}

func TestCallbackStateIsSingleUse(t *testing.T) {
	rig := newAuthRig(t, nil)
	q := beginLogin(t, rig)
	first := doCallback(t, rig, q)
	if first.StatusCode != http.StatusFound {
		t.Fatalf("first callback = %d, want 302 (body %s)", first.StatusCode, readBody(t, first))
	}
	wantPlainError(t, doCallback(t, rig, q), http.StatusBadRequest, "invalid state")
	if len(rig.store.snapshot()) != 1 {
		t.Fatalf("replay created sessions: %d stored, want exactly 1", len(rig.store.snapshot()))
	}
}

func TestCallbackRejectsExpiredState(t *testing.T) {
	rig := newAuthRig(t, nil)
	q := beginLogin(t, rig)
	rig.clock.Advance(10*time.Minute + time.Second)
	wantPlainError(t, doCallback(t, rig, q), http.StatusBadRequest, "invalid state")
}

func TestCallbackRejectsNonceMismatch(t *testing.T) {
	rig := newAuthRig(t, func(f *fakeIDP) { f.wrongNonce = true })
	q := beginLogin(t, rig)
	wantPlainError(t, doCallback(t, rig, q), http.StatusBadRequest, "invalid nonce")
	if len(rig.store.snapshot()) != 0 {
		t.Fatal("a nonce mismatch must not create a session")
	}
}

func TestTokenExchangeSendsVerifierAndSecret(t *testing.T) {
	rig := newAuthRig(t, nil)
	loginOK(t, rig)
	authz := rig.idp.lastAuthz(t)
	form := rig.idp.lastTokenForm(t)
	if form.Get("grant_type") != "authorization_code" {
		t.Fatalf("grant_type = %q, want authorization_code", form.Get("grant_type"))
	}
	if form.Get("client_id") != rig.idp.clientID || form.Get("redirect_uri") != rig.idp.redirectURI {
		t.Fatalf("token form client/redirect = %v, want the configured values", form)
	}
	if form.Get("client_secret") != rig.idp.clientSecret {
		t.Fatal("token exchange must send the configured client secret")
	}
	verifier := form.Get("code_verifier")
	if verifier == "" {
		t.Fatal("token exchange must send the PKCE code_verifier")
	}
	sum := sha256.Sum256([]byte(verifier))
	if got := base64.RawURLEncoding.EncodeToString(sum[:]); got != authz.Get("code_challenge") {
		t.Fatalf("S256(code_verifier) = %q, want the login challenge %q", got, authz.Get("code_challenge"))
	}
}

func TestTokenExchangePublicClientOmitsSecret(t *testing.T) {
	rig := newAuthRig(t, func(f *fakeIDP) { f.clientSecret = "" })
	loginOK(t, rig)
	if _, ok := rig.idp.lastTokenForm(t)["client_secret"]; ok {
		t.Fatal("a public client must not send client_secret")
	}
}

func TestCallbackIdPFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tune   func(*fakeIDP)
		detail string
	}{
		{"discovery down", func(f *fakeIDP) { f.failDiscovery = true }, "identity provider unavailable"},
		{"token down", func(f *fakeIDP) { f.failToken = true }, "token exchange failed"},
		{"userinfo down", func(f *fakeIDP) { f.failUserinfo = true }, "userinfo failed"},
		{"missing id_token", func(f *fakeIDP) { f.omitIDToken = true }, "token exchange failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newAuthRig(t, nil)
			q := beginLogin(t, rig)
			rig.idp.mu.Lock()
			tc.tune(rig.idp)
			rig.idp.mu.Unlock()
			wantPlainError(t, doCallback(t, rig, q), http.StatusBadGateway, tc.detail)
			if len(rig.store.snapshot()) != 0 {
				t.Fatal("a failed callback must not create a session")
			}
		})
	}
}

// --- identity and expiry -----------------------------------------------

func TestIdentityResolvesSession(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	cookie := sessionCookie(t, resp)

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(cookie)
	sess, err := rig.auth.Identity(req)
	if err != nil {
		t.Fatalf("Identity with valid cookie = %v, want nil", err)
	}
	if sess.Sub != "sub-123" || sess.Name != "Alice" || sess.Role != "user" {
		t.Fatalf("Identity = %+v, want sub-123/Alice/user", sess)
	}

	if _, err := rig.auth.Identity(httptest.NewRequest(http.MethodGet, "/api/session", nil)); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Identity without cookie = %v, want ErrNoSession", err)
	}

	unknown := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	unknown.AddCookie(&http.Cookie{Name: SessionCookie, Value: "unknown-id"})
	if _, err := rig.auth.Identity(unknown); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Identity with unknown ID = %v, want ErrNoSession", err)
	}
}

func TestSessionExpires(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	cookie := sessionCookie(t, resp)
	rig.clock.Advance(24*time.Hour + time.Second)
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(cookie)
	if _, err := rig.auth.Identity(req); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Identity after expiry = %v, want ErrNoSession", err)
	}
}

// --- logout ------------------------------------------------------------

func TestLogoutEndsSessionAndRedirects(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	cookie := sessionCookie(t, resp)
	sess, _ := rig.store.Get(context.Background(), cookie.Value)

	req := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, req)
	out := rec.Result()
	if out.StatusCode != http.StatusFound {
		t.Fatalf("logout status = %d, want 302 (body %s)", out.StatusCode, readBody(t, out))
	}
	loc, err := url.Parse(out.Header.Get("Location"))
	if err != nil {
		t.Fatalf("logout Location is no URL: %v", err)
	}
	if loc.Scheme+"://"+loc.Host+loc.Path != rig.idp.endpoint("end-session") {
		t.Fatalf("logout Location = %q, want the discovered end-session endpoint", loc)
	}
	q := loc.Query()
	if q.Get("client_id") != rig.idp.clientID {
		t.Fatalf("end-session client_id = %q, want %q", q.Get("client_id"), rig.idp.clientID)
	}
	if q.Get("id_token_hint") != sess.IDToken {
		t.Fatal("end-session must carry the stored ID token as id_token_hint")
	}
	if q.Get("post_logout_redirect_uri") != "http://example.com/" {
		t.Fatalf("post_logout_redirect_uri = %q, want http://example.com/ (request base)", q.Get("post_logout_redirect_uri"))
	}
	expired := sessionCookie(t, out)
	if expired.MaxAge != -1 || !expired.Expires.Before(time.Now()) || !expired.HttpOnly ||
		expired.Path != "/" || expired.SameSite != http.SameSiteLaxMode {
		t.Fatalf("logout cookie = %+v, want expired with the login attributes", expired)
	}
	if _, ok := rig.store.Get(context.Background(), cookie.Value); ok {
		t.Fatal("logout must delete the server-side session")
	}
	again := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	again.AddCookie(cookie)
	if _, err := rig.auth.Identity(again); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Identity after logout = %v, want ErrNoSession", err)
	}
}

func TestLogoutForwardedProto(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	req := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
	req.AddCookie(sessionCookie(t, resp))
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, req)
	loc, err := url.Parse(rec.Result().Header.Get("Location"))
	if err != nil {
		t.Fatalf("logout Location is no URL: %v", err)
	}
	if got := loc.Query().Get("post_logout_redirect_uri"); got != "https://example.com/" {
		t.Fatalf("post_logout_redirect_uri = %q, want https://example.com/", got)
	}
}

func TestLogoutPost(t *testing.T) {
	rig := newAuthRig(t, nil)
	resp := loginOK(t, rig)
	cookie := sessionCookie(t, resp)
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusFound {
		t.Fatalf("POST logout status = %d, want 302", rec.Result().StatusCode)
	}
	if _, ok := rig.store.Get(context.Background(), cookie.Value); ok {
		t.Fatal("POST logout must delete the server-side session")
	}
}

func TestLogoutFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		tune func(*fakeIDP)
	}{
		{"no end_session_endpoint", func(f *fakeIDP) { f.omitEndSession = true }},
		{"discovery failure", func(f *fakeIDP) { f.failDiscovery = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newAuthRig(t, nil)
			resp := loginOK(t, rig)
			cookie := sessionCookie(t, resp)
			rig.idp.mu.Lock()
			tc.tune(rig.idp)
			rig.idp.mu.Unlock()
			req := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
			req.AddCookie(cookie)
			rec := httptest.NewRecorder()
			rig.h.ServeHTTP(rec, req)
			out := rec.Result()
			if out.StatusCode != http.StatusFound || out.Header.Get("Location") != "/" {
				t.Fatalf("logout = %d %q, want 302 to /", out.StatusCode, out.Header.Get("Location"))
			}
			if _, ok := rig.store.Get(context.Background(), cookie.Value); ok {
				t.Fatal("the local session must be invalidated even when discovery fails")
			}
		})
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	rig := newAuthRig(t, nil)
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/logout", nil))
	out := rec.Result()
	if out.StatusCode != http.StatusFound {
		t.Fatalf("logout without session = %d, want 302", out.StatusCode)
	}
	loc, err := url.Parse(out.Header.Get("Location"))
	if err != nil {
		t.Fatalf("logout Location is no URL: %v", err)
	}
	if loc.Query().Get("id_token_hint") != "" {
		t.Fatal("without a session there is no id_token_hint")
	}
}

// --- discovery route and handler routing -------------------------------

func TestDiscoveryRoute(t *testing.T) {
	rig := newAuthRig(t, nil)
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/discovery", nil))
	resp := rec.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("discovery status = %d, want 200 (body %s)", resp.StatusCode, readBody(t, resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("discovery Content-Type = %q, want application/json", ct)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(readBody(t, resp)), &doc); err != nil {
		t.Fatalf("discovery body is no JSON object: %v", err)
	}
	if doc["authorization_endpoint"] != rig.idp.endpoint("authorize") {
		t.Fatalf("discovery document = %v, want the upstream IdP document", doc)
	}
}

func TestDiscoveryRouteIdPDown(t *testing.T) {
	rig := newAuthRig(t, func(f *fakeIDP) { f.failDiscovery = true })
	rec := httptest.NewRecorder()
	rig.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/discovery", nil))
	wantPlainError(t, rec.Result(), http.StatusBadGateway, "identity provider unavailable")
}

func TestHandlerRoutesAndMethods(t *testing.T) {
	rig := newAuthRig(t, nil)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/auth/login", http.StatusFound},
		{http.MethodPost, "/auth/login", http.StatusMethodNotAllowed},
		{http.MethodPost, "/auth/callback", http.StatusMethodNotAllowed},
		{http.MethodGet, "/auth/logout", http.StatusFound},
		{http.MethodPost, "/auth/logout", http.StatusFound},
		{http.MethodGet, "/auth/discovery", http.StatusOK},
		{http.MethodGet, "/auth/unknown", http.StatusNotFound},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			rig.h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Result().StatusCode != tc.want {
				t.Fatalf("%s %s = %d, want %d", tc.method, tc.path, rec.Result().StatusCode, tc.want)
			}
		})
	}
}

// --- secret hygiene ----------------------------------------------------

func TestSecretsNeverLoggedOrLeaked(t *testing.T) {
	rig := newAuthRig(t, nil)
	q := beginLogin(t, rig)
	callback := doCallback(t, rig, q)
	cookie := sessionCookie(t, callback)
	sess, _ := rig.store.Get(context.Background(), cookie.Value)
	form := rig.idp.lastTokenForm(t)
	verifier := form.Get("code_verifier")
	accessTok := rig.idp.lastAccessTok

	logoutReq := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
	logoutReq.AddCookie(cookie)
	logoutRec := httptest.NewRecorder()
	rig.h.ServeHTTP(logoutRec, logoutReq)
	logout := logoutRec.Result()

	// A rejected callback must not leak anything either.
	bad := doCallback(t, rig, url.Values{"code": {q.Get("code")}, "state": {"tampered"}})

	secrets := []string{accessTok, sess.IDToken, rig.idp.clientSecret, verifier, q.Get("code")}
	logged := rig.logs.String()
	for _, s := range secrets {
		if s == "" {
			t.Fatal("test fixture produced an empty secret; the assertion would be vacuous")
		}
		if strings.Contains(logged, s) {
			t.Fatalf("log output leaks a secret: %q", logged)
		}
	}
	// Bodies and redirect URLs of login/callback/bad callback carry no
	// tokens, verifier or secret. The logout redirect carries the ID token
	// only as the spec-mandated id_token_hint.
	for _, resp := range []*http.Response{callback, bad} {
		body := readBody(t, resp)
		for _, s := range secrets {
			if strings.Contains(body, s) || strings.Contains(resp.Header.Get("Location"), s) {
				t.Fatalf("response leaks a secret (body %q, location %q)", body, resp.Header.Get("Location"))
			}
		}
	}
	logoutLoc := logout.Header.Get("Location")
	for _, s := range []string{accessTok, rig.idp.clientSecret, verifier, q.Get("code")} {
		if strings.Contains(logoutLoc, s) || strings.Contains(readBody(t, logout), s) {
			t.Fatalf("logout response leaks a secret: %q", logoutLoc)
		}
	}
	if !strings.Contains(logoutLoc, "id_token_hint="+url.QueryEscape(sess.IDToken)) {
		t.Fatalf("logout Location %q must carry the id_token_hint", logoutLoc)
	}
}
