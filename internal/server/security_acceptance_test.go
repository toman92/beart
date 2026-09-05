package server_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

// Security acceptance tests for connected-mode §10 criteria (BRT-102; was docs/cloud/03).

func TestSec10_RefusePlaintextAndTLS12(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)

	_, err := server.New(server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: "",
		TLSKeyFile:  "",
	})
	if err == nil || !strings.Contains(err.Error(), "plaintext") {
		t.Fatalf("expected plaintext forbidden error, got %v", err)
	}

	cfg := server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	}
	srv, _, err := server.NewForTest(cfg)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	defer shutdownServer(t, srv)
	go func() { _ = srv.Serve() }()

	// TLS 1.2 client must fail against TLS 1.3-only server.
	conn, err := tls.DialWithDialer(
		&net.Dialer{Timeout: 2 * time.Second},
		"tcp",
		srv.Addr(),
		&tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS12,
			MaxVersion:         tls.VersionTLS12,
			ServerName:         "localhost",
		},
	)
	if err == nil {
		conn.Close()
		t.Fatal("expected TLS 1.2 dial to fail against TLS 1.3-only server")
	}
}

func TestSec10_ParseRemoteRequiresTLSIdentity(t *testing.T) {
	cfg, err := client.ParseRemoteURL("tls://beart.example:8443")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify {
		t.Fatal("expected TLS config with certificate verification enabled")
	}
	if cfg.TLSConfig.ServerName != "beart.example" {
		t.Fatalf("ServerName=%q", cfg.TLSConfig.ServerName)
	}
	if cfg.TLSConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("MinVersion=%v", cfg.TLSConfig.MinVersion)
	}
	if _, err := client.ParseRemoteURL("tcp://beart.example:8443"); err == nil {
		t.Fatal("expected non-tls scheme rejected")
	}
}

func TestSec10_PersonalDaemonAFUNIXOnly(t *testing.T) {
	unitPath := filepath.Join("..", "..", "deploy", "systemd", "beart-daemon.service")
	data, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatalf("read systemd unit: %v", err)
	}
	if !strings.Contains(string(data), "RestrictAddressFamilies=AF_UNIX") {
		t.Fatal("personal beartd unit must RestrictAddressFamilies=AF_UNIX (no WAN listen)")
	}
}

func TestSec10_AuthFailClosedAndDenySet(t *testing.T) {
	srv, tokens, dialCfg := startTestServer(t, server.Config{TenantID: "sec-auth"})

	badErr := dialErr(t, dialCfg, "bt_"+strings.Repeat("00", 32))
	if badErr == nil {
		t.Fatal("expected bad token to fail")
	}
	msg := badErr.Error()
	for _, leak := range []string{"SELECT", "INSERT", "hmac", "token_hash", "data.db"} {
		if strings.Contains(strings.ToLower(msg), strings.ToLower(leak)) {
			t.Fatalf("auth error leaked %q: %s", leak, msg)
		}
	}

	cl, err := client.NewClientDial(dialCfg, tokens.AgentToken)
	if err != nil {
		t.Fatalf("agent dial: %v", err)
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, method := range []string{
		proto.MethodDaemonBackup,
		proto.MethodAgentAdd,
		proto.MethodUserAdd,
		proto.MethodAuditVerify,
		proto.MethodIssueRestore,
	} {
		err := cl.Call(ctx, method, map[string]any{}, &map[string]any{})
		if err == nil {
			t.Fatalf("agent should be denied %s", method)
		}
		if !errors.Is(err, client.ErrCapabilityDenied) && !strings.Contains(err.Error(), "capability") {
			t.Fatalf("%s: want capability denied, got %v", method, err)
		}
	}
	_ = srv
}

func TestSec10_TenantIsolation(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)
	dataDir := filepath.Join(dir, "data")

	a, tokensA, dialA := startTestServerWith(t, server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     dataDir,
		TenantID:    "tenant-a",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	b, tokensB, dialB := startTestServerWith(t, server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     dataDir,
		TenantID:    "tenant-b",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	defer shutdownServer(t, a)
	defer shutdownServer(t, b)

	clA, err := client.NewClientDial(dialA, tokensA.AgentToken)
	if err != nil {
		t.Fatal(err)
	}
	defer clA.Close()
	clB, err := client.NewClientDial(dialB, tokensB.AgentToken)
	if err != nil {
		t.Fatal(err)
	}
	defer clB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var projA proto.Project
	if err := clA.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{
		Name: "Tenant A Only", Identifier: "TNA",
	}, &projA); err != nil {
		t.Fatalf("create A: %v", err)
	}
	secretTitle := "SECRET_TENANT_A_ISSUE_XYZ"
	var issueA proto.Issue
	if err := clA.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID: projA.ID, Title: secretTitle,
	}, &issueA); err != nil {
		t.Fatalf("issue A: %v", err)
	}

	var listB proto.PageResponse[proto.Issue]
	params := proto.IssueListParams{}
	params.Limit = 50
	if err := clB.Call(ctx, proto.MethodIssueList, params, &listB); err != nil {
		t.Fatalf("list B: %v", err)
	}
	for _, it := range listB.Items {
		if it.ID == issueA.ID || it.Title == secretTitle {
			t.Fatalf("tenant B saw tenant A issue: %+v", it)
		}
	}

	var got proto.Issue
	err = clB.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: issueA.ID}, &got)
	if err == nil {
		t.Fatal("tenant B must not get tenant A issue by id")
	}
}

