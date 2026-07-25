package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
)

func TestDoctorRemoteTLSCheckDial_OK(t *testing.T) {
	ln, roots := startTLS13Listener(t, time.Now().Add(30*24*time.Hour))
	defer ln.Close()

	check := doctorRemoteTLSCheckDial(client.DialConfig{
		Network: client.NetworkTLS,
		Address: ln.Addr().String(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 3 * time.Second,
	})
	if !check.OK || check.Warning {
		t.Fatalf("expected OK without warning, got %+v", check)
	}
	if !strings.Contains(check.Detail, "TLS 1.3") {
		t.Fatalf("Detail=%q", check.Detail)
	}
}

func TestDoctorRemoteTLSCheckDial_ExpiringWarn(t *testing.T) {
	ln, roots := startTLS13Listener(t, time.Now().Add(3*24*time.Hour))
	defer ln.Close()

	check := doctorRemoteTLSCheckDial(client.DialConfig{
		Network: client.NetworkTLS,
		Address: ln.Addr().String(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 3 * time.Second,
	})
	if !check.OK || !check.Warning {
		t.Fatalf("expected warn for soon-expiring cert, got %+v", check)
	}
}

func TestDoctorRemoteTLSCheckDial_Unreachable(t *testing.T) {
	check := doctorRemoteTLSCheckDial(client.DialConfig{
		Network: client.NetworkTLS,
		Address: "127.0.0.1:1",
		TLSConfig: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true,
			ServerName:         "localhost",
		},
		Timeout: 500 * time.Millisecond,
	})
	if check.OK {
		t.Fatalf("expected failure, got %+v", check)
	}
}

func TestDoctorRemoteTLSCheck_BadURL(t *testing.T) {
	check := doctorRemoteTLSCheck("http://nope")
	if check.OK {
		t.Fatalf("expected parse failure, got %+v", check)
	}
}

func TestDoctorListenSafetyHint(t *testing.T) {
	c := doctorListenSafetyHint()
	if !c.OK || c.Warning {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(c.Detail, "plaintext") {
		t.Fatalf("Detail=%q", c.Detail)
	}
}

func TestRunDoctorChecks_IncludesRemoteTLSWhenEnvSet(t *testing.T) {
	ln, roots := startTLS13Listener(t, time.Now().Add(30*24*time.Hour))
	defer ln.Close()

	// Point system CA path via custom dial is not used by runDoctorChecks —
	// use a public-style address that will fail verify OR inject via BEART_REMOTE
	// against our listener with InsecureSkipVerify unavailable.
	// Instead verify the wiring path: when BEART_REMOTE is set, named checks appear.
	t.Setenv("BEART_REMOTE", "tls://127.0.0.1:"+portOf(ln))
	// Ensure dial fails closed on cert verify (self-signed) but check is still present.
	_ = roots

	checks := runDoctorChecks("")
	var remote, listen *doctorCheck
	for i := range checks {
		switch checks[i].Name {
		case "remote TLS":
			remote = &checks[i]
		case "server listen safety":
			listen = &checks[i]
		}
	}
	if remote == nil {
		t.Fatal("missing remote TLS check when BEART_REMOTE set")
	}
	if listen == nil {
		t.Fatal("missing server listen safety check when BEART_REMOTE set")
	}
	if !listen.OK {
		t.Fatalf("listen hint should be OK: %+v", *listen)
	}
	// Socket should be skipped in connected mode.
	for _, c := range checks {
		if c.Name == "socket" && strings.Contains(c.Detail, "BEART_REMOTE") {
			return
		}
	}
	t.Fatal("expected socket skip detail when BEART_REMOTE set")
}

func portOf(ln net.Listener) string {
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

func startTLS13Listener(t *testing.T, notAfter time.Time) (net.Listener, *x509.CertPool) {
	t.Helper()
	dir := t.TempDir()
	certPEM, keyPEM := writeLocalhostCert(t, dir, notAfter)
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.(*tls.Conn).Handshake()
			_ = c.Close()
		}
	}()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("append root")
	}
	return ln, roots
}

func writeLocalhostCert(t *testing.T, dir string, notAfter time.Time) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})
	_ = os.WriteFile(filepath.Join(dir, "cert.pem"), certPEM, 0600)
	_ = os.WriteFile(filepath.Join(dir, "key.pem"), keyPEM, 0600)
	return certPEM, keyPEM
}
