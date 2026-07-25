package client

import (
	"context"
	"crypto/tls"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultUnixDialConfig(t *testing.T) {
	cfg := DefaultUnixDialConfig("/tmp/beart.sock")
	if cfg.Network != NetworkUnix {
		t.Fatalf("Network=%q, want unix", cfg.Network)
	}
	if cfg.Address != "/tmp/beart.sock" {
		t.Fatalf("Address=%q, want /tmp/beart.sock", cfg.Address)
	}
	if cfg.Timeout != defaultDialTimeout {
		t.Fatalf("Timeout=%v, want %v", cfg.Timeout, defaultDialTimeout)
	}
}

func TestDial_Unix(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "test.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	accepted := make(chan struct{}, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		accepted <- struct{}{}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	conn, err := Dial(ctx, DefaultUnixDialConfig(sock))
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not accept connection")
	}
}

func TestDialConfigFromEnv_UnixDefault(t *testing.T) {
	t.Setenv("BEART_REMOTE", "")
	t.Setenv("BEART_SOCKET_PATH", "/custom/path.sock")
	t.Setenv("XDG_RUNTIME_DIR", "")

	cfg, err := DialConfigFromEnv()
	if err != nil {
		t.Fatalf("DialConfigFromEnv: %v", err)
	}
	if cfg.Network != NetworkUnix || cfg.Address != "/custom/path.sock" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestDialConfigFromEnv_UnixXDG(t *testing.T) {
	t.Setenv("BEART_REMOTE", "")
	t.Setenv("BEART_SOCKET_PATH", "")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/test")

	cfg, err := DialConfigFromEnv()
	if err != nil {
		t.Fatalf("DialConfigFromEnv: %v", err)
	}
	want := "/run/user/test/local-tracker/core.sock"
	if cfg.Network != NetworkUnix || cfg.Address != want {
		t.Fatalf("got %+v, want unix %s", cfg, want)
	}
}

func TestDialConfigFromEnv_TLSRemote(t *testing.T) {
	t.Setenv("BEART_REMOTE", "tls://beart.example:8443")
	t.Setenv("BEART_SOCKET_PATH", "/should/be/ignored.sock")

	cfg, err := DialConfigFromEnv()
	if err != nil {
		t.Fatalf("DialConfigFromEnv: %v", err)
	}
	if cfg.Network != NetworkTLS {
		t.Fatalf("Network=%q, want tls", cfg.Network)
	}
	if cfg.Address != "beart.example:8443" {
		t.Fatalf("Address=%q, want beart.example:8443", cfg.Address)
	}
	if cfg.TLSConfig == nil {
		t.Fatal("expected TLSConfig for remote dial")
	}
	if cfg.TLSConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("MinVersion=%d, want TLS 1.3", cfg.TLSConfig.MinVersion)
	}
	if cfg.TLSConfig.ServerName != "beart.example" {
		t.Fatalf("ServerName=%q, want beart.example", cfg.TLSConfig.ServerName)
	}
}

func TestDialConfigFromEnv_InvalidRemote(t *testing.T) {
	t.Setenv("BEART_REMOTE", "http://nope")
	_, err := DialConfigFromEnv()
	if err == nil {
		t.Fatal("expected error for non-tls remote")
	}
}

func TestDial_TLSRequiresConfig(t *testing.T) {
	ctx := context.Background()
	_, err := Dial(ctx, DialConfig{Network: NetworkTLS, Address: "127.0.0.1:1"})
	if err == nil {
		t.Fatal("expected error when TLSConfig is nil")
	}
}

func TestParseRemoteURL(t *testing.T) {
	cfg, err := ParseRemoteURL("tls://host.example:9443")
	if err != nil {
		t.Fatalf("ParseRemoteURL: %v", err)
	}
	if cfg.Network != NetworkTLS || cfg.Address != "host.example:9443" {
		t.Fatalf("got %+v", cfg)
	}

	if _, err := ParseRemoteURL("tls://"); err == nil {
		t.Fatal("expected error for empty host")
	}
}
