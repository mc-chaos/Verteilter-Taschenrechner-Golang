package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Contract asserted by this file:
//   - The discovery request targets the internal issuer when
//     InternalIssuerURL is set; the public issuer is not contacted.
//   - The browser redirect still points at the public authorization
//     endpoint, because the discovery document advertises public endpoints.
//
// In the E2E stack the public issuer is http://localhost:8080, which inside
// the frontend container points at the frontend itself. Discovery against the
// public URL therefore answers 502; only the internal URL reaches Rauthy.

// discoveryIdP serves a discovery document and counts how often it was
// fetched. The advertised base is set after the server starts, because the
// document's endpoints may live on a different server than the discovery.
type discoveryIdP struct {
	server *httptest.Server

	mu             sync.Mutex
	base           string
	discoveryCalls int
}

func newDiscoveryIdP(t *testing.T) *discoveryIdP {
	t.Helper()
	f := &discoveryIdP{}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.discoveryCalls++
		base := f.base
		f.mu.Unlock()
		writeJSON(w, map[string]string{
			"issuer":                 base,
			"authorization_endpoint": base + "/authorize",
			"token_endpoint":         base + "/token",
			"userinfo_endpoint":      base + "/userinfo",
		})
	})

	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

// advertise sets the base URL the discovery document reports for its
// endpoints.
func (f *discoveryIdP) advertise(base string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.base = base
}

func (f *discoveryIdP) discoveryCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.discoveryCalls
}

func TestOIDCHandler_DiscoveryUsesInternalIssuer(t *testing.T) {
	public := newDiscoveryIdP(t)
	internal := newDiscoveryIdP(t)

	// Both discovery documents advertise the public endpoints: the browser
	// must be redirected to the public issuer even though the server fetches
	// the document from the internal one.
	public.advertise(public.server.URL)
	internal.advertise(public.server.URL)

	cfg := OIDCConfig{
		IssuerURL:         public.server.URL,
		InternalIssuerURL: internal.server.URL,
		ClientID:          "calc-frontend",
		RedirectURI:       "http://calc.example.test/auth/callback",
	}
	h := NewOIDCHandler(cfg, NewMemoryStore(), public.server.Client())

	loc, _ := login(t, h)

	if got := internal.discoveryCallCount(); got != 1 {
		t.Errorf("internal discovery endpoint called %d times, want 1", got)
	}
	if got := public.discoveryCallCount(); got != 0 {
		t.Errorf("public discovery endpoint called %d times, want 0", got)
	}
	if want := public.server.URL + "/authorize"; !strings.HasPrefix(loc.String(), want) {
		t.Errorf("Login Location = %q, want it to start with the public authorization endpoint %q", loc, want)
	}
}
