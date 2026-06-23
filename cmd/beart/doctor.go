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

	_ = filepath.Clean(socketPath)
	return checks
}

func socketDialOK(socketPath string) bool {
	conn, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
