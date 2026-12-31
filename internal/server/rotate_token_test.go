package server_test

import (
	"context"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

// BRT-143: rotation keeps the actor but drops sessions opened with the old token.
func TestRotateToken_DropsOldSessionAcceptsNewToken(t *testing.T) {
	_, tokens, dialCfg := startTestServer(t, server.Config{TenantID: "rotate", RatePerMinute: 600})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	dial := func(t *testing.T, token string) *client.Client {
		t.Helper()
		cl, err := client.NewClientDial(dialCfg, token)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		t.Cleanup(func() { cl.Close() })
		return cl
	}
	listProjects := func(cl *client.Client) error {
		return cl.Call(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &proto.PageResponse[proto.Project]{})
	}

	admin := dial(t, tokens.UserToken)
	var human proto.UserAddResult
	if err := admin.Call(ctx, proto.MethodUserAdd, proto.UserAddParams{Name: "alice"}, &human); err != nil {
		t.Fatalf("user.add: %v", err)
	}

	for _, tc := range []struct{ name, method, token string }{
		{"agent", proto.MethodAgentRotateToken, tokens.AgentToken},
		{"user", proto.MethodUserRotateToken, human.Token},
		// Last: the admin rotates its own token and must still get the reply.
		{"self", proto.MethodUserRotateToken, tokens.UserToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := dial(t, tc.token)
			if err := listProjects(old); err != nil {
				t.Fatalf("session before rotation: %v", err)
			}

			var rotated proto.RotateTokenResult
			if err := admin.Call(ctx, tc.method, proto.RotateTokenParams{ID: old.Actor().ID}, &rotated); err != nil {
				t.Fatalf("%s: %v", tc.method, err)
			}

			if err := listProjects(old); err == nil {
				t.Error("live session with the old token still works")
			}
			if dialErr(t, dialCfg, tc.token) == nil {
				t.Error("new session with the old token still works")
			}
			fresh := dial(t, rotated.Token)
			if fresh.Actor().ID != old.Actor().ID {
				t.Errorf("new token resolves to actor %s, want %s", fresh.Actor().ID, old.Actor().ID)
			}
			if err := listProjects(fresh); err != nil {
				t.Errorf("session with the new token: %v", err)
			}
		})
	}
}