func TestSec10_RevokeDropsSession(t *testing.T) {
	srv, tokens, dialCfg := startTestServer(t, server.Config{TenantID: "sec-revoke", RatePerMinute: 600})

	agentCl, err := client.NewClientDial(dialCfg, tokens.AgentToken)
	if err != nil {
		t.Fatal(err)
	}
	defer agentCl.Close()
	agentID := agentCl.Actor().ID

	userCl, err := client.NewClientDial(dialCfg, tokens.UserToken)
	if err != nil {
		t.Fatal(err)
	}
	defer userCl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := userCl.Call(ctx, proto.MethodAgentRevoke, proto.AgentRevokeParams{ID: agentID}, &map[string]any{}); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	// Existing agent session must fail on next RPC (refreshActor).
	err = agentCl.Call(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &proto.PageResponse[proto.Project]{})
	if err == nil {
		t.Fatal("expected revoked agent session to fail on next call")
	}

	// New dials with revoked token must fail.
	if dialErr(t, dialCfg, tokens.AgentToken) == nil {
		t.Fatal("expected new dial with revoked token to fail")
	}
	_ = srv
}

func TestSec10_RemoteRateLimit(t *testing.T) {
	_, tokens, dialCfg := startTestServer(t, server.Config{TenantID: "sec-rl", RatePerMinute: 3})

	cl, err := client.NewClientDial(dialCfg, tokens.UserToken)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var proj proto.Project
	if err := cl.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{
		Name: "RL", Identifier: "RLT",
	}, &proj); err != nil {
		t.Fatalf("project: %v", err)
	}

	hitLimit := false
	for i := 0; i < 20; i++ {
		var issue proto.Issue
		err := cl.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
			ProjectID: proj.ID,
			Title:     "rl",
		}, &issue)
		if err == nil {
			continue
		}
		if errors.Is(err, client.ErrRateLimited) || strings.Contains(err.Error(), "rate") {
			hitLimit = true
			break
		}
		t.Fatalf("unexpected error: %v", err)
	}
	if !hitLimit {
		t.Fatal("expected rate limit on remote writes")
	}
}

func startTestServer(t *testing.T, partial server.Config) (*server.Server, server.BootstrapTokens, client.DialConfig) {
	t.Helper()
	dir := t.TempDir()
	certFile, keyFile := writeTestCert(t, dir)
	cfg := server.Config{
		ListenAddr:    "127.0.0.1:0",
		DataDir:       filepath.Join(dir, "data"),
		TenantID:      partial.TenantID,
		TLSCertFile:   certFile,
		TLSKeyFile:    keyFile,
		RatePerMinute: partial.RatePerMinute,
	}
	if cfg.TenantID == "" {
		cfg.TenantID = "default"
	}
	return startTestServerWith(t, cfg)
}

func startTestServerWith(t *testing.T, cfg server.Config) (*server.Server, server.BootstrapTokens, client.DialConfig) {
	t.Helper()
	srv, tokens, err := server.NewForTest(cfg)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	t.Cleanup(func() { shutdownServer(t, srv) })
	go func() { _ = srv.Serve() }()

	roots := x509.NewCertPool()
	certPEM, err := os.ReadFile(cfg.TLSCertFile)
	if err != nil {
		t.Fatal(err)
	}
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("parse cert")
	}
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
	return srv, tokens, dialCfg
}

func shutdownServer(t *testing.T, srv *server.Server) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func dialErr(t *testing.T, dialCfg client.DialConfig, token string) error {
	t.Helper()
	cl, err := client.NewClientDial(dialCfg, token)
	if err != nil {
		return err
	}
	cl.Close()
	return nil
}
