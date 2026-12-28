package backend

// Contract tests for the TLS/gRPC transport (TASK-34.8; SPECS 7.2, FR-019,
// FR-022; ADR-014; architecture 7). Implemented by smith; the pinned seam is:
//
//   - func GenerateCertificates(certPath, keyPath, caPath, serverName string) error
//     generates a runtime CA and a server certificate/key valid for serverName
//     and writes them as PEM to the given paths (BACKEND_GRPC_TLS_* under
//     /run/grpc-tls in production).
//   - func LoadServerTLS(certPath, keyPath string) (*tls.Config, error)
//   - func NewGRPCServer(svc grpcapi.CalculatorServer, tlsCfg *tls.Config) *grpc.Server
//     registers the Calculator service and enforces MaxRecvMsgSize 64 KiB.
//     A nil tlsCfg yields an insecure server (unit-test convenience only).
//
// The spec requires TLS with runtime-generated certificates; it does NOT
// require client certificates, so "invalid client" here means a client that
// does not trust the runtime CA (or speaks plaintext). All certificates are
// generated into t.TempDir(); no external services are involved.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

type tlsPaths struct{ cert, key, ca string }

func generateTestCerts(t *testing.T, serverName string) tlsPaths {
	t.Helper()
	dir := t.TempDir()
	p := tlsPaths{
		cert: filepath.Join(dir, "backend.crt"),
		key:  filepath.Join(dir, "backend.key"),
		ca:   filepath.Join(dir, "ca.crt"),
	}
	if err := GenerateCertificates(p.cert, p.key, p.ca, serverName); err != nil {
		t.Fatalf("GenerateCertificates = %v, want success", err)
	}
	return p
}

func readCertFile(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		t.Fatalf("%s is not PEM-encoded", path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse certificate %s: %v", path, err)
	}
	return cert
}

