package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// oidcStateCookieName is the cookie that carries the OAuth state and the PKCE
// verifier between Login and Callback.
const oidcStateCookieName = "oidc_state"

const (
	oidcStateTTL = 10 * time.Minute
	sessionTTL   = 24 * time.Hour
)

// OIDCConfig is the client configuration for the OpenID Connect code flow.
//
// IssuerURL is the public issuer the browser uses; it feeds the discovery and
// the authorization redirect. InternalIssuerURL is optional: when set, the
// server-to-server calls (token exchange and userinfo) target it instead, so
// the frontend can reach the provider inside the deployment network even when
// the public issuer points at the frontend itself. An empty value falls back
// to IssuerURL. ClientSecret is optional for a public PKCE client.
type OIDCConfig struct {
	IssuerURL         string
	InternalIssuerURL string
	ClientID          string
	ClientSecret      string
	RedirectURI       string
}

// OIDCHandler implements the login, callback and logout endpoints of the
// OpenID Connect code flow with PKCE.
type OIDCHandler struct {
	cfg    OIDCConfig
	store  SessionStore
	client *http.Client
}

// NewOIDCHandler returns an OIDCHandler. A nil client falls back to
// http.DefaultClient.
func NewOIDCHandler(cfg OIDCConfig, store SessionStore, client *http.Client) *OIDCHandler {
	if client == nil {
		client = http.DefaultClient
	}
	return &OIDCHandler{cfg: cfg, store: store, client: client}
}

type oidcDiscovery struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

// discover fetches the OIDC discovery document. Discovery is a
// server-to-server call, so it targets the internal issuer when one is
// configured, and the public issuer otherwise. The advertised endpoints are
// then pinned to their base: the browser redirect keeps the public issuer,
// the token and userinfo calls use the internal one.
func (h *OIDCHandler) discover(ctx context.Context) (oidcDiscovery, error) {
	var d oidcDiscovery
	issuer := h.cfg.IssuerURL
	if h.cfg.InternalIssuerURL != "" {
		issuer = h.cfg.InternalIssuerURL
	}
	endpoint := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return d, err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return d, err
	}
	defer func() { _ = resp.Body.Close() }() // Schließen kann nach dem Lesen nicht mehr fehlschlagen, die Antwort ist bereits verarbeitet.
	if resp.StatusCode != http.StatusOK {
		return d, fmt.Errorf("discovery endpoint: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return d, err
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.UserinfoEndpoint == "" {
		return d, errors.New("discovery document is incomplete")
	}
	// The document may advertise either base. Pin the browser endpoint to the
	// public issuer and the server-to-server endpoints to the internal one.
	d.AuthorizationEndpoint = endpointOnBase(d.AuthorizationEndpoint, h.cfg.InternalIssuerURL, h.cfg.IssuerURL)
	d.EndSessionEndpoint = endpointOnBase(d.EndSessionEndpoint, h.cfg.InternalIssuerURL, h.cfg.IssuerURL)
	d.TokenEndpoint = endpointOnBase(d.TokenEndpoint, h.cfg.IssuerURL, h.cfg.InternalIssuerURL)
	d.UserinfoEndpoint = endpointOnBase(d.UserinfoEndpoint, h.cfg.IssuerURL, h.cfg.InternalIssuerURL)
	return d, nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Login starts the code flow: it creates PKCE and state, stores both in a
// short-lived cookie and redirects the browser to the authorization endpoint.
func (h *OIDCHandler) Login(w http.ResponseWriter, r *http.Request) {
	d, err := h.discover(r.Context())
	if err != nil {
		http.Error(w, "identity provider unavailable", http.StatusBadGateway)
		return
	}
	verifier, challenge, err := NewPKCE()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	state, err := randomToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    state + "." + verifier,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(oidcStateTTL.Seconds()),
	})
	target := AuthURL(d.AuthorizationEndpoint, h.cfg.ClientID, h.cfg.RedirectURI, state, challenge)
	http.Redirect(w, r, target, http.StatusFound)
}

