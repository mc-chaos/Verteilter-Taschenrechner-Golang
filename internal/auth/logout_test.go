package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Contract asserted by this file (chosen by the prover, documented so the
// implementation can follow it):
//   - Logout expires the session cookie with the same attributes the login
//     callback used to set it (Path, HttpOnly, SameSite) and MaxAge < 0.
//   - Logout deletes the session in the store: the old cookie no longer
//     resolves and the session middleware answers 401.
//   - Logout redirects to the discovery document's end_session_endpoint when
//     the provider advertises one, carrying post_logout_redirect_uri as the
//     absolute URL of "/" on the requesting host. Without it, Logout
//     redirects to "/".
//   - The token response's id_token is kept in the app session as
//     Session.IDToken: not logged, only retrievable through the store.
//   - The end-session redirect carries id_token_hint (the stored ID token)
//     and client_id. Without a stored ID token it still carries
//     post_logout_redirect_uri and client_id, but no id_token_hint.

// sessionLogin runs the full code flow against the fake IdP and returns the
// handler, its store and the session cookie the callback set.
func sessionLogin(t *testing.T) (*fakeIdP, *MemoryStore, *OIDCHandler, *http.Cookie) {
	t.Helper()
	idp := newFakeIdP(t)
	store := NewMemoryStore()
	h := NewOIDCHandler(idp.config(), store, idp.server.Client())

	authURL, stateCookie := login(t, h)
	rec := callback(t, h, url.Values{
		"code":  {"code-1"},
		"state": {authURL.Query().Get("state")},
	}, stateCookie)
	if rec.Code != http.StatusFound {
		t.Fatalf("Callback status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
	}
	c := findCookie(rec.Result().Cookies(), SessionCookie)
	if c == nil {
		t.Fatalf("Callback set no %q cookie", SessionCookie)
	}
	return idp, store, h, c
}

func logoutRequest(h *OIDCHandler, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://calc.example.test/auth/logout", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.Logout(rec, req)
	return rec
}

func TestLogout_ExpiresSessionCookieWithLoginAttributes(t *testing.T) {
	_, _, h, sessionCookie := sessionLogin(t)

	rec := logoutRequest(h, sessionCookie)
	logoutCookie := findCookie(rec.Result().Cookies(), SessionCookie)
	if logoutCookie == nil {
		t.Fatalf("Logout did not touch the %q cookie", SessionCookie)
	}

	if logoutCookie.Path != sessionCookie.Path {
		t.Errorf("Logout cookie Path = %q, want %q (as set at login)", logoutCookie.Path, sessionCookie.Path)
	}
	if logoutCookie.HttpOnly != sessionCookie.HttpOnly || !logoutCookie.HttpOnly {
		t.Errorf("Logout cookie HttpOnly = %v, want %v (as set at login)", logoutCookie.HttpOnly, sessionCookie.HttpOnly)
	}
	if logoutCookie.SameSite != sessionCookie.SameSite {
		t.Errorf("Logout cookie SameSite = %v, want %v (as set at login)", logoutCookie.SameSite, sessionCookie.SameSite)
	}
	if logoutCookie.MaxAge >= 0 {
		t.Errorf("Logout cookie MaxAge = %d, want < 0", logoutCookie.MaxAge)
	}
}

func TestLogout_InvalidatesSessionForOldCookie(t *testing.T) {
	_, store, h, sessionCookie := sessionLogin(t)

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	middleware := Middleware(next, store)

	before := httptest.NewRequest(http.MethodGet, "/calc", nil)
	before.AddCookie(sessionCookie)
	recBefore := httptest.NewRecorder()
	middleware.ServeHTTP(recBefore, before)
	if recBefore.Code != http.StatusOK {
		// Guards the 401 assertion below against being vacuous.
		t.Fatalf("before Logout the session cookie resolves to %d, want %d", recBefore.Code, http.StatusOK)
	}

	logoutRequest(h, sessionCookie)

	after := httptest.NewRequest(http.MethodGet, "/calc", nil)
	after.AddCookie(sessionCookie)
	recAfter := httptest.NewRecorder()
	middleware.ServeHTTP(recAfter, after)
	if recAfter.Code != http.StatusUnauthorized {
		t.Errorf("after Logout the old cookie resolves to %d, want %d", recAfter.Code, http.StatusUnauthorized)
	}
}

// logoutDiscovery serves a discovery document. endSessionPath is appended to
// the server URL as end_session_endpoint when non-empty.
func logoutDiscovery(t *testing.T, endSessionPath string) (*httptest.Server, OIDCConfig) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		doc := map[string]string{
			"issuer":                 srv.URL,
			"authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint":         srv.URL + "/token",
			"userinfo_endpoint":      srv.URL + "/userinfo",
		}
		if endSessionPath != "" {
			doc["end_session_endpoint"] = srv.URL + endSessionPath
		}
		writeJSON(w, doc)
	}))
	t.Cleanup(srv.Close)
	cfg := OIDCConfig{
		IssuerURL:   srv.URL,
		ClientID:    "calc-frontend",
		RedirectURI: "http://calc.example.test/auth/callback",
	}
	return srv, cfg
}

