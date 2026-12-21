package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// Contract asserted by this file (chosen by the prover, documented so the
// implementation can follow it):
//   - The login handler stores the OAuth state (and the PKCE verifier) in a
//     cookie named "oidc_state".
//   - A failure of the IdP during the token exchange or the userinfo call is
//     answered with 502 Bad Gateway and creates no session.
//   - The userinfo response carries the claims "sub", "name" and "roles".
const oidcStateCookie = "oidc_state"

// fakeIdP is an httptest-backed OpenID provider. It serves a discovery
// document, the authorization endpoint, the token endpoint and the userinfo
// endpoint, and records what the handler sends to the token and userinfo
// endpoints.
type fakeIdP struct {
	server *httptest.Server

	mu            sync.Mutex
	tokenCalls    int
	tokenForm     url.Values
	userinfoCalls int
	userinfoAuth  string

	tokenStatus    int
	userinfoStatus int
	claims         map[string]any
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	f := &fakeIdP{
		claims: map[string]any{
			"sub":   "sub-1",
			"name":  "Ada",
			"roles": []string{"user"},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{
			"issuer":                 f.server.URL,
			"authorization_endpoint": f.server.URL + "/authorize",
			"token_endpoint":         f.server.URL + "/token",
			"userinfo_endpoint":      f.server.URL + "/userinfo",
		})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.tokenCalls++
		f.tokenForm = r.PostForm
		status := f.tokenStatus
		f.mu.Unlock()
		if status != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		writeJSON(w, map[string]any{
			"access_token": "access-token-1",
			"token_type":   "Bearer",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.userinfoCalls++
		f.userinfoAuth = r.Header.Get("Authorization")
		status := f.userinfoStatus
		claims := f.claims
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		writeJSON(w, claims)
	})

	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeIdP) config() OIDCConfig {
	return OIDCConfig{
		IssuerURL:    f.server.URL,
		ClientID:     "calc-frontend",
		ClientSecret: "secret-1",
		RedirectURI:  "http://calc.example.test/auth/callback",
	}
}

func (f *fakeIdP) tokenCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

func (f *fakeIdP) lastTokenForm(t *testing.T) url.Values {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokenCalls == 0 {
		t.Fatal("token endpoint was never called")
	}
	return f.tokenForm
}

func (f *fakeIdP) lastUserinfoAuth(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.userinfoCalls == 0 {
		t.Fatal("userinfo endpoint was never called")
	}
	return f.userinfoAuth
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// login starts the flow and returns the authorization URL and the state
// cookie the handler set.
func login(t *testing.T, h *OIDCHandler) (*url.URL, *http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("Login status = %d, want %d", rec.Code, http.StatusFound)
	}
	raw := rec.Header().Get("Location")
	loc, err := url.Parse(raw)
	if err != nil || raw == "" {
		t.Fatalf("Login Location = %q, not a usable URL (err %v)", raw, err)
	}
	cookie := findCookie(rec.Result().Cookies(), oidcStateCookie)
	if cookie == nil {
		t.Fatalf("Login set no %q cookie; got %v", oidcStateCookie, rec.Result().Cookies())
	}
	if cookie.Value == "" {
		t.Fatalf("Login set an empty %q cookie", oidcStateCookie)
	}
	return loc, cookie
}

func callback(t *testing.T, h *OIDCHandler, params url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?"+params.Encode(), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.Callback(rec, req)
	return rec
}

func TestOIDCHandler_Login(t *testing.T) {
	idp := newFakeIdP(t)
	h := NewOIDCHandler(idp.config(), NewMemoryStore(), idp.server.Client())

	loc, _ := login(t, h)
	q := loc.Query()

	if got := q.Get("response_type"); got != "code" {
		t.Errorf("response_type = %q, want %q", got, "code")
	}
	if got := q.Get("client_id"); got != idp.config().ClientID {
		t.Errorf("client_id = %q, want %q", got, idp.config().ClientID)
	}
	if got := q.Get("redirect_uri"); got != idp.config().RedirectURI {
		t.Errorf("redirect_uri = %q, want %q", got, idp.config().RedirectURI)
	}
	if got := q.Get("code_challenge_method"); got != "S256" {
		t.Errorf("code_challenge_method = %q, want %q", got, "S256")
	}
	if q.Get("code_challenge") == "" {
		t.Error("code_challenge is empty")
	}
	if q.Get("state") == "" {
		t.Error("state is empty")
	}
}

func TestOIDCHandler_Callback_Success(t *testing.T) {
	idp := newFakeIdP(t)
	store := NewMemoryStore()
	h := NewOIDCHandler(idp.config(), store, idp.server.Client())

	authURL, stateCookie := login(t, h)
	state := authURL.Query().Get("state")
	challenge := authURL.Query().Get("code_challenge")

	rec := callback(t, h, url.Values{"code": {"code-1"}, "state": {state}}, stateCookie)

	if rec.Code != http.StatusFound {
		t.Fatalf("Callback status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Errorf("Callback Location = %q, want %q", loc, "/")
	}

	form := idp.lastTokenForm(t)
	for key, want := range map[string]string{
		"grant_type":    "authorization_code",
		"code":          "code-1",
		"client_id":     idp.config().ClientID,
		"client_secret": idp.config().ClientSecret,
	} {
		if got := form.Get(key); got != want {
			t.Errorf("token request %q = %q, want %q", key, got, want)
		}
	}
	verifier := form.Get("code_verifier")
	if verifier == "" {
		t.Fatal("token request has no code_verifier")
	}
	sum := sha256.Sum256([]byte(verifier))
	if got := base64.RawURLEncoding.EncodeToString(sum[:]); got != challenge {
		t.Errorf("S256(code_verifier) = %q, want the code_challenge %q", got, challenge)
	}

	if got := idp.lastUserinfoAuth(t); got != "Bearer access-token-1" {
		t.Errorf("userinfo Authorization = %q, want %q", got, "Bearer access-token-1")
	}

	sessionCookie := findCookie(rec.Result().Cookies(), SessionCookie)
	if sessionCookie == nil {
		t.Fatalf("Callback set no %q cookie", SessionCookie)
	}
	sess, ok := store.Get(context.Background(), sessionCookie.Value)
	if !ok {
		t.Fatalf("no session stored under cookie value %q", sessionCookie.Value)
	}
	want := Session{Sub: "sub-1", Name: "Ada", Role: "user"}
	if sess != want {
		t.Errorf("session = %+v, want %+v", sess, want)
	}
}

func TestOIDCHandler_Callback_RejectsBadState(t *testing.T) {
	setup := func(t *testing.T) (*fakeIdP, *OIDCHandler, string, *http.Cookie) {
		t.Helper()
		idp := newFakeIdP(t)
		h := NewOIDCHandler(idp.config(), NewMemoryStore(), idp.server.Client())
		authURL, stateCookie := login(t, h)
		return idp, h, authURL.Query().Get("state"), stateCookie
	}

	t.Run("wrong state value", func(t *testing.T) {
		idp, h, _, stateCookie := setup(t)
		rec := callback(t, h, url.Values{"code": {"code-1"}, "state": {"not-the-state"}}, stateCookie)
		assertBadCallback(t, rec, idp)
	})

	t.Run("missing state parameter", func(t *testing.T) {
		idp, h, _, stateCookie := setup(t)
		rec := callback(t, h, url.Values{"code": {"code-1"}}, stateCookie)
		assertBadCallback(t, rec, idp)
	})

	t.Run("missing state cookie", func(t *testing.T) {
		idp, h, state, _ := setup(t)
		rec := callback(t, h, url.Values{"code": {"code-1"}, "state": {state}})
		assertBadCallback(t, rec, idp)
	})
}

func assertBadCallback(t *testing.T, rec *httptest.ResponseRecorder, idp *fakeIdP) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Errorf("Callback status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if n := idp.tokenCallCount(); n != 0 {
		t.Errorf("token endpoint called %d times, want 0", n)
	}
	if c := findCookie(rec.Result().Cookies(), SessionCookie); c != nil {
		t.Errorf("Callback set a session cookie %q despite a bad state", c.Value)
	}
}

func TestOIDCHandler_Callback_TokenError(t *testing.T) {
	idp := newFakeIdP(t)
	idp.tokenStatus = http.StatusBadRequest
	store := NewMemoryStore()
	h := NewOIDCHandler(idp.config(), store, idp.server.Client())

	authURL, stateCookie := login(t, h)
	rec := callback(t, h, url.Values{
		"code":  {"code-1"},
		"state": {authURL.Query().Get("state")},
	}, stateCookie)

	// Documented contract: an IdP failure during the token exchange is 502.
	if rec.Code != http.StatusBadGateway {
		t.Errorf("Callback status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if c := findCookie(rec.Result().Cookies(), SessionCookie); c != nil {
		t.Errorf("Callback set a session cookie %q despite a token error", c.Value)
	}
}

func TestOIDCHandler_Callback_UserinfoError(t *testing.T) {
	idp := newFakeIdP(t)
	idp.userinfoStatus = http.StatusInternalServerError
	store := NewMemoryStore()
	h := NewOIDCHandler(idp.config(), store, idp.server.Client())

	authURL, stateCookie := login(t, h)
	rec := callback(t, h, url.Values{
		"code":  {"code-1"},
		"state": {authURL.Query().Get("state")},
	}, stateCookie)

	// Documented contract: an IdP failure during the userinfo call is 502.
	if rec.Code != http.StatusBadGateway {
		t.Errorf("Callback status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if c := findCookie(rec.Result().Cookies(), SessionCookie); c != nil {
		t.Errorf("Callback set a session cookie %q despite a userinfo error", c.Value)
	}
}

func TestOIDCHandler_Callback_AdminRole(t *testing.T) {
	idp := newFakeIdP(t)
	idp.claims = map[string]any{
		"sub":   "sub-2",
		"name":  "Root",
		"roles": []string{"admin", "user"},
	}
	store := NewMemoryStore()
	h := NewOIDCHandler(idp.config(), store, idp.server.Client())

	authURL, stateCookie := login(t, h)
	rec := callback(t, h, url.Values{
		"code":  {"code-2"},
		"state": {authURL.Query().Get("state")},
	}, stateCookie)

	if rec.Code != http.StatusFound {
		t.Fatalf("Callback status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
	}
	sessionCookie := findCookie(rec.Result().Cookies(), SessionCookie)
	if sessionCookie == nil {
		t.Fatalf("Callback set no %q cookie", SessionCookie)
	}
	sess, ok := store.Get(context.Background(), sessionCookie.Value)
	if !ok {
		t.Fatalf("no session stored under cookie value %q", sessionCookie.Value)
	}
	if sess.Role != "admin" {
		t.Errorf("session role = %q, want %q", sess.Role, "admin")
	}
	if sess.Sub != "sub-2" || sess.Name != "Root" {
		t.Errorf("session = %+v, want sub %q and name %q", sess, "sub-2", "Root")
	}
}

func TestOIDCHandler_Logout(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			idp := newFakeIdP(t)
			store := NewMemoryStore()
			h := NewOIDCHandler(idp.config(), store, idp.server.Client())
			store.Put(context.Background(), "sess-1", Session{Sub: "sub-1", Name: "Ada", Role: "user"})

			req := httptest.NewRequest(method, "/auth/logout", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess-1"})
			rec := httptest.NewRecorder()
			h.Logout(rec, req)

			if rec.Code != http.StatusFound {
				t.Errorf("Logout status = %d, want %d", rec.Code, http.StatusFound)
			}
			if _, ok := store.Get(context.Background(), "sess-1"); ok {
				t.Error("session still present in the store after Logout")
			}
			c := findCookie(rec.Result().Cookies(), SessionCookie)
			if c == nil {
				t.Fatalf("Logout did not touch the %q cookie", SessionCookie)
			}
			expired := c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now()))
			if !expired {
				t.Errorf("Logout cookie is not expired: MaxAge=%d Expires=%v", c.MaxAge, c.Expires)
			}
		})
	}
}
