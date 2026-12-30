package mcp

import (
	"os"
	"time"
)

type mcpTimeouts struct {
	request         time.Duration
	ping            time.Duration
	keepalive       time.Duration
	connect         time.Duration
	connectBudget   time.Duration
	connectBackoff  time.Duration
	connectAttempts int
}

func loadTimeouts() mcpTimeouts {
	return mcpTimeouts{
		request:         envDuration("BEART_MCP_REQUEST_TIMEOUT", 30*time.Second),
		ping:            envDuration("BEART_MCP_PING_TIMEOUT", 2*time.Second),
		keepalive:       envDuration("BEART_MCP_KEEPALIVE_INTERVAL", 90*time.Second),
		connect:         envDuration("BEART_MCP_CONNECT_TIMEOUT", 5*time.Second),
		connectBudget:   envDuration("BEART_MCP_CONNECT_BUDGET", 5*time.Second),
		connectBackoff:  envDuration("BEART_MCP_CONNECT_BACKOFF", 100*time.Millisecond),
		connectAttempts: 5,
	}
}

func envDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