func caPool(t *testing.T, caPath string) *x509.CertPool {
	t.Helper()
	raw, err := os.ReadFile(caPath)
	if err != nil {
		t.Fatalf("read CA %s: %v", caPath, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		t.Fatalf("CA %s is not usable PEM", caPath)
	}
	return pool
}

// startTLSServer serves svc over TLS on a loopback listener and returns its
// address. The server is stopped on test cleanup.
func startTLSServer(t *testing.T, svc grpcapi.CalculatorServer, p tlsPaths) string {
	t.Helper()
	tlsCfg, err := LoadServerTLS(p.cert, p.key)
	if err != nil {
		t.Fatalf("LoadServerTLS = %v, want success", err)
	}
	srv := NewGRPCServer(svc, tlsCfg)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

func dialWithTLS(t *testing.T, addr string, tlsCfg *tls.Config) grpcapi.CalculatorClient {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	if err != nil {
		t.Fatalf("grpc.NewClient = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return grpcapi.NewCalculatorClient(conn)
}

func TestGenerateCertificatesWritesValidChain(t *testing.T) {
	p := generateTestCerts(t, "backend")

	if _, err := tls.LoadX509KeyPair(p.cert, p.key); err != nil {
		t.Fatalf("cert/key pair does not load: %v", err)
	}
	caCert := readCertFile(t, p.ca)
	if !caCert.IsCA {
		t.Fatal("CA certificate has IsCA=false, want a CA certificate")
	}
	serverCert := readCertFile(t, p.cert)
	if err := serverCert.CheckSignatureFrom(caCert); err != nil {
		t.Fatalf("server certificate is not signed by the generated CA: %v", err)
	}
	now := time.Now()
	if now.Before(serverCert.NotBefore) || now.After(serverCert.NotAfter) {
		t.Fatalf("server certificate validity %v..%v does not cover now", serverCert.NotBefore, serverCert.NotAfter)
	}
	if _, err := serverCert.Verify(x509.VerifyOptions{
		Roots:       caPool(t, p.ca),
		DNSName:     "backend",
		CurrentTime: now,
	}); err != nil {
		t.Fatalf("server certificate does not verify for serverName backend: %v", err)
	}
	if _, err := serverCert.Verify(x509.VerifyOptions{
		Roots:       caPool(t, p.ca),
		DNSName:     "other-host",
		CurrentTime: now,
	}); err == nil {
		t.Fatal("server certificate verifies for a wrong DNS name, want it bound to serverName")
	}
}

func TestGenerateCertificatesRejectsUnwritablePath(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-dir", "backend.crt")
	err := GenerateCertificates(missing, filepath.Join(dir, "backend.key"), filepath.Join(dir, "ca.crt"), "backend")
	if err == nil {
		t.Fatal("GenerateCertificates with unwritable cert path = nil error, want an error")
	}
}

func TestLoadServerTLS(t *testing.T) {
	p := generateTestCerts(t, "backend")
	cfg, err := LoadServerTLS(p.cert, p.key)
	if err != nil {
		t.Fatalf("LoadServerTLS = %v, want success", err)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatalf("tls.Config carries %d certificates, want 1", len(cfg.Certificates))
	}
	if _, err := LoadServerTLS(filepath.Join(t.TempDir(), "missing.crt"), p.key); err == nil {
		t.Fatal("LoadServerTLS with missing cert = nil error, want an error")
	}
}

func TestSubmitCalculationOverTLS(t *testing.T) {
	p := generateTestCerts(t, "backend")
	svc, fs, fp, _ := newService(t, "calculations")
	addr := startTLSServer(t, svc, p)

	client := dialWithTLS(t, addr, &tls.Config{RootCAs: caPool(t, p.ca), ServerName: "backend"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := client.SubmitCalculation(ctx, submitRequest("+", "2", "3"))
	if err != nil {
		t.Fatalf("SubmitCalculation over TLS = %v, want success", err)
	}
	if !resp.GetAccepted() || resp.GetCalculationId() == "" {
		t.Fatalf("response = %+v, want accepted with calculation_id", resp)
	}
	if len(fs.saved()) != 1 {
		t.Fatalf("store.Save called %d times, want 1", len(fs.saved()))
	}
	if streams, _ := fp.published(); len(streams) != 1 {
		t.Fatalf("Publish called %d times, want 1", len(streams))
	}
}

func TestGRPCRejectsOversizedRequest(t *testing.T) {
	p := generateTestCerts(t, "backend")
	svc, fs, fp, _ := newService(t, "calculations")
	addr := startTLSServer(t, svc, p)
	client := dialWithTLS(t, addr, &tls.Config{RootCAs: caPool(t, p.ca), ServerName: "backend"})

	// ~70 KB request message > 64 KiB MaxRecvMsgSize: the transport must
	// reject it with ResourceExhausted before the handler validates anything.
	req := submitRequest("+", strings.Repeat("9", 70000), "3")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.SubmitCalculation(ctx, req)
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("oversized request code = %v, want ResourceExhausted (FR-022)", status.Code(err))
	}
	if len(fs.saved()) != 0 {
		t.Fatalf("store.Save called %d times for oversized request, want 0", len(fs.saved()))
	}
	if streams, _ := fp.published(); len(streams) != 0 {
		t.Fatalf("Publish called %d times for oversized request, want 0", len(streams))
	}
}

func TestGRPCBelowSizeLimitReachesValidation(t *testing.T) {
	p := generateTestCerts(t, "backend")
	svc, _, _, _ := newService(t, "calculations")
	addr := startTLSServer(t, svc, p)
	client := dialWithTLS(t, addr, &tls.Config{RootCAs: caPool(t, p.ca), ServerName: "backend"})

	// ~60 KB < 64 KiB: the message passes the transport limit and the handler
	// rejects the 60000-digit operand with InvalidArgument. This pins the
	// limit at 64 KiB, not smaller.
	req := submitRequest("+", strings.Repeat("9", 60000), "3")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.SubmitCalculation(ctx, req)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("60 KB request code = %v, want InvalidArgument from validation", status.Code(err))
	}
}

func TestGRPCRejectsClientsWithoutRuntimeCA(t *testing.T) {
	p := generateTestCerts(t, "backend")
	svc, _, _, _ := newService(t, "calculations")
	addr := startTLSServer(t, svc, p)

	wrong := generateTestCerts(t, "backend") // unrelated runtime CA

	cases := []struct {
		name  string
		creds credentials.TransportCredentials
	}{
		{"system roots only", credentials.NewTLS(&tls.Config{ServerName: "backend"})},
		{"unrelated CA", credentials.NewTLS(&tls.Config{RootCAs: caPool(t, wrong.ca), ServerName: "backend"})},
		{"plaintext", insecure.NewCredentials()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(tc.creds))
			if err != nil {
				t.Fatalf("grpc.NewClient = %v", err)
			}
			defer func() { _ = conn.Close() }()
			client := grpcapi.NewCalculatorClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			resp, err := client.SubmitCalculation(ctx, submitRequest("+", "2", "3"))
			if err == nil {
				t.Fatalf("client without the runtime CA succeeded: %+v, want a TLS failure", resp)
			}
			if status.Code(err) != codes.Unavailable {
				t.Fatalf("untrusted client code = %v, want Unavailable", status.Code(err))
			}
		})
	}
}