// Callback completes the code flow: it validates the state, exchanges the code
// for an access token, reads the userinfo claims, stores a session and sets the
// session cookie. IdP failures answer 502, state failures 400.
func (h *OIDCHandler) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	cookie, err := r.Cookie(oidcStateCookieName)
	if err != nil {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	cookieState, verifier, ok := strings.Cut(cookie.Value, ".")
	if !ok || state == "" || subtle.ConstantTimeCompare([]byte(cookieState), []byte(state)) != 1 {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})

	d, err := h.discover(ctx)
	if err != nil {
		http.Error(w, "identity provider unavailable", http.StatusBadGateway)
		return
	}
	accessToken, idToken, err := h.exchange(ctx, d.TokenEndpoint, code, verifier)
	if err != nil {
		http.Error(w, "token exchange failed", http.StatusBadGateway)
		return
	}
	claims, err := h.userinfo(ctx, d.UserinfoEndpoint, accessToken)
	if err != nil {
		http.Error(w, "userinfo failed", http.StatusBadGateway)
		return
	}

	role := "user"
	for _, claimRole := range claims.Roles {
		if claimRole == "admin" {
			role = "admin"
			break
		}
	}
	id, err := randomToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.store.Put(ctx, id, Session{Sub: claims.Sub, Name: claims.Name, Role: role, IDToken: idToken})
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

// endpointOnBase maps endpoint from the from base onto the to base. It returns
// endpoint unchanged when either base is empty or endpoint lies outside from.
func endpointOnBase(endpoint, from, to string) string {
	from = strings.TrimRight(from, "/")
	to = strings.TrimRight(to, "/")
	if from == "" || to == "" || !strings.HasPrefix(endpoint, from) {
		return endpoint
	}
	return to + strings.TrimPrefix(endpoint, from)
}

func (h *OIDCHandler) exchange(ctx context.Context, endpoint, code, verifier string) (string, string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("client_id", h.cfg.ClientID)
	if h.cfg.ClientSecret != "" {
		form.Set("client_secret", h.cfg.ClientSecret)
	}
	form.Set("redirect_uri", h.cfg.RedirectURI)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := h.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }() // Schließen kann nach dem Lesen nicht mehr fehlschlagen, die Antwort ist bereits verarbeitet.
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("token endpoint: %s", resp.Status)
	}
	var token struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return "", "", err
	}
	if token.AccessToken == "" {
		return "", "", errors.New("token response has no access_token")
	}
	return token.AccessToken, token.IDToken, nil
}

type oidcClaims struct {
	Sub   string   `json:"sub"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

func (h *OIDCHandler) userinfo(ctx context.Context, endpoint, accessToken string) (oidcClaims, error) {
	var claims oidcClaims
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return claims, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := h.client.Do(req)
	if err != nil {
		return claims, err
	}
	defer func() { _ = resp.Body.Close() }() // Schließen kann nach dem Lesen nicht mehr fehlschlagen, die Antwort ist bereits verarbeitet.
	if resp.StatusCode != http.StatusOK {
		return claims, fmt.Errorf("userinfo endpoint: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return claims, err
	}
	return claims, nil
}

// Logout deletes the session behind the session cookie, expires the cookie
// with the attributes the login callback used, and redirects to the provider's
// end-session endpoint when it advertises one. Without it, or when discovery
// fails, Logout redirects home; the local session is invalidated either way.
func (h *OIDCHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var idToken string
	if cookie, err := r.Cookie(SessionCookie); err == nil {
		if sess, ok := h.store.Get(r.Context(), cookie.Value); ok {
			idToken = sess.IDToken
		}
		h.store.Delete(r.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	target := "/"
	if d, err := h.discover(r.Context()); err == nil && d.EndSessionEndpoint != "" {
		if u, err := url.Parse(d.EndSessionEndpoint); err == nil {
			q := u.Query()
			q.Set("client_id", h.cfg.ClientID)
			if idToken != "" {
				q.Set("id_token_hint", idToken)
			}
			q.Set("post_logout_redirect_uri", requestBaseURL(r).String())
			u.RawQuery = q.Encode()
			target = u.String()
		}
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// requestBaseURL is the absolute URL of "/" on the host the browser used. It is
// derived from the request, not from the issuer: the post-logout redirect must
// return to the public frontend URL even when the issuer points elsewhere.
func requestBaseURL(r *http.Request) *url.URL {
	scheme := r.URL.Scheme
	if scheme == "" {
		scheme = r.Header.Get("X-Forwarded-Proto")
	}
	if scheme == "" {
		scheme = "http"
		if r.TLS != nil {
			scheme = "https"
		}
	}
	return &url.URL{Scheme: scheme, Host: r.Host, Path: "/"}
}
