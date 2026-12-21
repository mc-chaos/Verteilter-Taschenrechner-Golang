package main

import (
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
)

// TestNewOIDCHandler_PublicPKCEClientWithoutSecret asserts the documented
// contract that calc-webui is a public client using PKCE S256: an issuer and
// a client ID are enough to enable OIDC, a client secret is optional. With a
// missing secret the handler must still be built instead of disabling auth.
func TestNewOIDCHandler_PublicPKCEClientWithoutSecret(t *testing.T) {
	t.Setenv("RAUTHY_ISSUER_URL", "http://localhost:8080/auth/v1")
	t.Setenv("RAUTHY_CLIENT_ID", "calc-webui")
	t.Setenv("RAUTHY_CLIENT_SECRET", "")
	t.Setenv("RAUTHY_REDIRECT_URI", "http://localhost:8080/auth/callback")

	if h := newOIDCHandler(":8080", auth.NewMemoryStore()); h == nil {
		t.Fatal("newOIDCHandler() = nil although issuer and client ID are set and calc-webui is a public PKCE client; auth must stay enabled without a client secret")
	}
}
