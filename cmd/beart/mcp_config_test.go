package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestBuildMCPConfig_PersonalUsesSocket(t *testing.T) {
	cfg := buildMCPConfig("cursor", "/bin/beart-mcp", "bt_agent", "/tmp/core.sock", "")
	servers := cfg["mcpServers"].(map[string]any)
	beart := servers["beart"].(map[string]any)
	env := beart["env"].(map[string]string)
	if env["BEART_AGENT_TOKEN"] != "bt_agent" {
		t.Fatalf("token: %+v", env)
	}
	if env["BEART_SOCKET_PATH"] != "/tmp/core.sock" {
		t.Fatalf("socket: %+v", env)
	}
	if _, ok := env["BEART_REMOTE"]; ok {
		t.Fatalf("unexpected BEART_REMOTE: %+v", env)
	}
}

func TestBuildMCPConfig_ConnectedUsesRemote(t *testing.T) {
	cfg := buildMCPConfig("cursor", "/bin/beart-mcp", "bt_cloud", "/tmp/ignored.sock", "tls://beart.example:8443")
	servers := cfg["mcpServers"].(map[string]any)
	beart := servers["beart"].(map[string]any)
	env := beart["env"].(map[string]string)
	if env["BEART_REMOTE"] != "tls://beart.example:8443" {
		t.Fatalf("remote: %+v", env)
	}
	if _, ok := env["BEART_SOCKET_PATH"]; ok {
		t.Fatalf("socket must be omitted in connected mode: %+v", env)
	}
	raw, _ := json.Marshal(cfg)
	if string(raw) == "" {
		t.Fatal("empty json")
	}
}

func TestBuildMCPConfig_KiloConnected(t *testing.T) {
	cfg := buildMCPConfig("kilo", "/bin/beart-mcp", "bt_x", "/tmp/sock", "tls://127.0.0.1:8443")
	mcp := cfg["mcp"].(map[string]any)
	beart := mcp["beart"].(map[string]any)
	env := beart["environment"].(map[string]string)
	if env["BEART_REMOTE"] != "tls://127.0.0.1:8443" {
		t.Fatalf("%+v", env)
	}
}

func TestMcpConfigRemoteFlagFromEnv(t *testing.T) {
	t.Setenv("BEART_REMOTE", "tls://from-env:8443")
	// ensure env helper used by handleMcpConfig path
	if got := os.Getenv("BEART_REMOTE"); got != "tls://from-env:8443" {
		t.Fatal(got)
	}
	cfg := buildMCPConfig("cursor", "beart-mcp", "bt_y", "/tmp/s", os.Getenv("BEART_REMOTE"))
	env := cfg["mcpServers"].(map[string]any)["beart"].(map[string]any)["env"].(map[string]string)
	if env["BEART_REMOTE"] != "tls://from-env:8443" {
		t.Fatalf("%+v", env)
	}
}
