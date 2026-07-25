package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

type doctorCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

func handleDoctor(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	token := fs.String("token", "", "optional agent token to verify (bt_...)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	checks := runDoctorChecks(*token)
	allOK := true
	for _, c := range checks {
		if !c.OK && !c.Warning {
			allOK = false
		}
	}

	if jsonOut {
		printJSON(map[string]any{
			"ok":     allOK,
			"checks": checks,
		})
		if !allOK {
			os.Exit(1)
		}
		return
	}

	fmt.Println("Beart doctor")
	fmt.Println()
	for _, c := range checks {
		icon := "ok"
		if c.Warning {
			icon = "warn"
		}
		if !c.OK {
			icon = "FAIL"
		}
		fmt.Printf("[%s] %s", icon, c.Name)
		if c.Detail != "" {
			fmt.Printf(": %s", c.Detail)
		}
		fmt.Println()
	}
	fmt.Println()
	if allOK {
		fmt.Println("Ready for MCP agents. Run `beart mcp config --token <bt_...>` for host config.")
		return
	}
	fmt.Println("Fix the failures above, then re-run `beart doctor`.")
	os.Exit(1)
}

func runDoctorChecks(agentToken string) []doctorCheck {
	var checks []doctorCheck

	configPath := configFilePath()
	if _, err := os.Stat(configPath); err != nil {
		checks = append(checks, doctorCheck{Name: "config", OK: false, Detail: configPath + " not found; run beart init"})
	} else {
		checks = append(checks, doctorCheck{Name: "config", OK: true, Detail: configPath})
	}

	cfg, cfgErr := loadConfig()
	socketPath := defaultSocketPath()
	dataDir := defaultDataDir()
	if cfgErr == nil {
		if cfg.Daemon.SocketPath != "" {
			socketPath = cfg.Daemon.SocketPath
		}
		if cfg.Daemon.DataDir != "" {
			dataDir = cfg.Daemon.DataDir
		}
	}

	dbPath := dataDBPath(dataDir)
	if _, err := os.Stat(dbPath); err != nil {
		checks = append(checks, doctorCheck{Name: "database", OK: false, Detail: dbPath + " not found"})
	} else {
		checks = append(checks, doctorCheck{Name: "database", OK: true, Detail: dbPath})
	}

	if socketDialOK(socketPath) {
		checks = append(checks, doctorCheck{Name: "socket", OK: true, Detail: socketPath})
	} else if _, err := os.Stat(socketPath); err != nil {
		checks = append(checks, doctorCheck{
			Name:   "socket",
			OK:     false,
			Detail: socketPath + " missing; start daemon: systemctl --user restart beart-daemon",
		})
	} else {
		checks = append(checks, doctorCheck{
			Name:   "socket",
			OK:     false,
			Detail: socketPath + " exists but not accepting connections; systemctl --user restart beart-daemon",
		})
	}

	mcpPath := resolveBeartMCPPath()
	if mcpPath == "beart-mcp" {
		checks = append(checks, doctorCheck{
			Name:    "beart-mcp binary",
			OK:      false,
			Warning: true,
			Detail:  "beart-mcp not found in PATH; install to ~/.local/bin and ensure PATH includes it",
		})
	} else if info, err := os.Stat(mcpPath); err != nil || info.IsDir() {
		checks = append(checks, doctorCheck{Name: "beart-mcp binary", OK: false, Detail: mcpPath})
	} else {
		checks = append(checks, doctorCheck{Name: "beart-mcp binary", OK: true, Detail: mcpPath})
	}

	daemonOK := false
	if c, err := connectDaemon(); err != nil {
		checks = append(checks, doctorCheck{Name: "daemon", OK: false, Detail: err.Error()})
	} else {
		defer c.Close()
		var status proto.DaemonStatusResult
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.Call(ctx, proto.MethodDaemonStatus, nil, &status); err != nil {
			checks = append(checks, doctorCheck{Name: "daemon", OK: false, Detail: err.Error()})
		} else {
			daemonOK = true
			checks = append(checks, doctorCheck{Name: "daemon", OK: true, Detail: fmt.Sprintf("v%s, %d connections", status.Version, status.ConnCount)})
		}
	}

	if agentToken != "" {
		if !daemonOK {
			checks = append(checks, doctorCheck{
				Name:   "agent token",
				OK:     false,
				Detail: "skipped (daemon not reachable)",
			})
		} else if cl, err := client.NewClient(socketPath, agentToken); err != nil {
			checks = append(checks, doctorCheck{Name: "agent token", OK: false, Detail: err.Error()})
		} else {
			cl.Close()
			checks = append(checks, doctorCheck{Name: "agent token", OK: true, Detail: "authenticated"})
		}
	}

	if _, err := exec.LookPath("systemctl"); err == nil {
		out, err := exec.Command("systemctl", "--user", "is-active", "beart-daemon").Output()
		state := string(out)
		if err != nil || (state != "active\n" && state != "activating\n") {
			checks = append(checks, doctorCheck{
				Name:    "systemd",
				OK:      true,
				Warning: true,
				Detail:  "beart-daemon not active (optional if running beartd manually)",
			})
		} else {
			checks = append(checks, doctorCheck{Name: "systemd", OK: true, Detail: "beart-daemon active"})
		}
	}

	// Warn if beart-mcp is a shell script (Antigravity-style wrapper hack).
	if info, err := os.Stat(mcpPath); err == nil && !info.IsDir() && info.Size() < 512 {
		if b, err := os.ReadFile(mcpPath); err == nil && len(b) > 0 && b[0] == '#' {
			checks = append(checks, doctorCheck{
				Name:   "beart-mcp install",
				OK:     false,
				Detail: "beart-mcp is a shell script; replace with the compiled binary (see docs/usage.md)",
			})
		}
	}

	checks = append(checks, doctorMCPProcessCheck())
	checks = append(checks, doctorSecretPermsCheck(configPath, dbPath)...)
	checks = append(checks, doctorUnsafeSyncCheck(dataDir))

	_ = filepath.Clean(socketPath)
	return checks
}

// syncMarkers are best-effort hints that a folder sync tool is targeting the data dir.
var syncMarkers = []string{
	".stfolder",    // Syncthing
	".stversions",  // Syncthing versioning
	".dropbox",     // Dropbox
	".dropbox.cache",
	".sync",        // generic / Resilio-style
	".csync_journal.db",
}

func doctorUnsafeSyncCheck(dataDir string) doctorCheck {
	found := findSyncMarkers(dataDir)
	if len(found) == 0 {
		return doctorCheck{
			Name:   "data sync safety",
			OK:     true,
			Detail: "no sync markers under data dir (do not Syncthing data.db; see docs/usage.md)",
		}
	}
	return doctorCheck{
		Name:    "data sync safety",
		OK:      true,
		Warning: true,
		Detail: fmt.Sprintf(
			"found %v under %s — live sync of data.db is unsupported and unsafe; use beart backup or beart-server (docs/cloud/)",
			found, dataDir,
		),
	}
}

func findSyncMarkers(dataDir string) []string {
	var found []string
	for _, name := range syncMarkers {
		p := filepath.Join(dataDir, name)
		if _, err := os.Stat(p); err == nil {
			found = append(found, name)
		}
	}
	// Also check parent: users sometimes sync ~/.local/share/local-tracker's parent.
	parent := filepath.Dir(dataDir)
	if parent != "" && parent != dataDir && parent != "." && parent != "/" {
		for _, name := range []string{".stfolder", ".dropbox"} {
			p := filepath.Join(parent, name)
			if _, err := os.Stat(p); err == nil {
				found = append(found, "parent/"+name)
			}
		}
	}
	return found
}

func doctorSecretPermsCheck(configPath, dbPath string) []doctorCheck {
	var out []doctorCheck
	out = append(out, checkFileMode("config perms", configPath, 0600))
	out = append(out, checkFileMode("database perms", dbPath, 0600))
	return out
}

func checkFileMode(name, path string, want os.FileMode) doctorCheck {
	info, err := os.Stat(path)
	if err != nil {
		return doctorCheck{Name: name, OK: true, Warning: true, Detail: path + " not found (skip)"}
	}
	mode := info.Mode().Perm()
	if mode&^want != 0 {
		return doctorCheck{
			Name:    name,
			OK:      true,
			Warning: true,
			Detail:  fmt.Sprintf("%s mode %04o; prefer %04o (secrets)", path, mode, want),
		}
	}
	return doctorCheck{Name: name, OK: true, Detail: fmt.Sprintf("%s %04o", path, mode)}
}

func socketDialOK(socketPath string) bool {
	conn, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
