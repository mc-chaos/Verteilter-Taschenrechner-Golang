package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// Contract asserted by this file (chosen by the prover, documented so the
// implementation can follow it):
//   - OIDCConfig carries an optional InternalIssuerURL.
//   - The browser redirect (Login) always uses the public issuer's
//     authorization endpoint.
//   - The server-to-server calls (token exchange and userinfo) use the
//     internal issuer when it is set, and the public issuer otherwise.
//
// In the E2E stack the public issuer is http://localhost:8080, which inside
// the frontend container points at the frontend itself. The internal URL is
// the only way the frontend can reach Rauthy.

// internalIdP records the server-to-server calls the handler makes against
// the internal issuer.
type internalIdP struct {
	server *httptest.Server

	mu            sync.Mutex
	tokenCalls    int
	tokenForm     url.Values
	userinfoCalls int
}

func newInternalIdP(t *testing.T) *internalIdP {
	t.Helper()
	f := &internalIdP{}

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
		f.mu.Unlock()
		writeJSON(w, map[string]any{"access_token": "access-token-1", "token_type": "Bearer"})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.userinfoCalls++
		f.mu.Unlock()
		writeJSON(w, map[string]any{"sub": "sub-1", "name": "Ada", "roles": []string{"user"}})
	})

	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *internalIdP) counts() (token, userinfo int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls, f.userinfoCalls
}

func TestOIDCHandler_ServerSideCallsUseInternalIssuer(t *testing.T) {
	cases := []struct {
		name         string
		internalURL  bool
		wantInternal bool
	}{
		{name: "internal issuer set", internalURL: true, wantInternal: true},
		{name: "internal issuer empty", internalURL: false, wantInternal: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			public := newFakeIdP(t)
			internal := newInternalIdP(t)

			cfg := public.config()
			if tc.internalURL {
				cfg.InternalIssuerURL = internal.server.URL
			}

			h := NewOIDCHandler(cfg, NewMemoryStore(), public.server.Client())
			loc, stateCookie := login(t, h)

			// The browser is redirected to the public authorization endpoint.
			if !strings.HasPrefix(loc.String(), public.server.URL+"/authorize") {
				t.Fatalf("Login Location = %q, want it to start with the public authorization endpoint %q", loc, public.server.URL+"/authorize")
			}

			rec := callback(t, h, url.Values{
				"code":  {"code-1"},
				"state": {loc.Query().Get("state")},
			}, stateCookie)
			if rec.Code != http.StatusFound {
				t.Fatalf("Callback status = %d, want %d (body %q)", rec.Code, http.StatusFound, rec.Body.String())
			}

			internalToken, internalUserinfo := internal.counts()
			publicToken := public.tokenCallCount()
			if tc.wantInternal {
				if internalToken != 1 {
					t.Errorf("internal token endpoint called %d times, want 1", internalToken)
				}
				if internalUserinfo != 1 {
					t.Errorf("internal userinfo endpoint called %d times, want 1", internalUserinfo)
				}
				if publicToken != 0 {
					t.Errorf("public token endpoint called %d times, want 0", publicToken)
				}
			} else {
				if internalToken != 0 {
					t.Errorf("internal token endpoint called %d times without an internal issuer, want 0", internalToken)
				}
				if publicToken != 1 {
					t.Errorf("public token endpoint called %d times, want 1", publicToken)
				}
			}
		})
	}
}
