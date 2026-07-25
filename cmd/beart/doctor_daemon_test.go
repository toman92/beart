package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

// BRT-107: doctor must not call daemon.status with an agent token (caps deny daemon.*).
func TestDoctorDaemonCheck_AgentUsesSessionPing(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeLocalhostCertFiles(t, dir, time.Now().Add(30*24*time.Hour))

	srv, tokens, err := server.NewForTest(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	go func() { _ = srv.Serve() }()

	roots := x509.NewCertPool()
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatal(err)
	}
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("parse cert")
	}

	cl, err := client.NewClientDial(client.DialConfig{
		Network: client.NetworkTLS,
		Address: srv.Addr(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 5 * time.Second,
	}, tokens.AgentToken)
	if err != nil {
		t.Fatalf("dial agent: %v", err)
	}
	defer cl.Close()

	if cl.Actor().Kind != proto.ActorKindAgent {
		t.Fatalf("kind=%s", cl.Actor().Kind)
	}

	// Confirm the old probe still fails (capability model unchanged).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var status proto.DaemonStatusResult
	if err := cl.Call(ctx, proto.MethodDaemonStatus, nil, &status); err == nil {
		t.Fatal("expected daemon.status denied for agent")
	}

	check := doctorDaemonCheck(cl)
	if !check.OK {
		t.Fatalf("doctorDaemonCheck: %+v", check)
	}
	if !strings.Contains(check.Detail, "session.ping") {
		t.Fatalf("Detail=%q", check.Detail)
	}
}

func TestDoctorDaemonCheck_UserUsesDaemonStatus(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeLocalhostCertFiles(t, dir, time.Now().Add(30*24*time.Hour))

	srv, tokens, err := server.NewForTest(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	go func() { _ = srv.Serve() }()

	roots := x509.NewCertPool()
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatal(err)
	}
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("parse cert")
	}

	cl, err := client.NewClientDial(client.DialConfig{
		Network: client.NetworkTLS,
		Address: srv.Addr(),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: "localhost",
		},
		Timeout: 5 * time.Second,
	}, tokens.UserToken)
	if err != nil {
		t.Fatalf("dial user: %v", err)
	}
	defer cl.Close()

	check := doctorDaemonCheck(cl)
	if !check.OK {
		t.Fatalf("doctorDaemonCheck: %+v", check)
	}
	if !strings.Contains(check.Detail, "v") {
		t.Fatalf("expected version detail, got %q", check.Detail)
	}
	if strings.Contains(check.Detail, "session.ping") {
		t.Fatalf("user path should use daemon.status, got %q", check.Detail)
	}
}

func writeLocalhostCertFiles(t *testing.T, dir string, notAfter time.Time) (certFile, keyFile string) {
	t.Helper()
	certPEM, keyPEM := writeLocalhostCert(t, dir, notAfter)
	certFile = filepath.Join(dir, "server-cert.pem")
	keyFile = filepath.Join(dir, "server-key.pem")
	if err := os.WriteFile(certFile, certPEM, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}
