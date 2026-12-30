package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

	remote := strings.TrimSpace(os.Getenv("BEART_REMOTE"))
	connectedMode := remote != ""

	dbPath := dataDBPath(dataDir)
	if _, err := os.Stat(dbPath); err != nil {
		if connectedMode {
			checks = append(checks, doctorCheck{
				Name:    "database",
				OK:      true,
				Warning: true,
				Detail:  dbPath + " not found (ok for connected-only clients)",
			})
		} else {
			checks = append(checks, doctorCheck{Name: "database", OK: false, Detail: dbPath + " not found"})
		}
	} else {
		checks = append(checks, doctorCheck{Name: "database", OK: true, Detail: dbPath})
	}

	if connectedMode {
		checks = append(checks, doctorCheck{
			Name:   "socket",
			OK:     true,
			Detail: "skipped (BEART_REMOTE set — connected mode)",
		})
	} else if socketDialOK(socketPath) {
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
		daemonCheck := doctorDaemonCheck(c)
		checks = append(checks, daemonCheck)
		daemonOK = daemonCheck.OK
	}

	if agentToken != "" {
		if !daemonOK {
			checks = append(checks, doctorCheck{
				Name:   "agent token",
				OK:     false,
				Detail: "skipped (daemon not reachable)",
			})
		} else if cl, err := doctorDialWithToken(socketPath, remote, agentToken); err != nil {
			checks = append(checks, doctorCheck{Name: "agent token", OK: false, Detail: err.Error()})
		} else {
			_ = cl.Close()
			checks = append(checks, doctorCheck{Name: "agent token", OK: true, Detail: "authenticated"})
		}
	}

	if connectedMode {
		checks = append(checks, doctorCheck{
			Name:   "systemd",
			OK:     true,
			Detail: "skipped (BEART_REMOTE set — personal beart-daemon optional)",
		})
	} else if _, err := exec.LookPath("systemctl"); err == nil {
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
		b, readErr := os.ReadFile(mcpPath) // #nosec G304 -- path is chosen by the local operator or process config
		if readErr == nil && len(b) > 0 && b[0] == '#' {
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
	checks = append(checks, doctorPromotedMarkerCheck(dataDir, connectedMode))
	if connectedMode {
		checks = append(checks, doctorRemoteTLSCheck(remote))
		checks = append(checks, doctorListenSafetyHint())
	}

	_ = filepath.Clean(socketPath)
	return checks
}

func doctorDialWithToken(socketPath, remote, token string) (*client.Client, error) {
	if remote != "" {
		dialCfg, err := client.ParseRemoteURL(remote)
		if err != nil {
			return nil, err
		}
		return client.NewClientDial(dialCfg, token)
	}
	return client.NewClient(socketPath, token)
}

// doctorDaemonCheck probes server liveness with a method allowed for the authenticated actor.
// Agents deny daemon.* by design; session.ping is always allowed after hello.
func doctorDaemonCheck(c *client.Client) doctorCheck {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if c.Actor().Kind == proto.ActorKindAgent {
		var ping map[string]bool
		if err := c.Call(ctx, proto.MethodSessionPing, nil, &ping); err != nil {
			return doctorCheck{Name: "daemon", OK: false, Detail: err.Error()}
		}
		name := c.Actor().Name
		if name == "" {
			name = c.Actor().ID
		}
		return doctorCheck{
			Name:   "daemon",
			OK:     true,
			Detail: fmt.Sprintf("remote reachable as agent %q (session.ping; daemon.status denied for agents)", name),
		}
	}

	var status proto.DaemonStatusResult
	if err := c.Call(ctx, proto.MethodDaemonStatus, nil, &status); err != nil {
		return doctorCheck{Name: "daemon", OK: false, Detail: err.Error()}
	}
	return doctorCheck{
		Name:   "daemon",
		OK:     true,
		Detail: fmt.Sprintf("v%s, %d connections", status.Version, status.ConnCount),
	}
}

// doctorRemoteTLSCheck dials BEART_REMOTE and reports handshake + leaf cert health.
func doctorRemoteTLSCheck(remote string) doctorCheck {
	dialCfg, err := client.ParseRemoteURL(remote)
	if err != nil {
		return doctorCheck{Name: "remote TLS", OK: false, Detail: err.Error()}
	}
	return doctorRemoteTLSCheckDial(dialCfg)
}

func doctorRemoteTLSCheckDial(dialCfg client.DialConfig) doctorCheck {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := client.Dial(ctx, dialCfg)
	if err != nil {
		return doctorCheck{
			Name:   "remote TLS",
			OK:     false,
			Detail: fmt.Sprintf("%s: %v", dialCfg.Address, err),
		}
	}
	defer conn.Close()

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return doctorCheck{Name: "remote TLS", OK: false, Detail: "expected *tls.Conn from TLS dial"}
	}
	state := tlsConn.ConnectionState()
	if state.Version != tls.VersionTLS13 {
		return doctorCheck{
			Name:   "remote TLS",
			OK:     false,
			Detail: fmt.Sprintf("%s negotiated TLS 0x%x (want TLS 1.3)", dialCfg.Address, state.Version),
		}
	}
	if len(state.PeerCertificates) == 0 {
		return doctorCheck{Name: "remote TLS", OK: false, Detail: "no peer certificate presented"}
	}
	cert := state.PeerCertificates[0]
	now := time.Now()
	if now.Before(cert.NotBefore) {
		return doctorCheck{
			Name:   "remote TLS",
			OK:     false,
			Detail: fmt.Sprintf("certificate not yet valid (NotBefore %s)", cert.NotBefore.UTC().Format(time.RFC3339)),
		}
	}
	if !now.Before(cert.NotAfter) {
		return doctorCheck{
			Name:   "remote TLS",
			OK:     false,
			Detail: fmt.Sprintf("certificate expired at %s", cert.NotAfter.UTC().Format(time.RFC3339)),
		}
	}
	daysLeft := int(cert.NotAfter.Sub(now).Hours() / 24)
	detail := fmt.Sprintf(
		"%s handshake ok (TLS 1.3); leaf %s expires %s (%dd left)",
		dialCfg.Address,
		certIdentity(cert),
		cert.NotAfter.UTC().Format("2006-01-02"),
		daysLeft,
	)
	if daysLeft < 14 {
		return doctorCheck{Name: "remote TLS", OK: true, Warning: true, Detail: detail + " — renew soon"}
	}
	return doctorCheck{Name: "remote TLS", OK: true, Detail: detail}
}

