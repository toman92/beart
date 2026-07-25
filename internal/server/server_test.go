package server_test

import (
	"context"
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
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

func TestTLSServer_HelloCreateListAuditActor(t *testing.T) {
	// BRT-99: TLS mutation + audit attribution on server chain.
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)

	cfg := server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	}

	srv, tokens, err := server.NewForTest(cfg)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()

	addr := srv.Addr()
	if addr == "" {
		t.Fatal("empty listen address")
	}

	roots := x509.NewCertPool()
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatalf("read cert: %v", err)
	}
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("failed to parse test CA")
	}

	dialCfg := client.DialConfig{
		Network: client.NetworkTLS,
		Address: addr,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 5 * time.Second,
	}

	cl, err := client.NewClientDial(dialCfg, tokens.AgentToken)
	if err != nil {
		t.Fatalf("NewClientDial: %v", err)
	}
	defer cl.Close()

	if cl.Actor().ID == "" {
		t.Fatal("expected authenticated actor from session.hello")
	}
	actorID := cl.Actor().ID

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var project proto.Project
	if err := cl.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{
		Name:       "Server Test",
		Identifier: "SRV",
	}, &project); err != nil {
		t.Fatalf("project.create: %v", err)
	}

	var issue proto.Issue
	if err := cl.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID: project.ID,
		Title:     "TLS issue",
	}, &issue); err != nil {
		t.Fatalf("issue.create: %v", err)
	}

	var list proto.PageResponse[proto.Issue]
	listParams := proto.IssueListParams{}
	listParams.Limit = 50
	listParams.Filter = proto.Filter{ProjectID: project.ID}
	if err := cl.Call(ctx, proto.MethodIssueList, listParams, &list); err != nil {
		t.Fatalf("issue.list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != issue.ID {
		t.Fatalf("unexpected list: %+v", list.Items)
	}

	var activities proto.PageResponse[proto.Activity]
	actParams := proto.AuditListActivitiesParams{IssueID: issue.ID}
	actParams.Limit = 50
	if err := cl.Call(ctx, proto.MethodAuditListActivities, actParams, &activities); err != nil {
		t.Fatalf("audit.list_activities: %v", err)
	}
	if len(activities.Items) == 0 {
		t.Fatal("expected audit activities for created issue")
	}
	for _, a := range activities.Items {
		if a.ActorID != actorID {
			t.Fatalf("activity %s actor_id=%q, want %q", a.ID, a.ActorID, actorID)
		}
	}

	select {
	case err := <-errCh:
		if err != nil && err != context.Canceled {
			t.Fatalf("Serve exited: %v", err)
		}
	default:
	}
}

// BRT-99: protocol version negotiation still enforced on TLS clients.
func TestTLSServer_ProtocolVersionRejected(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)
	srv, tokens, err := server.NewForTest(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	go func() { _ = srv.Serve() }()

	roots := x509.NewCertPool()
	certPEM, _ := os.ReadFile(certFile)
	roots.AppendCertsFromPEM(certPEM)
	dialCfg := client.DialConfig{
		Network: client.NetworkTLS,
		Address: srv.Addr(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 5 * time.Second,
	}

	_, err = client.NewClientDialProtocol(dialCfg, tokens.AgentToken, 999)
	if err == nil {
		t.Fatal("expected unsupported protocol version error")
	}
}

// BRT-100: stopping the server yields a clean client error (no hang beyond dial/request timeout).
func TestTLSServer_ShutdownMidFlightCleanError(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)
	srv, tokens, err := server.NewForTest(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()

	roots := x509.NewCertPool()
	certPEM, _ := os.ReadFile(certFile)
	roots.AppendCertsFromPEM(certPEM)
	dialCfg := client.DialConfig{
		Network: client.NetworkTLS,
		Address: srv.Addr(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 2 * time.Second,
	}

	cl, err := client.NewClientDial(dialCfg, tokens.AgentToken)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	cl.Close()

	deadline := time.Now().Add(3 * time.Second)
	var dialErr error
	for time.Now().Before(deadline) {
		_, dialErr = client.NewClientDial(dialCfg, tokens.AgentToken)
		if dialErr != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if dialErr == nil {
		t.Fatal("expected dial error after server shutdown")
	}
}

// BRT-100: personal unix path remains independent of a remote TLS server instance.
func TestPersonalUnixUnaffectedByRemoteServerPresence(t *testing.T) {
	// Documented guarantee: machines with a personal dataset keep using UDS when
	// BEART_REMOTE is unset. DialConfigFromEnv without BEART_REMOTE must select unix.
	t.Setenv("BEART_REMOTE", "")
	t.Setenv("BEART_SOCKET_PATH", "/tmp/beart-personal-brt100.sock")
	cfg, err := client.DialConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Network != client.NetworkUnix {
		t.Fatalf("network=%s", cfg.Network)
	}
	if cfg.Address != "/tmp/beart-personal-brt100.sock" {
		t.Fatalf("address=%s", cfg.Address)
	}
}

func TestTLSServer_RefuseMissingTLSFiles(t *testing.T) {
	_, err := server.New(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     t.TempDir(),
		TenantID:    "default",
		TLSCertFile: "",
		TLSKeyFile:  "",
	})
	if err == nil {
		t.Fatal("expected error when TLS cert/key missing")
	}
}

func writeTestCert(t *testing.T, dir string) (certFile, keyFile string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}

	certFile = filepath.Join(dir, "cert.pem")
	keyFile = filepath.Join(dir, "key.pem")

	certOut, err := os.Create(certFile)
	if err != nil {
		t.Fatalf("create cert file: %v", err)
	}
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatalf("encode cert: %v", err)
	}
	certOut.Close()

	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	keyOut, err := os.Create(keyFile)
	if err != nil {
		t.Fatalf("create key file: %v", err)
	}
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}); err != nil {
		t.Fatalf("encode key: %v", err)
	}
	keyOut.Close()
	_ = os.Chmod(keyFile, 0600)

	return certFile, keyFile
}
