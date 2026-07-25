package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/toman92/beart/internal/server"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8443", "TLS listen address (host:port)")
	dataDir := flag.String("data-dir", "", "data directory (required)")
	tenant := flag.String("tenant", "default", "tenant id (SQLite-per-tenant)")
	certFile := flag.String("tls-cert", "", "TLS certificate PEM (required)")
	keyFile := flag.String("tls-key", "", "TLS private key PEM (required)")
	flag.Parse()

	if *dataDir == "" || *certFile == "" || *keyFile == "" {
		fmt.Fprintln(os.Stderr, "usage: beart-server -data-dir DIR -tls-cert CERT -tls-key KEY [-listen ADDR] [-tenant ID]")
		fmt.Fprintln(os.Stderr, "TLS is required; plaintext remote listen is refused.")
		os.Exit(2)
	}

	cfg := server.Config{
		ListenAddr:  *listen,
		DataDir:     *dataDir,
		TenantID:    *tenant,
		TLSCertFile: *certFile,
		TLSKeyFile:  *keyFile,
	}

	srv, err := server.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "beart-server: %v\n", err)
		os.Exit(1)
	}

	tokenFile := filepath.Join(server.TenantDir(*dataDir, *tenant), "bootstrap-agent.token")
	if _, err := os.Stat(tokenFile); err == nil {
		fmt.Fprintf(os.Stderr, "Bootstrap agent token (if freshly created) is in %s — copy once, then delete the file.\n", tokenFile)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-sigCh
		slog.Warn("signal_received", "signal", sig.String())
		cancel()
	}()

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown_error", "error", err.Error())
		}
		os.Exit(0)
	}()

	slog.Info("listening", "addr", srv.Addr(), "tenant", *tenant)
	if err := srv.Serve(); err != nil && ctx.Err() == nil {
		slog.Error("serve_error", "error", err.Error())
		os.Exit(1)
	}
}
