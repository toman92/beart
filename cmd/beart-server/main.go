package main

import (
	"context"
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
	cfgFlags, err := parseConfig(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(2)
	}

	cfg := server.Config{
		ListenAddr:  cfgFlags.Listen,
		DataDir:     cfgFlags.DataDir,
		TenantID:    cfgFlags.Tenant,
		TLSCertFile: cfgFlags.TLSCert,
		TLSKeyFile:  cfgFlags.TLSKey,
	}

	srv, err := server.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "beart-server: %v\n", err)
		os.Exit(1)
	}

	tokenFile := filepath.Join(server.TenantDir(cfgFlags.DataDir, cfgFlags.Tenant), "bootstrap-agent.token")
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

	slog.Info("listening", "addr", srv.Addr(), "tenant", cfgFlags.Tenant)
	if err := srv.Serve(); err != nil && ctx.Err() == nil {
		slog.Error("serve_error", "error", err.Error())
		os.Exit(1)
	}
}
