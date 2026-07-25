package main

import (
	"flag"
	"fmt"
	"os"
)

// runConfig holds beart-server startup settings.
// Flags override environment; environment overrides built-in defaults.
type runConfig struct {
	Listen  string
	DataDir string
	Tenant  string
	TLSCert string
	TLSKey  string
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseConfig(args []string) (runConfig, error) {
	fs := flag.NewFlagSet("beart-server", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	cfg := runConfig{}
	fs.StringVar(&cfg.Listen, "listen", envOr("BEART_LISTEN", "127.0.0.1:8443"), "TLS listen address (host:port); env BEART_LISTEN")
	fs.StringVar(&cfg.DataDir, "data-dir", envOr("BEART_DATA_DIR", ""), "data directory (required); env BEART_DATA_DIR")
	fs.StringVar(&cfg.Tenant, "tenant", envOr("BEART_TENANT", "default"), "tenant id (SQLite-per-tenant); env BEART_TENANT")
	fs.StringVar(&cfg.TLSCert, "tls-cert", envOr("BEART_TLS_CERT", ""), "TLS certificate PEM (required); env BEART_TLS_CERT")
	fs.StringVar(&cfg.TLSKey, "tls-key", envOr("BEART_TLS_KEY", ""), "TLS private key PEM (required); env BEART_TLS_KEY")

	if err := fs.Parse(args); err != nil {
		return runConfig{}, err
	}
	if cfg.DataDir == "" || cfg.TLSCert == "" || cfg.TLSKey == "" {
		return runConfig{}, fmt.Errorf("usage: beart-server -data-dir DIR -tls-cert CERT -tls-key KEY [-listen ADDR] [-tenant ID]\n" +
			"  (or set BEART_DATA_DIR, BEART_TLS_CERT, BEART_TLS_KEY; optional BEART_LISTEN, BEART_TENANT)\n" +
			"TLS is required; plaintext remote listen is refused")
	}
	return cfg, nil
}
