package backend

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"math/big"
	"os"
	"time"
)

// certificateValidity bounds the runtime-generated certificates: issued one
// hour in the past to absorb clock skew and valid for one year.
const certificateValidity = 365 * 24 * time.Hour

// p256OID is secp256r1 (NIST P-256), the named curve of the generated keys.
var p256OID = asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7}

// GenerateCertificates creates a runtime CA and a server certificate/key valid
// for serverName, writing PEM data to caPath, certPath and keyPath. The server
// certificate is signed by the generated CA. Any write failure (for example an
// unwritable path) is returned.
func GenerateCertificates(certPath, keyPath, caPath, serverName string) error {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "calculator-backend-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(certificateValidity),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	if err := writePEM(caPath, "CERTIFICATE", caDER, 0o644); err != nil {
		return err
	}

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serverTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: serverName},
		DNSNames:              []string{serverName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(certificateValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTemplate, caTemplate, &serverKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	if err := writePEM(certPath, "CERTIFICATE", serverDER, 0o644); err != nil {
		return err
	}

	// Encode the server key in SEC1 form (RFC 5915) so tls.LoadX509KeyPair
	// accepts it. The scalar is obtained as fixed-length big-endian bytes
	// (SEC 1 raw form), the non-deprecated encoding of the key value.
	d, err := serverKey.Bytes()
	if err != nil {
		return err
	}
	keyDER, err := asn1.Marshal(struct {
		Version  int
		Key      []byte
		CurveOID asn1.ObjectIdentifier `asn1:"optional,explicit,tag:0"`
	}{
		Version:  1,
		Key:      d,
		CurveOID: p256OID,
	})
	if err != nil {
		return err
	}
	// The key is private material: restrict it to the owner (0o600).
	return writePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600)
}

// LoadServerTLS loads the certificate/key pair from the given paths and
// returns a server tls.Config presenting that single certificate. TLS 1.2 is
// pinned as the explicit minimum (matching crypto/tls' server default);
// TLS 1.3 remains the negotiated maximum.
func LoadServerTLS(certPath, keyPath string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	}, nil
}

// writePEM encodes der as a PEM block of the given type and writes it to path
// with the given permission bits. Certificates use 0o644 (public); key files
// must use 0o600 (owner only).
func writePEM(path, typ string, der []byte, mode os.FileMode) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), mode)
}