func certIdentity(cert *x509.Certificate) string {
	if len(cert.DNSNames) > 0 {
		return cert.DNSNames[0]
	}
	if cert.Subject.CommonName != "" {
		return cert.Subject.CommonName
	}
	return "unknown"
}

// doctorListenSafetyHint documents operator verification of server listen address.
// Clients cannot see the server's ListenAddr; beart-server already refuses plaintext.
func doctorListenSafetyHint() doctorCheck {
	return doctorCheck{
		Name: "server listen safety",
		OK:   true,
		Detail: "beart-server requires TLS cert+key (plaintext listen forbidden). " +
			"Operators: prefer binding a specific host (e.g. 127.0.0.1 or a private IP) " +
			"or terminate TLS at a reverse proxy — do not expose unauthenticated WAN. " +
			"Verify with server config / ss -tlnp. See docs/security.md and docs/self-host.md",
	}
}

func doctorPromotedMarkerCheck(dataDir string, connectedMode bool) doctorCheck {
	marker := filepath.Join(dataDir, "PROMOTED_TO_SERVER")
	if _, err := os.Stat(marker); err != nil {
		return doctorCheck{Name: "promote status", OK: true, Detail: "no personal→server promote marker"}
	}
	if connectedMode {
		return doctorCheck{
			Name:   "promote status",
			OK:     true,
			Detail: "PROMOTED_TO_SERVER present; using BEART_REMOTE (good)",
		}
	}
	return doctorCheck{
		Name:    "promote status",
		OK:      true,
		Warning: true,
		Detail:  "PROMOTED_TO_SERVER present — do not run personal beartd as a second writer; use BEART_REMOTE (docs/migrate.md)",
	}
}

// syncMarkers are best-effort hints that a folder sync tool is targeting the data dir.
var syncMarkers = []string{
	".stfolder",   // Syncthing
	".stversions", // Syncthing versioning
	".dropbox",    // Dropbox
	".dropbox.cache",
	".sync", // generic / Resilio-style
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
			"found %v under %s — live sync of data.db is unsupported and unsafe; use beart backup or beart-server (docs/usage.md)",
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
	_ = conn.Close()
	return true
}
