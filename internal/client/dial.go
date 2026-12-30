package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

// Network selects the client transport.
type Network string

const (
	NetworkUnix Network = "unix"
	NetworkTLS  Network = "tls"
)

const (
	tcpKeepAliveIdle     = 15 * time.Second
	tcpKeepAliveInterval = 5 * time.Second
	tcpKeepAliveCount    = 3
)

// DialConfig describes how to reach a Beart daemon or beart-server.
// Personal mode uses NetworkUnix; connected mode uses NetworkTLS with BEART_REMOTE.
type DialConfig struct {
	Network   Network
	Address   string // unix socket path, or host:port for TLS
	TLSConfig *tls.Config
	Timeout   time.Duration
}

// DefaultUnixDialConfig returns the personal-mode dial shape (AF_UNIX).
func DefaultUnixDialConfig(socketPath string) DialConfig {
	return DialConfig{
		Network: NetworkUnix,
		Address: socketPath,
		Timeout: defaultDialTimeout,
	}
}

// ParseRemoteURL parses BEART_REMOTE values such as tls://host:8443.
func ParseRemoteURL(raw string) (DialConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DialConfig{}, fmt.Errorf("empty remote URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return DialConfig{}, fmt.Errorf("parse remote URL: %w", err)
	}
	if u.Scheme != "tls" {
		return DialConfig{}, fmt.Errorf("unsupported remote scheme %q (want tls://)", u.Scheme)
	}
	host := u.Host
	if host == "" {
		return DialConfig{}, fmt.Errorf("remote URL missing host")
	}
	serverName := u.Hostname()
	if serverName == "" {
		return DialConfig{}, fmt.Errorf("remote URL missing hostname")
	}
	return DialConfig{
		Network: NetworkTLS,
		Address: host,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			ServerName: serverName,
		},
		Timeout: defaultDialTimeout,
	}, nil
}

// DialConfigFromEnv builds dial settings from BEART_REMOTE and/or BEART_SOCKET_PATH.
// When BEART_REMOTE is set it takes precedence (connected mode).
func DialConfigFromEnv() (DialConfig, error) {
	if remote := strings.TrimSpace(os.Getenv("BEART_REMOTE")); remote != "" {
		return ParseRemoteURL(remote)
	}

	socketPath := os.Getenv("BEART_SOCKET_PATH")
	if socketPath == "" {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" {
			return DialConfig{}, fmt.Errorf("neither BEART_REMOTE, BEART_SOCKET_PATH, nor XDG_RUNTIME_DIR is set")
		}
		socketPath = runtimeDir + "/local-tracker/core.sock"
	}
	return DefaultUnixDialConfig(socketPath), nil
}

func tcpDialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout: timeout,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   true,
			Idle:     tcpKeepAliveIdle,
			Interval: tcpKeepAliveInterval,
			Count:    tcpKeepAliveCount,
		},
	}
}

// Dial opens a connection according to cfg. For unix, behavior matches the
// historical net.DialTimeout("unix", …) path. For TLS, MinVersion is TLS 1.3.
func Dial(ctx context.Context, cfg DialConfig) (net.Conn, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultDialTimeout
	}

	switch cfg.Network {
	case NetworkUnix, "":
		if cfg.Address == "" {
			return nil, fmt.Errorf("unix dial: empty address")
		}
		d := net.Dialer{Timeout: timeout}
		return d.DialContext(ctx, "unix", cfg.Address)

	case NetworkTLS:
		if cfg.TLSConfig == nil {
			return nil, fmt.Errorf("tls dial: TLSConfig is required")
		}
		if cfg.Address == "" {
			return nil, fmt.Errorf("tls dial: empty address")
		}
		tlsCfg := cfg.TLSConfig.Clone()
		if tlsCfg.MinVersion == 0 {
			tlsCfg.MinVersion = tls.VersionTLS13
		}
		d := tls.Dialer{
			NetDialer: tcpDialer(timeout),
			Config:    tlsCfg,
		}
		return d.DialContext(ctx, "tcp", cfg.Address)

	default:
		return nil, fmt.Errorf("unsupported dial network %q", cfg.Network)
	}
}
