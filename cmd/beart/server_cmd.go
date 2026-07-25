package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/toman92/beart/internal/server"
)

func handleServer(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart server <promote|…>")
		os.Exit(2)
	}
	switch args[0] {
	case "promote":
		handleServerPromote(args[1:], jsonOut)
	case "--help", "-h", "help":
		fmt.Println(`Usage: beart server <command>

  promote   Copy personal data.db into an empty beart-server tenant (BRT-103)

See docs/cloud/08-migration.md`)
	default:
		fmt.Fprintf(os.Stderr, "unknown server command: %s\n", args[0])
		os.Exit(2)
	}
}

func handleServerPromote(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("server promote", flag.ContinueOnError)
	serverDataDir := fs.String("server-data-dir", "", "beart-server -data-dir (required)")
	tenant := fs.String("tenant", "default", "tenant id")
	sourceDB := fs.String("source-db", "", "personal data.db (default: from config)")
	force := fs.Bool("force", false, "allow replacing an empty bootstrap stub DB only")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if strings.TrimSpace(*serverDataDir) == "" {
		fmt.Fprintln(os.Stderr, "--server-data-dir is required")
		os.Exit(2)
	}

	cfg, err := loadConfig()
	if err != nil {
		fatalErr(err)
	}
	dataDir := cfg.Daemon.DataDir
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	src := *sourceDB
	if src == "" {
		src = dataDBPath(dataDir)
	}
	key, err := hex.DecodeString(strings.TrimSpace(cfg.Security.HMACKey))
	if err != nil || len(key) != 32 {
		fatalErr(fmt.Errorf("config security.hmac_key must be 64 hex chars (32 bytes)"))
	}

	// Refuse if personal daemon socket is accepting connections (live writer).
	sock := cfg.Daemon.SocketPath
	if sock == "" {
		sock = defaultSocketPath()
	}
	if socketDialOK(sock) {
		fatalErr(fmt.Errorf("personal daemon still accepting connections on %s — stop it first (systemctl --user stop beart-daemon) to avoid two writers", sock))
	}

	err = server.Promote(server.PromoteOptions{
		SourceDB:        src,
		SourceHMACKey:   key,
		ServerDataDir:   *serverDataDir,
		TenantID:        *tenant,
		PersonalDataDir: dataDir,
		Force:           *force,
	})
	if err != nil {
		fatalErr(err)
	}

	dest := filepath.Join(server.TenantDir(*serverDataDir, *tenant), "data.db")
	if jsonOut {
		printJSON(map[string]any{
			"ok":        true,
			"source_db": src,
			"dest_db":   dest,
			"tenant":    *tenant,
			"audit":     "chain preserved (same HMAC key)",
			"marker":    filepath.Join(dataDir, server.PromoteMarkerName),
		})
		return
	}
	fmt.Println("Promote complete")
	fmt.Printf("  source: %s\n", src)
	fmt.Printf("  dest:   %s\n", dest)
	fmt.Printf("  tenant: %s\n", *tenant)
	fmt.Println("  audit:  chain preserved (same HMAC key)")
	fmt.Printf("  marker: %s\n", filepath.Join(dataDir, server.PromoteMarkerName))
	fmt.Println()
	fmt.Println("Next: start beart-server against this data-dir; set BEART_REMOTE; do not restart personal beartd as a second writer.")
	fmt.Println("Docs: docs/cloud/08-migration.md")
}

func fatalErr(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
