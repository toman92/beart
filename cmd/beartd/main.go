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

	"github.com/tomanator/beart/internal/daemon"
)

var shutdownRequested bool

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	daemon.SetUmask()

	cmd := os.Args[1]
	switch cmd {
	case "daemon":
		runDaemon()
	case "init":
		runInit()
	case "version", "--version", "-v":
		fmt.Println(version)
		os.Exit(0)
	case "help", "--help", "-h":
		printUsage()
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`beartd - Beart local issue tracker daemon

Usage:
  beartd daemon          Start the daemon (foreground)
  beartd init            First-run bootstrap
  beartd --version       Print version and exit
  beartd --help          Show this help`)
}

func findConfigPath() string {
	if cfgPath := os.Getenv("BEART_CONFIG"); cfgPath != "" {
		return cfgPath
	}

	cd, _, _ := daemon.DefaultXDGPaths()
	cfgPath := filepath.Join(cd, "config.toml")

	if _, err := os.Stat(cfgPath); err == nil {
		return cfgPath
	}

	return cfgPath
}

func runDaemon() {
	cfgPath := findConfigPath()

	slog.Info("starting_beartd", "version", version, "config", cfgPath)

	d, err := daemon.NewDaemon(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start daemon: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		sig := <-sigCh
		slog.Warn("signal_received", "signal", sig.String())
		shutdownRequested = true
		cancel()
	}()

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := d.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown_error", "error", err.Error())
		}
		os.Exit(0)
	}()

	if err := d.Serve(); err != nil && !shutdownRequested {
		slog.Error("serve_error", "error", err.Error())
		os.Exit(1)
	}
}

func runInit() {
	cfgPath := findConfigPath()
	force := false
	for _, arg := range os.Args[2:] {
		if arg == "--force" {
			force = true
		}
	}
	installSystemd := false
	for _, arg := range os.Args[2:] {
		if arg == "--systemd" {
			installSystemd = true
		}
	}

	var dataDir string
	for i, arg := range os.Args[2:] {
		if arg == "--data-dir" && i+1 < len(os.Args[2:]) {
			dataDir = os.Args[3+i]
		}
	}

	if err := daemon.FirstRun(cfgPath, dataDir, force, installSystemd); err != nil {
		fmt.Fprintf(os.Stderr, "init failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Beart initialized successfully.")
	fmt.Println("  Config:", cfgPath)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Println("  1. systemctl --user daemon-reload")
	fmt.Println("  2. systemctl --user enable --now beart-daemon")
	fmt.Println("  3. Use 'beart' CLI or 'beart-mcp' to connect")
}