func TestLogout_RedirectsToEndSessionEndpoint(t *testing.T) {
	idp, cfg := logoutDiscovery(t, "/end-session")
	h := NewOIDCHandler(cfg, NewMemoryStore(), idp.Client())

	rec := logoutRequest(h, nil)

	if rec.Code != http.StatusFound {
		t.Fatalf("Logout status = %d, want %d", rec.Code, http.StatusFound)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Logout Location is not a URL: %v", err)
	}
	if got, want := loc.Scheme+"://"+loc.Host+loc.Path, idp.URL+"/end-session"; got != want {
		t.Errorf("Logout Location = %q, want %q", got, want)
	}
	if got, want := loc.Query().Get("post_logout_redirect_uri"), "http://calc.example.test/"; got != want {
		t.Errorf("post_logout_redirect_uri = %q, want %q", got, want)
	}
}

func TestLogout_RedirectsHomeWithoutEndSessionEndpoint(t *testing.T) {
	idp, cfg := logoutDiscovery(t, "")
	h := NewOIDCHandler(cfg, NewMemoryStore(), idp.Client())

	rec := logoutRequest(h, nil)

	if rec.Code != http.StatusFound {
		t.Fatalf("Logout status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got, want := rec.Header().Get("Location"), "/"; got != want {
		t.Errorf("Logout Location = %q, want %q", got, want)
	}
}

// logoutLogin runs the full code flow against a provider that advertises
// end_session_endpoint at endSessionPath and returns idToken in the token
// response (the key is omitted when idToken is empty). It returns the store,
// the handler and the session cookie the callback set.
func logoutLogin(t *testing.T, endSessionPath, idToken string) (*MemoryStore, *OIDCHandler, *http.Cookie) {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{
			"issuer":                 srv.URL,
			"authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint":         srv.URL + "/token",
			"userinfo_endpoint":      srv.URL + "/userinfo",
			"end_session_endpoint":   srv.URL + endSessionPath,
		})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		token := map[string]any{"access_token": "access-token-1", "token_type": "Bearer"}
		if idToken != "" {
			token["id_token"] = idToken
		}
		writeJSON(w, token)
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"sub": "sub-1", "name": "Ada", "roles": []string{"user"}})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := OIDCConfig{
		IssuerURL:   srv.URL,
		ClientID:    "calc-frontend",
		RedirectURI: "http://calc.example.test/auth/callback",
	}
	store := NewMemoryStore()
	h := NewOIDCHandler(cfg, store, srv.Client())

	authURL, stateCookie := login(t, h)
	rec := callback(t, h, url.Values{
		"code":  {"code-1"},
		"state": {authURL.Query().Get("state")},
	}, stateCookie)
	if rec.Code != http.StatusFound {
		t.Fatalf("Callback status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
	}
	c := findCookie(rec.Result().Cookies(), SessionCookie)
	if c == nil {
		t.Fatalf("Callback set no %q cookie", SessionCookie)
	}
	return store, h, c
}

func TestCallback_StoresIDTokenInSession(t *testing.T) {
	store, _, sessionCookie := logoutLogin(t, "/end-session", "id-token-1")

	sess, ok := store.Get(context.Background(), sessionCookie.Value)
	if !ok {
		t.Fatalf("session %q is not in the store after Callback", sessionCookie.Value)
	}
	if got, want := sess.IDToken, "id-token-1"; got != want {
		t.Errorf("session IDToken = %q, want %q", got, want)
	}
}

func TestLogout_SendsIDTokenHintAndClientID(t *testing.T) {
	_, h, sessionCookie := logoutLogin(t, "/end-session", "id-token-1")

	rec := logoutRequest(h, sessionCookie)
	if rec.Code != http.StatusFound {
		t.Fatalf("Logout status = %d, want %d", rec.Code, http.StatusFound)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Logout Location is not a URL: %v", err)
	}
	if got, want := loc.Query().Get("id_token_hint"), "id-token-1"; got != want {
		t.Errorf("id_token_hint = %q, want %q", got, want)
	}
	if got, want := loc.Query().Get("client_id"), "calc-frontend"; got != want {
		t.Errorf("client_id = %q, want %q", got, want)
	}
}

func TestLogout_WithoutStoredIDToken_StillSendsClientID(t *testing.T) {
	_, h, sessionCookie := logoutLogin(t, "/end-session", "")

	rec := logoutRequest(h, sessionCookie)
	if rec.Code != http.StatusFound {
		t.Fatalf("Logout status = %d, want %d", rec.Code, http.StatusFound)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Logout Location is not a URL: %v", err)
	}
	q := loc.Query()
	if got, want := q.Get("post_logout_redirect_uri"), "http://calc.example.test/"; got != want {
		t.Errorf("post_logout_redirect_uri = %q, want %q", got, want)
	}
	if got, want := q.Get("client_id"), "calc-frontend"; got != want {
		t.Errorf("client_id = %q, want %q", got, want)
	}
	if _, ok := q["id_token_hint"]; ok {
		t.Errorf("id_token_hint = %q present, want absent without a stored ID token", q.Get("id_token_hint"))
	}
}
