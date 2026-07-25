package server_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

// BRT-105: bootstrap admin mints a human; human mutations audit under their actor_id.
func TestMultiHuman_MintAndAuditDistinctActors(t *testing.T) {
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

	admin, err := client.NewClientDial(dialCfg, tokens.UserToken)
	if err != nil {
		t.Fatalf("admin dial: %v", err)
	}
	defer admin.Close()
	adminID := admin.Actor().ID

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var minted proto.UserAddResult
	if err := admin.Call(ctx, proto.MethodUserAdd, proto.UserAddParams{Name: "alice"}, &minted); err != nil {
		t.Fatalf("user.add: %v", err)
	}
	if minted.Token == "" || minted.Kind != proto.ActorKindUser {
		t.Fatalf("minted: %+v", minted)
	}

	// Agent cannot mint humans.
	agentCl, err := client.NewClientDial(dialCfg, tokens.AgentToken)
	if err != nil {
		t.Fatal(err)
	}
	defer agentCl.Close()
	if err := agentCl.Call(ctx, proto.MethodUserAdd, proto.UserAddParams{Name: "bob"}, &proto.UserAddResult{}); err == nil {
		t.Fatal("agent should be denied user.add")
	}

	human, err := client.NewClientDial(dialCfg, minted.Token)
	if err != nil {
		t.Fatalf("human dial: %v", err)
	}
	defer human.Close()
	if human.Actor().Kind != proto.ActorKindUser || human.Actor().Name != "alice" {
		t.Fatalf("actor=%+v", human.Actor())
	}
	humanID := human.Actor().ID
	if humanID == adminID {
		t.Fatal("human and admin must be distinct actors")
	}

	var project proto.Project
	if err := human.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{
		Name: "Human Proj", Identifier: "HUM",
	}, &project); err != nil {
		t.Fatalf("project.create: %v", err)
	}
	var issue proto.Issue
	if err := human.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID: project.ID, Title: "from alice",
	}, &issue); err != nil {
		t.Fatalf("issue.create: %v", err)
	}

	var activities proto.PageResponse[proto.Activity]
	if err := human.Call(ctx, proto.MethodAuditListActivities, proto.AuditListActivitiesParams{
		IssueID: issue.ID,
	}, &activities); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(activities.Items) == 0 {
		t.Fatal("expected activities")
	}
	for _, a := range activities.Items {
		if a.ActorID != humanID {
			t.Fatalf("activity actor=%q want human %q (admin was %q)", a.ActorID, humanID, adminID)
		}
	}

	var users proto.PageResponse[proto.UserResult]
	if err := admin.Call(ctx, proto.MethodUserList, proto.UserListParams{}, &users); err != nil {
		t.Fatalf("user.list: %v", err)
	}
	found := false
	for _, u := range users.Items {
		if u.ID == humanID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("alice missing from user.list: %+v", users.Items)
	}

	if err := admin.Call(ctx, proto.MethodUserRevoke, proto.UserRevokeParams{ID: humanID}, nil); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	_, err = client.NewClientDial(dialCfg, minted.Token)
	if err == nil {
		t.Fatal("expected revoked human token to fail hello")
	}
}
