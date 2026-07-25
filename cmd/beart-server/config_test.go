package main

import (
	"os"
	"testing"
)

func TestParseConfigFlagsOverrideEnv(t *testing.T) {
	t.Setenv("BEART_LISTEN", "0.0.0.0:9999")
	t.Setenv("BEART_DATA_DIR", "/env/data")
	t.Setenv("BEART_TENANT", "envtenant")
	t.Setenv("BEART_TLS_CERT", "/env/cert.pem")
	t.Setenv("BEART_TLS_KEY", "/env/key.pem")

	cfg, err := parseConfig([]string{
		"-listen", "127.0.0.1:8443",
		"-data-dir", "/flag/data",
		"-tenant", "flagtenant",
		"-tls-cert", "/flag/cert.pem",
		"-tls-key", "/flag/key.pem",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8443" || cfg.DataDir != "/flag/data" || cfg.Tenant != "flagtenant" {
		t.Fatalf("flags should override env: %+v", cfg)
	}
	if cfg.TLSCert != "/flag/cert.pem" || cfg.TLSKey != "/flag/key.pem" {
		t.Fatalf("tls flags should override env: %+v", cfg)
	}
}

func TestParseConfigFromEnv(t *testing.T) {
	t.Setenv("BEART_LISTEN", "0.0.0.0:8443")
	t.Setenv("BEART_DATA_DIR", "/var/lib/beart-server")
	t.Setenv("BEART_TENANT", "default")
	t.Setenv("BEART_TLS_CERT", "/etc/beart-server/tls/cert.pem")
	t.Setenv("BEART_TLS_KEY", "/etc/beart-server/tls/key.pem")

	cfg, err := parseConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "0.0.0.0:8443" {
		t.Fatalf("Listen=%q", cfg.Listen)
	}
	if cfg.DataDir != "/var/lib/beart-server" || cfg.Tenant != "default" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	if cfg.TLSCert != "/etc/beart-server/tls/cert.pem" || cfg.TLSKey != "/etc/beart-server/tls/key.pem" {
		t.Fatalf("unexpected tls paths: %+v", cfg)
	}
}

func TestParseConfigDefaultListen(t *testing.T) {
	_ = os.Unsetenv("BEART_LISTEN")
	t.Setenv("BEART_DATA_DIR", "/data")
	t.Setenv("BEART_TLS_CERT", "/c.pem")
	t.Setenv("BEART_TLS_KEY", "/k.pem")

	cfg, err := parseConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8443" {
		t.Fatalf("default listen want 127.0.0.1:8443, got %q", cfg.Listen)
	}
}

func TestParseConfigMissingRequired(t *testing.T) {
	_ = os.Unsetenv("BEART_DATA_DIR")
	_ = os.Unsetenv("BEART_TLS_CERT")
	_ = os.Unsetenv("BEART_TLS_KEY")
	_, err := parseConfig(nil)
	if err == nil {
		t.Fatal("expected error when required settings missing")
	}
}
