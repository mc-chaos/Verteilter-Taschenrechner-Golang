package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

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

// TestGRPCTransportCredentialsInsecureByDefault pins that, without a CA path,
// the backend gRPC connection stays plaintext (local development).
func TestGRPCTransportCredentialsInsecureByDefault(t *testing.T) {
	creds, err := grpcTransportCredentials("", "backend")
	if err != nil {
		t.Fatalf("grpcTransportCredentials(\"\") error = %v, want nil", err)
	}
	if got := creds.Info().SecurityProtocol; got != "insecure" {
		t.Errorf("SecurityProtocol = %q, want %q", got, "insecure")
	}
}

// TestGRPCTransportCredentialsTLSWithSelfSignedCert proves the TLS helper
// accepts a temporary self-signed certificate with SAN "backend" and builds
// TLS credentials.
func TestGRPCTransportCredentialsTLSWithSelfSignedCert(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.crt")
	if err := os.WriteFile(path, selfSignedCertificate(t, "backend", []string{"backend"}), 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}

	creds, err := grpcTransportCredentials(path, "backend")
	if err != nil {
		t.Fatalf("grpcTransportCredentials() error = %v, want nil", err)
	}
	if got := creds.Info().SecurityProtocol; got != "tls" {
		t.Errorf("SecurityProtocol = %q, want %q", got, "tls")
	}
}

// TestGRPCTransportCredentialsRejectsMissingCAFile pins that a configured CA
// path that does not exist fails loudly instead of falling back to plaintext.
func TestGRPCTransportCredentialsRejectsMissingCAFile(t *testing.T) {
	_, err := grpcTransportCredentials(filepath.Join(t.TempDir(), "missing.crt"), "backend")
	if err == nil {
		t.Fatal("grpcTransportCredentials() error = nil, want an error for a missing CA file")
	}
}

// TestGRPCTransportCredentialsRejectsInvalidPEM pins that a CA file without a
// parseable certificate fails loudly instead of falling back to plaintext.
func TestGRPCTransportCredentialsRejectsInvalidPEM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.crt")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	_, err := grpcTransportCredentials(path, "backend")
	if err == nil {
		t.Fatal("grpcTransportCredentials() error = nil, want an error for invalid PEM")
	}
}

// selfSignedCertificate returns a PEM-encoded, self-signed X.509 certificate
// for the given common name and DNS SANs, valid around now.
func selfSignedCertificate(t *testing.T, commonName string, dnsNames []string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: commonName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              dnsNames,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
