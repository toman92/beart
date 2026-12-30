package mcp

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func TestCallDaemonReconnectLive(t *testing.T) {
	token := os.Getenv("BEART_AGENT_TOKEN")
	if token == "" {
		t.Skip("BEART_AGENT_TOKEN not set")
	}

	socketPath := os.Getenv("BEART_SOCKET_PATH")
	if socketPath == "" {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" {
			t.Skip("XDG_RUNTIME_DIR not set")
		}
		socketPath = runtimeDir + "/local-tracker/core.sock"
	}

	s := &Server{
		transport:  NewTransport(),
		tools:      make(map[string]*RegisteredTool),
		token:      token,
		socketPath: socketPath,
		dialCfg:    client.DefaultUnixDialConfig(socketPath),
	}
	t.Cleanup(s.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	s.clientMu.Lock()
	if s.client != nil {
		s.client.Close()
	}
	s.clientMu.Unlock()

	var projects proto.PageResponse[proto.Project]
	if err := s.CallDaemon(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &projects); err != nil {
		t.Fatalf("CallDaemon after forced disconnect: %v", err)
	}
	if len(projects.Items) == 0 {
		t.Fatal("expected at least one project")
	}
}
