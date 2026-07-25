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
