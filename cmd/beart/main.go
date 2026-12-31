package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/proto"
	_ "modernc.org/sqlite"
)

const version = "0.2.1"

func main() {
	jsonOut, args := extractFlags(os.Args[1:])
	if len(args) == 0 {
		printUsage()
		os.Exit(2)
	}

	switch args[0] {
	case "init":
		handleInit(args[1:], jsonOut)
	case "daemon":
		handleDaemon(args[1:], jsonOut)
	case "status":
		handleStatus(args[1:], jsonOut)
	case "doctor":
		handleDoctor(args[1:], jsonOut)
	case "mcp":
		handleMcp(args[1:], jsonOut)
	case "backup":
		handleBackup(args[1:], jsonOut)
	case "restore":
		handleRestore(args[1:], jsonOut)
	case "agent":
		handleAgent(args[1:], jsonOut)
	case "user":
		handleUser(args[1:], jsonOut)
	case "audit":
		handleAudit(args[1:], jsonOut)
	case "migrate":
		handleMigrate(args[1:], jsonOut)
	case "server":
		handleServer(args[1:], jsonOut)
	case "upgrade":
		handleUpgrade(args[1:], jsonOut)
	case "config":
		handleConfig(args[1:], jsonOut)
	case "issue":
		handleIssue(args[1:], jsonOut)
	case "comment":
		handleComment(args[1:], jsonOut)
	case "project":
		handleProject(args[1:], jsonOut)
	case "label":
		handleLabel(args[1:], jsonOut)
	case "iteration":
		handleIteration(args[1:], jsonOut)
	case "search":
		handleSearch(args[1:], jsonOut)
	case "activity":
		handleActivity(args[1:], jsonOut)
	case "--help", "-h":
		printUsage()
	case "--version", "-v":
		fmt.Println("beart version", version)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		printUsage()
		os.Exit(2)
	}
}

func extractFlags(allArgs []string) (jsonOut bool, args []string) {
	for _, a := range allArgs {
		if a == "--json" {
			jsonOut = true
		} else {
			args = append(args, a)
		}
	}
	return
}

func printUsage() {
	fmt.Println(`Usage: beart [--json] <command> [args...]

Global Flags:
  --json                        Output JSON instead of human-readable text
  --version, -v                 Print version
  --help, -h                    Print help and usage information

Management:
  init [--systemd] [--force]    First-run bootstrap
  daemon                        Run daemon in foreground (delegates to beartd)
  status                        Daemon health/status
  doctor [--token <bt_...>]     Verify install + daemon + MCP readiness
  mcp config [--token <bt_...>] [--remote tls://…] [--format cursor|kilo]  Print MCP host config JSON
  mcp tools [--token <bt_...>]                         List MCP tools for an agent token
  backup                        Manual online backup trigger
  restore <snapshot>            Restore from snapshot (warn, copy, restart)
  migrate                       Run pending migrations
  server promote                Promote personal data.db → beart-server tenant
  upgrade --bin-dir <path>      Install/replace binaries (safe while beart-mcp runs)
                                [--bindir ~/.local/bin] [--tui] [--restart-mcp]

Agent management:
  agent add <name> [--caps json]    Mint agent token (printed once)
  agent list                         List actors (redacted tokens)
  agent revoke <id>                  Disable an agent
  agent rotate-token <id>            Replace an agent's token (printed once)
  agent upgrade-caps [--all|<id>]  Reset agent(s) to current default capabilities
  user add <name> [--caps json]      Mint human user token (server multi-human)
  user list                          List human users
  user revoke <id>                   Disable a human user
  user rotate-token <id>             Replace a human user's token (printed once)

Audit:
  audit verify                       Verify HMAC chain (exit 0/1/2)

Config:
  config show                        Print effective config (secrets redacted)
  config validate                    Validate config.toml

Issue CRUD:
  issue create --project <id> --title "..." [flags]
  issue list [--project <id>] [--state <s>] [--cursor <c>] [--sort <field>] [--order asc|desc]
             [--label <name>] [--priority <p>] [--iteration <id>] [--due-soon] [--overdue] [--blocked] [--mine] [flags]
  issue deleted [--project <id>] [--limit N]
  issue get <id-or-key>
  issue update <id> [--title ...] [--due YYYY-MM-DD|--clear-due]
                    [--iteration <id|name>|--clear-iteration]
                    [--add-label <name|id>] [--remove-label <name|id>]
                    [--expected-version N] [flags]
  issue state <id> <new-state>
  issue delete <id>
  issue restore <id>
  issue dep list ISSUE
  issue dep add ISSUE --blocked-by OTHER
  issue dep remove ISSUE --blocked-by OTHER

Comments:
  comment list ISSUE [--limit N] [--cursor C]
  comment add ISSUE --body TEXT|--body-file F

Project CRUD:
  project create --name "..." --identifier XX
  project list
  project get <id-or-identifier>
  project update <id> [--name ...] [--description ...]
  project delete <id>

Label CRUD:
  label create --project <id> --name "..." [--color #hex]
  label list [--project <id>]
  label dedupe --project <id> [--dry-run]

Iteration CRUD:
  iteration create --project <id> --name "..." --start YYYY-MM-DD --end YYYY-MM-DD
  iteration list [--project <id>]

Search:
  search "<query>"

Activity:
  activity list [--issue <id-or-key>]`)
}

type Config struct {
	Daemon   daemonConfig   `toml:"daemon"`
	Security securityConfig `toml:"security"`
}

type daemonConfig struct {
	SocketPath string `toml:"socket_path"`
	DataDir    string `toml:"data_dir"`
}

type securityConfig struct {
	UserToken string `toml:"user_token"`
	HMACKey   string `toml:"hmac_key"`
	InstallID string `toml:"install_id"`
}

func defaultDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "local-tracker")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "local-tracker")
}

func defaultConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "local-tracker")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "local-tracker")
}

func defaultSocketPath() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "local-tracker", "core.sock")
	}
	return fmt.Sprintf("/run/user/%d/local-tracker/core.sock", os.Getuid())
}

func configFilePath() string {
	return filepath.Join(defaultConfigDir(), "config.toml")
}

func dataDBPath(dataDir string) string {
	return filepath.Join(dataDir, "data.db")
}

func loadConfig() (*Config, error) {
	path := configFilePath()
	f, err := os.Open(path) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return nil, fmt.Errorf("open config %s: %w", path, err)
	}
	defer f.Close()

	return parseConfig(f)
}

func parseConfig(r io.Reader) (*Config, error) {
	cfg := &Config{}
	cfg.Daemon.SocketPath = defaultSocketPath()
	cfg.Daemon.DataDir = defaultDataDir()

	var section string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimPrefix(line, "[")
			section = strings.TrimSuffix(section, "]")
			section = strings.TrimSpace(section)
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, "\"")
		switch section {
		case "daemon":
			switch key {
			case "socket_path":
				cfg.Daemon.SocketPath = val
			case "data_dir":
				cfg.Daemon.DataDir = val
			}
		case "security":
			switch key {
			case "user_token":
				cfg.Security.UserToken = val
			case "hmac_key":
				cfg.Security.HMACKey = val
			case "install_id":
				cfg.Security.InstallID = val
			}
		}
	}
	return cfg, sc.Err()
}

func writeConfig(path, token, hmacKeyHex, installID string) error {
	cfg := fmt.Sprintf(`# Beart configuration — generated by beart init
# See docs/ops.md for full documentation

[daemon]
socket_path = "%s"
data_dir = "%s"

[security]
user_token = "%s"
hmac_key = "%s"
install_id = "%s"

[backup]
enabled = true
schedule = "0 3 * * 0"
keep = 8

[logging]
level = "info"
format = "json"

[policy]
default_auto_complete_parent = "review"
default_auto_reopen_parent = true
forbid_done_to_backlog = true
`,
		defaultSocketPath(), defaultDataDir(),
		token, hmacKeyHex, installID,
	)

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(cfg), 0600)
}

func connectDaemon() (*client.Client, error) {
	if remote := strings.TrimSpace(os.Getenv("BEART_REMOTE")); remote != "" {
		dialCfg, err := client.ParseRemoteURL(remote)
		if err != nil {
			return nil, fmt.Errorf("BEART_REMOTE: %w", err)
		}
		token := os.Getenv("BEART_AGENT_TOKEN")
		if token == "" {
			cfg, err := loadConfig()
			if err != nil {
				return nil, fmt.Errorf("load config: %w", err)
			}
			token = cfg.Security.UserToken
		}
		if token == "" {
			return nil, fmt.Errorf("no token for remote dial; set BEART_AGENT_TOKEN or run 'beart init'")
		}
		c, err := client.NewClientDial(dialCfg, token)
		if err != nil {
			return nil, fmt.Errorf("connect: %w", err)
		}
		return c, nil
	}

	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if cfg.Security.UserToken == "" {
		return nil, fmt.Errorf("no user token in config; run 'beart init' first")
	}
	c, err := client.NewClientDial(client.DefaultUnixDialConfig(cfg.Daemon.SocketPath), cfg.Security.UserToken)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	return c, nil
}

func printTable(headers []string, rows [][]string) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for i, h := range headers {
		if i > 0 {
			fmt.Fprint(w, "\t")
		}
		fmt.Fprint(w, h)
	}
	fmt.Fprintln(w)
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				fmt.Fprint(w, "\t")
			}
			fmt.Fprint(w, cell)
		}
		fmt.Fprintln(w)
	}
	_ = w.Flush()
}

func printKV(kv map[string]string) {
	for k, v := range kv {
		fmt.Printf("%s: %s\n", k, v)
	}
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func handleDaemon(args []string, jsonOut bool) {
	fmt.Fprintln(os.Stderr, "Run 'beartd' directly to start the daemon.")
	fmt.Fprintln(os.Stderr, "For systemd: systemctl --user start beart-daemon")
	os.Exit(1)
}

func handleStatus(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var status proto.DaemonStatusResult
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodDaemonStatus, nil, &status); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(status)
		return
	}

	printKV(map[string]string{
		"Version":        status.Version,
		"Uptime":         fmt.Sprintf("%ds", status.UptimeSeconds),
		"Connections":    fmt.Sprintf("%d", status.ConnCount),
		"DB Size":        fmt.Sprintf("%d bytes", status.DBSizeBytes),
		"Schema Version": fmt.Sprintf("%d", status.SchemaVersion),
		"Chain Status":   status.ChainStatus,
	})
}

func handleBackup(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.DaemonBackupResult
	// Offsite push (restic/rclone) may take longer than a local VACUUM.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if err := c.Call(ctx, proto.MethodDaemonBackup, nil, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Backup completed successfully.\n  path: %s\n  verified: %v\n", result.Path, result.Verified)
	if result.Offsite != nil && result.Offsite.Attempted {
		if result.Offsite.OK {
			fmt.Printf("  offsite: ok (%s)\n", result.Offsite.Backend)
		} else {
			fmt.Printf("  offsite: FAILED (%s): %s\n", result.Offsite.Backend, result.Offsite.Error)
			os.Exit(1)
		}
	}
}

func handleRestore(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart restore <snapshot>")
		os.Exit(2)
	}
	snapshot := args[0]

	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	dataFile := dataDBPath(cfg.Daemon.DataDir)
	backupFile := dataFile + ".bak"

	in, err := os.Open(snapshot) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening snapshot: %v\n", err)
		os.Exit(1)
	}
	defer in.Close()

	fmt.Fprintln(os.Stderr, "WARNING: Stop the daemon before restoring:")
	fmt.Fprintln(os.Stderr, "  systemctl --user stop beart-daemon")
	fmt.Fprintln(os.Stderr, "Proceeding in 3 seconds... Press Ctrl+C to abort")
	time.Sleep(3 * time.Second)

	if _, err := os.Stat(dataFile); err == nil {
		if err := os.Rename(dataFile, backupFile); err != nil {
			fmt.Fprintf(os.Stderr, "error backing up current data.db: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Existing data.db moved to %s\n", backupFile)
	}

	out, err := os.OpenFile(dataFile, os.O_CREATE|os.O_WRONLY, 0600) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating %s: %v\n", dataFile, err)
		os.Exit(1)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		fmt.Fprintf(os.Stderr, "error copying snapshot: %v\n", err)
		os.Exit(1)
	}
	if err := out.Sync(); err != nil {
		fmt.Fprintf(os.Stderr, "error syncing snapshot: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Restore complete. Start the daemon:")
	fmt.Println("  systemctl --user start beart-daemon")
}

func handleAgent(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart agent add|list|revoke|rotate-token|upgrade-caps")
		os.Exit(2)
	}
	switch args[0] {
	case "add":
		handleAgentAdd(args[1:], jsonOut)
	case "list":
		handleAgentList(args[1:], jsonOut)
	case "revoke":
		handleAgentRevoke(args[1:], jsonOut)
	case "rotate-token":
		handleRotateToken(args[1:], jsonOut, proto.ActorKindAgent)
	case "upgrade-caps":
		handleAgentUpgradeCaps(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown agent subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleAgentAdd(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("agent add", flag.ContinueOnError)
	capsJSON := fs.String("caps", "", "capabilities JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	name := fs.Arg(0)
	if name == "" {
		fmt.Fprintln(os.Stderr, "usage: beart agent add <name> [--caps <json>]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	caps := proto.DefaultAgentCapabilities()
	if *capsJSON != "" {
		if err := json.Unmarshal([]byte(*capsJSON), &caps); err != nil {
			fmt.Fprintf(os.Stderr, "error parsing capabilities: %v\n", err)
			os.Exit(1)
		}
	}

	var result proto.AgentAddResult
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodAgentAdd, proto.AgentAddParams{
		Name:         name,
		Capabilities: &caps,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Agent %q created (ID: %s)\n", result.Name, result.ID)
	fmt.Printf("Token: %s\n", result.Token)
	fmt.Println("WARNING: This token will NOT be shown again. Store it securely.")
	if remote := strings.TrimSpace(os.Getenv("BEART_REMOTE")); remote != "" {
		fmt.Println("Connected mode: use this dedicated agent token with BEART_REMOTE in MCP — never the user/bootstrap-user token.")
	}
	fmt.Println()
	printMCPConfigHint(result.Token)
}

func handleAgentList(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.AgentResult]
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodAgentList, proto.AgentListParams{}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Name", "Kind", "Enabled"},
		collect(result.Items, func(a proto.AgentResult) []string {
			return []string{a.ID, a.Name, string(a.Kind), fmt.Sprintf("%v", a.Enabled)}
		}),
	)
}

func handleAgentRevoke(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart agent revoke <id>")
		os.Exit(2)
	}
	id := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodAgentRevoke, proto.AgentRevokeParams{ID: id}, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(map[string]string{"status": "revoked", "id": id})
		return
	}
	fmt.Printf("Agent %s revoked.\n", id)
}

func handleUser(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart user add|list|revoke|rotate-token")
		os.Exit(2)
	}
	switch args[0] {
	case "add":
		handleUserAdd(args[1:], jsonOut)
	case "list":
		handleUserList(args[1:], jsonOut)
	case "revoke":
		handleUserRevoke(args[1:], jsonOut)
	case "rotate-token":
		handleRotateToken(args[1:], jsonOut, proto.ActorKindUser)
	case "--help", "-h", "help":
		fmt.Println(`Usage: beart user <command>

  add <name> [--caps json]   Mint human user token (server multi-human)
  list                       List human users
  revoke <id>                Disable a human user
  rotate-token <id>          Replace a human user's token (printed once)

Requires BEART_REMOTE against beart-server with a bootstrap-user (or admin) token.
OIDC/IdP is follow-on (BRT-108). See docs/self-host.md`)
	default:
		fmt.Fprintf(os.Stderr, "unknown user subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleUserAdd(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("user add", flag.ContinueOnError)
	capsJSON := fs.String("caps", "", "capabilities JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	name := fs.Arg(0)
	if name == "" {
		fmt.Fprintln(os.Stderr, "usage: beart user add <name> [--caps <json>]")
		fmt.Fprintln(os.Stderr, "Server multi-human: BEART_REMOTE=tls://… BEART_AGENT_TOKEN=<bootstrap-user> beart user add alice")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	caps := proto.DefaultHumanCapabilities()
	if *capsJSON != "" {
		if err := json.Unmarshal([]byte(*capsJSON), &caps); err != nil {
			fmt.Fprintf(os.Stderr, "error parsing capabilities: %v\n", err)
			os.Exit(1)
		}
	}

	var result proto.UserAddResult
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodUserAdd, proto.UserAddParams{
		Name:         name,
		Capabilities: &caps,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("User %q created (ID: %s)\n", result.Name, result.ID)
	fmt.Printf("Token: %s\n", result.Token)
	fmt.Println("WARNING: This token will NOT be shown again. Store it securely.")
	fmt.Println("Use with BEART_REMOTE for CLI/TUI against beart-server — not for cloud MCP (mint an agent instead).")
	fmt.Println()
	if remote := strings.TrimSpace(os.Getenv("BEART_REMOTE")); remote != "" {
		fmt.Printf("Example:\n  export BEART_REMOTE=%s\n  export BEART_AGENT_TOKEN=%s\n  beart doctor\n", remote, result.Token)
	}
}

func handleUserList(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.UserResult]
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodUserList, proto.UserListParams{}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Name", "Kind", "Enabled"},
		collect(result.Items, func(u proto.UserResult) []string {
			return []string{u.ID, u.Name, string(u.Kind), fmt.Sprintf("%v", u.Enabled)}
		}),
	)
}

func handleUserRevoke(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart user revoke <id>")
		os.Exit(2)
	}
	id := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodUserRevoke, proto.UserRevokeParams{ID: id}, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(map[string]string{"status": "revoked", "id": id})
		return
	}
	fmt.Printf("User %s revoked.\n", id)
}

func handleRotateToken(args []string, jsonOut bool, kind proto.ActorKind) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "usage: beart %s rotate-token <id>\n", kind)
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := rotateToken(ctx, c, kind, args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printRotatedToken(os.Stdout, result, result.ID == c.Actor().ID)
}

func rotateToken(ctx context.Context, c rpcCaller, kind proto.ActorKind, id string) (result proto.RotateTokenResult, err error) {
	method := proto.MethodAgentRotateToken
	if kind == proto.ActorKindUser {
		method = proto.MethodUserRotateToken
	}
	err = c.Call(ctx, method, proto.RotateTokenParams{ID: id}, &result)
	return result, err
}

// printRotatedToken prints the new token once. self means the caller rotated
// the token this CLI is using, so its own credentials are now stale.
func printRotatedToken(w io.Writer, result proto.RotateTokenResult, self bool) {
	label := "Agent"
	if result.Kind == proto.ActorKindUser {
		label = "User"
	}
	fmt.Fprintf(w, "%s %q token rotated (ID: %s)\n", label, result.Name, result.ID)
	fmt.Fprintf(w, "Token: %s\n", result.Token)
	fmt.Fprintln(w, "WARNING: This token will NOT be shown again. Store it securely.")
	fmt.Fprintln(w, "The previous token is now invalid.")
	if self {
		fmt.Fprintln(w, "You rotated the token this CLI uses: update BEART_AGENT_TOKEN or security.user_token in config.toml before the next command.")
	}
}

func handleAgentUpgradeCaps(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("agent upgrade-caps", flag.ContinueOnError)
	all := fs.Bool("all", false, "upgrade all enabled agents")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	targetID := fs.Arg(0)
	if !*all && targetID == "" {
		fmt.Fprintln(os.Stderr, "usage: beart agent upgrade-caps --all")
		fmt.Fprintln(os.Stderr, "       beart agent upgrade-caps <agent-id>")
		os.Exit(2)
	}
	if *all && targetID != "" {
		fmt.Fprintln(os.Stderr, "error: use either --all or a single agent id, not both")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var list proto.PageResponse[proto.AgentResult]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodAgentList, proto.AgentListParams{}, &list); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	caps := proto.DefaultAgentCapabilities()
	var upgraded []string
	for _, agent := range list.Items {
		if agent.Kind != proto.ActorKindAgent || !agent.Enabled {
			continue
		}
		if !*all && agent.ID != targetID {
			continue
		}
		var result proto.AgentResult
		if err := c.Call(ctx, proto.MethodAgentUpdate, proto.AgentUpdateParams{
			ID:           agent.ID,
			Capabilities: &caps,
		}, &result); err != nil {
			fmt.Fprintf(os.Stderr, "error upgrading %s (%s): %v\n", agent.Name, agent.ID, err)
			os.Exit(1)
		}
		upgraded = append(upgraded, fmt.Sprintf("%s (%s)", agent.Name, agent.ID))
	}

	if len(upgraded) == 0 {
		fmt.Fprintln(os.Stderr, "error: no matching agents found")
		os.Exit(1)
	}

	if jsonOut {
		printJSON(map[string]any{"upgraded": upgraded, "capabilities": caps})
		return
	}
	fmt.Println("Upgraded agent capabilities to current defaults:")
	for _, line := range upgraded {
		fmt.Printf("  %s\n", line)
	}
	fmt.Println("Restart MCP in your host to refresh tools/list.")
}

func handleAudit(args []string, jsonOut bool) {
	if len(args) == 0 || args[0] != "verify" {
		fmt.Fprintln(os.Stderr, "usage: beart audit verify")
		os.Exit(2)
	}
	handleAuditVerify(args[1:], jsonOut)
}

func handleAuditVerify(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	defer c.Close()

	var result proto.AuditVerifyResult
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodAuditVerify, nil, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	if jsonOut {
		printJSON(result)
	} else if result.Ok {
		fmt.Printf("Chain OK — %d activities verified\n", result.VerifiedCount)
	} else {
		fmt.Printf("Chain BROKEN — %d activities verified, %d broken\n", result.VerifiedCount, result.BrokenCount)
		if result.FirstBrokenActivityID != nil {
			fmt.Printf("First broken activity: %s\n", *result.FirstBrokenActivityID)
		}
	}

	if !result.Ok {
		os.Exit(1)
	}
}

func handleMigrate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	force := fs.Bool("force", false, "proceed even if daemon is running")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if !*force {
		if conn, err := net.DialTimeout("unix", cfg.Daemon.SocketPath, 2*time.Second); err == nil {
			_ = conn.Close()
			fmt.Fprintln(os.Stderr, "Daemon appears to be running. Stop it first (systemctl --user stop beart-daemon) or use --force to proceed.")
			os.Exit(1)
		}
	}

	dataFile := dataDBPath(cfg.Daemon.DataDir)
	if _, err := os.Stat(dataFile); os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "data.db not found; run 'beart init' first")
		os.Exit(1)
	}

	db, err := sql.Open("sqlite", dataFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			fmt.Fprintf(os.Stderr, "error applying pragma %q: %v\n", p, err)
			os.Exit(1)
		}
	}

	var currentVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&currentVersion); err != nil {
		fmt.Fprintf(os.Stderr, "error reading user_version: %v\n", err)
		os.Exit(1)
	}

	if err := core.RunMigrations(db); err != nil {
		fmt.Fprintf(os.Stderr, "error applying migrations: %v\n", err)
		os.Exit(1)
	}

	var newVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&newVersion); err != nil {
		fmt.Fprintf(os.Stderr, "error reading user_version: %v\n", err)
		os.Exit(1)
	}
	applied := newVersion - currentVersion

	if jsonOut {
		printJSON(map[string]int{"applied": applied, "current_version": newVersion})
		return
	}
	if applied == 0 {
		fmt.Println("No pending migrations.")
	} else {
		fmt.Printf("Applied %d migration(s).\n", applied)
	}
}

func handleConfig(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart config show|validate")
		os.Exit(2)
	}
	switch args[0] {
	case "show":
		handleConfigShow(args[1:], jsonOut)
	case "validate":
		handleConfigValidate(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown config subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleConfigShow(args []string, jsonOut bool) {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if jsonOut {
		redacted := map[string]any{
			"daemon":   cfg.Daemon,
			"security": map[string]string{"user_token": redactToken(cfg.Security.UserToken), "hmac_key": redactKey(cfg.Security.HMACKey), "install_id": cfg.Security.InstallID},
		}
		printJSON(redacted)
		return
	}
	printKV(map[string]string{
		"daemon.socket_path":  cfg.Daemon.SocketPath,
		"daemon.data_dir":     cfg.Daemon.DataDir,
		"security.token":      redactToken(cfg.Security.UserToken),
		"security.hmac_key":   redactKey(cfg.Security.HMACKey),
		"security.install_id": cfg.Security.InstallID,
	})
}

func handleConfigValidate(args []string, jsonOut bool) {
	_, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "CONFIG INVALID: %v\n", err)
		if jsonOut {
			printJSON(map[string]any{"valid": false, "error": err.Error()})
		}
		os.Exit(1)
	}
	if jsonOut {
		printJSON(map[string]any{"valid": true, "error": nil})
		return
	}
	fmt.Println("Config OK.")
}

func redactToken(s string) string {
	if len(s) <= 7 {
		return "***"
	}
	return s[:3] + "****" + s[len(s)-4:]
}

func redactKey(s string) string {
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

func handleIssue(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart issue create|list|deleted|get|update|state|delete|restore")
		fmt.Fprintln(os.Stderr, "usage: beart issue create|list|get|update|state|delete|dep")
		os.Exit(2)
	}
	switch args[0] {
	case "create":
		handleIssueCreate(args[1:], jsonOut)
	case "list":
		handleIssueList(args[1:], jsonOut)
	case "deleted":
		handleIssueDeleted(args[1:], jsonOut)
	case "get":
		handleIssueGet(args[1:], jsonOut)
	case "update":
		handleIssueUpdate(args[1:], jsonOut)
	case "state":
		handleIssueState(args[1:], jsonOut)
	case "delete":
		handleIssueDelete(args[1:], jsonOut)
	case "restore":
		handleIssueRestore(args[1:], jsonOut)
	case "dep":
		handleIssueDep(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown issue subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleIssueCreate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("issue create", flag.ContinueOnError)
	projectID := fs.String("project", "", "project ID (required)")
	title := fs.String("title", "", "issue title (required)")
	description := fs.String("description", "", "issue description")
	state := fs.String("state", "", "initial state")
	priority := fs.String("priority", "", "priority")
	parentID := fs.String("parent", "", "parent issue ID")
	assigneeID := fs.String("assignee", "", "assignee actor ID")
	dueDate := fs.String("due", "", "due date (YYYY-MM-DD)")
	labels := fs.String("labels", "", "comma-separated label IDs")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *projectID == "" || *title == "" {
		fmt.Fprintln(os.Stderr, "usage: beart issue create --project <id> --title \"...\" [flags]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	params := proto.IssueCreateParams{
		ProjectID:   *projectID,
		Title:       *title,
		Description: *description,
		State:       *state,
		Priority:    *priority,
	}
	if *parentID != "" {
		params.ParentID = parentID
	}
	if *assigneeID != "" {
		params.AssigneeID = assigneeID
	}
	if *dueDate != "" {
		params.DueDate = dueDate
	}
	if *labels != "" {
		params.Labels = strings.Split(*labels, ",")
	}

	var result proto.Issue
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueCreate, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Created %s: %s\n", result.IssueKey, result.Title)
}

func handleIssueList(args []string, jsonOut bool) {
	opts, err := parseIssueListArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	params, err := issueListParams(opts, c.Actor().ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	var result proto.PageResponse[proto.Issue]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueList, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	for i := range result.Items {
		fillAssigneeName(&result.Items[i])
	}

	if jsonOut {
		printJSON(issueListJSON(result))
		return
	}
	printTable(
		[]string{"Key", "Title", "State", "Priority", "Assignee"},
		collect(result.Items, func(i proto.Issue) []string {
			return []string{i.IssueKey, i.Title, i.State, i.Priority, i.AssigneeName}
		}),
	)
}

// fillAssigneeName makes AssigneeName always displayable: "Unassigned" without
// an assignee, or the actor ID when the daemon predates assignee_name.
func fillAssigneeName(issues ...*proto.Issue) {
	for _, i := range issues {
		switch {
		case i == nil || i.AssigneeName != "":
		case i.AssigneeID != nil && *i.AssigneeID != "":
			i.AssigneeName = *i.AssigneeID
		default:
			i.AssigneeName = "Unassigned"
		}
	}
}

func handleIssueGet(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart issue get <id-or-key>")
		os.Exit(2)
	}
	idOrKey := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.IssueGetResult
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: idOrKey}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fillAssigneeName(result.Issue, result.Refs.Parent)
	fillAssigneeName(result.Refs.Children...)
	fillAssigneeName(result.Refs.Blocking...)
	fillAssigneeName(result.Refs.BlockedBy...)

	if jsonOut {
		printJSON(result)
		return
	}
	i := result.Issue
	printKV(map[string]string{
		"ID":       i.ID,
		"Key":      i.IssueKey,
		"Title":    i.Title,
		"State":    i.State,
		"Priority": i.Priority,
		"Assignee": i.AssigneeName,
		"Project":  i.ProjectID,
		"Version":  fmt.Sprintf("%d", i.Version),
	})
}

const issueUpdateUsage = `usage: beart issue update <id> [--title=...] [--priority=urgent|high|medium|low|none] [--expected-version=N]
                          [--description=... | --description-stdin | --clear-description]
                          [--assignee=<actor-id|handle> | --unassign]
                          [--due=YYYY-MM-DD | --clear-due]
                          [--iteration=<id|name> | --clear-iteration]
                          [--add-label=<name|id>] [--remove-label=<name|id>]
       beart issue update <id> --state=...`

// issueUpdateOpts holds parsed `issue update` flags. Pointer fields are nil
// when the flag was omitted, so an explicit empty value stays distinguishable.
type issueUpdateOpts struct {
	ID               string
	Title            *string
	State            *string
	Priority         *string
	Description      *string // --description, or "" for --clear-description
	DescriptionStdin bool
	Assignee         *string // actor ID or handle; resolved by the daemon
	Unassign         bool
	Due              *string // YYYY-MM-DD, or "" for --clear-due
	Iteration        *string // iteration ID or name, or "" for --clear-iteration
	AddLabels        []string
	RemoveLabels     []string
	ExpectedVersion  int // 0 when omitted
}

// stringList is a repeatable string flag (--add-label, --remove-label).
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// parseIssueUpdateArgs parses and validates `issue update` arguments. It does
// no I/O; every error it returns is a usage error.
func parseIssueUpdateArgs(args []string) (issueUpdateOpts, error) {
	var opts issueUpdateOpts
	if len(args) < 1 {
		return opts, errors.New("missing issue id")
	}
	opts.ID = args[0]

	fs := flag.NewFlagSet("issue update", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // the caller reports errors
	title := fs.String("title", "", "new title")
	state := fs.String("state", "", "new state")
	priority := fs.String("priority", "", "new priority")
	description := fs.String("description", "", "new description (empty clears)")
	descriptionStdin := fs.Bool("description-stdin", false, "read description from stdin")
	clearDescription := fs.Bool("clear-description", false, "clear the description")
	assignee := fs.String("assignee", "", "assign to an actor ID or handle")
	unassign := fs.Bool("unassign", false, "clear the assignee")
	due := fs.String("due", "", "due date (YYYY-MM-DD)")
	clearDue := fs.Bool("clear-due", false, "clear the due date")
	iteration := fs.String("iteration", "", "iteration ID or name")
	clearIteration := fs.Bool("clear-iteration", false, "clear the iteration")
	var addLabels, removeLabels stringList
	fs.Var(&addLabels, "add-label", "add a label by name or ID (repeatable)")
	fs.Var(&removeLabels, "remove-label", "remove a label by name or ID (repeatable)")
	expectedVersion := fs.Int("expected-version", 0, "fail unless the issue is at this version")
	if err := fs.Parse(args[1:]); err != nil {
		return opts, err
	}
	// flag stops at the first positional, which would silently drop later flags.
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q (quote values containing spaces)", fs.Arg(0))
	}

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	// --flag=false is the same as omitting a boolean flag.
	set["description-stdin"] = *descriptionStdin
	set["clear-description"] = *clearDescription
	set["unassign"] = *unassign
	set["clear-due"] = *clearDue
	set["clear-iteration"] = *clearIteration
	if len(addLabels) > 0 {
		set["add-label"] = true
	}
	if len(removeLabels) > 0 {
		set["remove-label"] = true
	}

	if set["state"] {
		conflict := ""
		if set["title"] || set["priority"] {
			conflict = "--title or --priority"
		} else {
			for _, name := range []string{"description", "description-stdin", "clear-description", "assignee", "unassign", "due", "clear-due", "iteration", "clear-iteration", "add-label", "remove-label", "expected-version"} {
				if set[name] {
					conflict = "--" + name
					break
				}
			}
		}
		if conflict != "" {
			//lint:ignore ST1005 user-facing message kept verbatim
			return opts, fmt.Errorf("--state cannot be combined with %s. Use 'beart issue state <id> <state>' for state changes.", conflict)
		}
		if *state == "" {
			return opts, errors.New("state cannot be empty")
		}
		opts.State = state
		return opts, nil
	}

	descriptionFlags := 0
	for _, name := range []string{"description", "description-stdin", "clear-description"} {
		if set[name] {
			descriptionFlags++
		}
	}
	if descriptionFlags > 1 {
		return opts, errors.New("--description, --description-stdin and --clear-description are mutually exclusive")
	}
	if set["assignee"] && set["unassign"] {
		return opts, errors.New("--assignee and --unassign are mutually exclusive")
	}
	if set["due"] && set["clear-due"] {
		return opts, errors.New("--due and --clear-due are mutually exclusive")
	}
	if set["iteration"] && set["clear-iteration"] {
		return opts, errors.New("--iteration and --clear-iteration are mutually exclusive")
	}
	if set["assignee"] {
		if strings.TrimSpace(*assignee) == "" {
			return opts, errors.New("assignee cannot be empty (use --unassign to clear it)")
		}
		opts.Assignee = assignee
	}
	opts.Unassign = set["unassign"]
	if set["due"] {
		if err := validateCLIDueDate(*due); err != nil {
			return opts, err
		}
		opts.Due = due
	}
	if set["clear-due"] {
		empty := ""
		opts.Due = &empty
	}
	if set["iteration"] {
		if strings.TrimSpace(*iteration) == "" {
			return opts, errors.New("iteration cannot be empty (use --clear-iteration to clear it)")
		}
		opts.Iteration = iteration
	}
	if set["clear-iteration"] {
		empty := ""
		opts.Iteration = &empty
	}
	opts.AddLabels = addLabels
	opts.RemoveLabels = removeLabels
	if err := checkLabelFlagValues(opts.AddLabels, "--add-label"); err != nil {
		return opts, err
	}
	if err := checkLabelFlagValues(opts.RemoveLabels, "--remove-label"); err != nil {
		return opts, err
	}
	if set["expected-version"] {
		if *expectedVersion < 1 {
			return opts, errors.New("--expected-version must be >= 1")
		}
		opts.ExpectedVersion = *expectedVersion
	}
	if set["title"] {
		if *title == "" {
			return opts, errors.New("title cannot be empty")
		}
		opts.Title = title
	}
	if set["priority"] {
		switch *priority {
		case proto.PriorityUrgent, proto.PriorityHigh, proto.PriorityMedium, proto.PriorityLow, proto.PriorityNone:
			opts.Priority = priority
		default:
			return opts, fmt.Errorf("invalid priority %q (valid: urgent, high, medium, low, none)", *priority)
		}
	}
	switch {
	case set["description"]:
		opts.Description = description
	case set["clear-description"]:
		empty := ""
		opts.Description = &empty
	case set["description-stdin"]:
		opts.DescriptionStdin = true
	}

	if descriptionFlags == 0 && !set["title"] && !set["priority"] && !set["assignee"] && !set["unassign"] &&
		opts.Due == nil && opts.Iteration == nil && len(opts.AddLabels) == 0 && len(opts.RemoveLabels) == 0 {
		return opts, errors.New("no fields to update")
	}
	return opts, nil
}

// buildIssueUpdateParams converts parsed options to RPC params, reading the
// description from stdin only when --description-stdin was given.
func buildIssueUpdateParams(opts issueUpdateOpts, stdin io.Reader) (proto.IssueUpdateParams, error) {
	params := proto.IssueUpdateParams{
		IssueID:         opts.ID,
		Title:           opts.Title,
		Description:     opts.Description,
		Priority:        opts.Priority,
		DueDate:         opts.Due,
		IterationID:     opts.Iteration,
		ExpectedVersion: opts.ExpectedVersion,
	}
	if opts.DescriptionStdin {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return params, fmt.Errorf("read description from stdin: %w", err)
		}
		text := string(data)
		if trimmed, ok := strings.CutSuffix(text, "\n"); ok {
			text = strings.TrimSuffix(trimmed, "\r")
		}
		params.Description = &text
	}
	// JSON encoding would silently replace invalid bytes with U+FFFD.
	if params.Description != nil && !utf8.ValidString(*params.Description) {
		return params, errors.New("description is not valid UTF-8")
	}
	return params, nil
}

// formatIssueUpdateError renders an RPC failure without the "error: " prefix.
// client.Call converts *proto.RPCError to *client.ClientError; accept both.
func formatIssueUpdateError(err error) string {
	var code int
	var data any
	var clientErr *client.ClientError
	var rpcErr *proto.RPCError
	switch {
	case errors.As(err, &clientErr):
		code, data = clientErr.Code, clientErr.Data
	case errors.As(err, &rpcErr):
		code, data = rpcErr.Code, rpcErr.Data
	}
	m, _ := data.(map[string]any)
	if code == proto.CodeValidation {
		if reason, _ := m["reason"].(string); reason != "" {
			return fmt.Sprintf("validation error (%v): %s", m["field"], reason)
		}
	}
	if code != proto.CodeConflict {
		return fmt.Sprintf("%v", err)
	}
	const msg = "E_CONFLICT: version conflict"
	if m != nil {
		switch v := m["current_version"].(type) {
		case int:
			return fmt.Sprintf("%s (current_version=%d)", msg, v)
		case float64: // decoded from JSON
			return fmt.Sprintf("%s (current_version=%.0f)", msg, v)
		}
	}
	return msg
}

type rpcCaller interface {
	Call(ctx context.Context, method string, params, result any) error
}

// applyIssueUpdate sends the assignee change and/or the field update. They are
// separate RPCs, so the assignee goes first: a bad assignee or stale version
// then fails before anything changes. assigned reports whether the assignee
// change was committed, including when the later field update fails.
func applyIssueUpdate(ctx context.Context, c rpcCaller, opts issueUpdateOpts, params proto.IssueUpdateParams) (issue proto.Issue, assigned bool, err error) {
	if opts.Assignee != nil || opts.Unassign {
		if err := c.Call(ctx, proto.MethodIssueSetAssignee, proto.IssueSetAssigneeParams{
			IssueID:         opts.ID,
			ActorID:         opts.Assignee,
			ExpectedVersion: opts.ExpectedVersion,
		}, &issue); err != nil {
			return issue, false, err
		}
		assigned = true
		if !issueUpdateHasFields(params) {
			return issue, assigned, nil
		}
		if opts.ExpectedVersion > 0 {
			params.ExpectedVersion = issue.Version // the assignment bumped it
		}
	}
	var updated proto.Issue
	err = c.Call(ctx, proto.MethodIssueUpdate, params, &updated)
	return updated, assigned, err
}

func handleIssueUpdate(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, issueUpdateUsage)
		os.Exit(2)
	}
	opts, err := parseIssueUpdateArgs(args)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		fmt.Fprintln(os.Stderr, issueUpdateUsage)
		os.Exit(2)
	}
	params, err := buildIssueUpdateParams(opts, os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	if opts.State != nil {
		var stateResult proto.IssueUpdateStateResult
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
			IssueID: opts.ID,
			State:   *opts.State,
		}, &stateResult); err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
			os.Exit(1)
		}
		if jsonOut {
			printJSON(stateResult)
			return
		}
		fmt.Printf("Issue %s state updated to %s (v%d)\n", opts.ID, stateResult.State, stateResult.Version)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := resolveIssueUpdate(ctx, c, opts, &params); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
		os.Exit(1)
	}

	result, assigned, err := applyIssueUpdate(ctx, c, opts, params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
		if assigned {
			fmt.Fprintln(os.Stderr, "note: the assignee was changed, but updating the other fields failed")
		}
		os.Exit(1)
	}
	fillAssigneeName(&result)

	if jsonOut {
		printJSON(result)
		return
	}
	if assigned {
		fmt.Printf("Issue %s updated (assignee: %s).\n", opts.ID, result.AssigneeName)
		return
	}
	fmt.Printf("Issue %s updated.\n", opts.ID)
}

func handleIssueState(args []string, jsonOut bool) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: beart issue state <id> <new-state>")
		os.Exit(2)
	}
	id, newState := args[0], args[1]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.IssueUpdateStateResult
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
		IssueID: id,
		State:   newState,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Issue %s → %s (v%d)\n", id, result.State, result.Version)
}

func handleIssueDelete(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart issue delete <id>")
		os.Exit(2)
	}
	id := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueDelete, proto.IssueDeleteParams{IssueID: id}, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(map[string]string{"status": "deleted", "id": id})
		return
	}
	fmt.Printf("Issue %s deleted.\n", id)
}

func handleProject(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart project create|list|get|update|delete")
		os.Exit(2)
	}
	switch args[0] {
	case "create":
		handleProjectCreate(args[1:], jsonOut)
	case "list":
		handleProjectList(args[1:], jsonOut)
	case "get":
		handleProjectGet(args[1:], jsonOut)
	case "update":
		handleProjectUpdate(args[1:], jsonOut)
	case "delete":
		handleProjectDelete(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown project subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleProjectCreate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("project create", flag.ContinueOnError)
	name := fs.String("name", "", "project name (required)")
	identifier := fs.String("identifier", "", "project identifier 2-5 chars (required)")
	description := fs.String("description", "", "project description")
	noSeedLabels := fs.Bool("no-seed-labels", false, "skip seeding default labels")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *name == "" || *identifier == "" {
		fmt.Fprintln(os.Stderr, "usage: beart project create --name \"...\" --identifier XX [--no-seed-labels]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.Project
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	seedLabels := !*noSeedLabels
	if err := c.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{
		Name:        *name,
		Identifier:  *identifier,
		Description: *description,
		SeedLabels:  &seedLabels,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Project %q created (ID: %s, identifier: %s)\n", result.Name, result.ID, result.Identifier)
}

func handleProjectList(args []string, jsonOut bool) {
	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.Project]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Name", "Identifier"},
		collect(result.Items, func(p proto.Project) []string {
			return []string{p.ID, p.Name, p.Identifier}
		}),
	)
}

func handleProjectGet(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart project get <id-or-identifier>")
		os.Exit(2)
	}
	idOrIdent := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.Project
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodProjectGet, proto.ProjectGetParams{ProjectID: idOrIdent}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printKV(map[string]string{
		"ID":         result.ID,
		"Name":       result.Name,
		"Identifier": result.Identifier,
	})
}

func handleProjectUpdate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("project update", flag.ContinueOnError)
	name := fs.String("name", "", "new project name")
	description := fs.String("description", "", "new description")
	autoCompleteParent := fs.String("auto-complete-parent", "", "new auto complete parent state")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	id := fs.Arg(0)
	if id == "" {
		fmt.Fprintln(os.Stderr, "usage: beart project update <id> [--name \"...\"] [--description \"...\"] [--auto-complete-parent \"...\"]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	params := proto.ProjectUpdateParams{
		ProjectID: id,
	}
	if *name != "" {
		params.Name = name
	}
	if *description != "" {
		params.Description = description
	}
	if *autoCompleteParent != "" {
		params.AutoCompleteParent = autoCompleteParent
	}

	var result proto.Project
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodProjectUpdate, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Project %s updated.\n", result.ID)
}

func handleProjectDelete(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart project delete <id>")
		os.Exit(2)
	}
	id := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodProjectDelete, proto.ProjectDeleteParams{ProjectID: id}, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(map[string]string{"status": "deleted", "id": id})
		return
	}
	fmt.Printf("Project %s deleted.\n", id)
}

func handleLabel(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart label create|list|dedupe")
		os.Exit(2)
	}
	switch args[0] {
	case "create":
		handleLabelCreate(args[1:], jsonOut)
	case "list":
		handleLabelList(args[1:], jsonOut)
	case "dedupe":
		handleLabelDedupe(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown label subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleLabelCreate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("label create", flag.ContinueOnError)
	projectID := fs.String("project", "", "project ID (required)")
	name := fs.String("name", "", "label name (required)")
	color := fs.String("color", "", "color hex code")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *projectID == "" || *name == "" {
		fmt.Fprintln(os.Stderr, "usage: beart label create --project <id> --name \"...\" [--color #hex]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.Label
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodLabelCreate, proto.LabelCreateParams{
		ProjectID: *projectID,
		Name:      *name,
		Color:     *color,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Label %q created (ID: %s)\n", result.Name, result.ID)
}

func handleLabelList(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("label list", flag.ContinueOnError)
	projectID := fs.String("project", "", "filter by project ID")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.Label]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	params := proto.LabelListParams{}
	if *projectID != "" {
		params.ProjectID = *projectID
	}
	if err := c.Call(ctx, proto.MethodLabelList, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Name", "Color"},
		collect(result.Items, func(l proto.Label) []string {
			return []string{l.ID, l.Name, l.Color}
		}),
	)
}

func handleLabelDedupe(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("label dedupe", flag.ContinueOnError)
	projectID := fs.String("project", "", "project ID or identifier (required)")
	dryRun := fs.Bool("dry-run", false, "report duplicates without merging")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *projectID == "" {
		fmt.Fprintln(os.Stderr, "usage: beart label dedupe --project <id> [--dry-run]")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.LabelDedupeResult
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodLabelDedupe, proto.LabelDedupeParams{
		ProjectID: *projectID,
		DryRun:    *dryRun,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	if result.DryRun {
		fmt.Printf("Would merge %d duplicate label(s)\n", result.Merged)
		return
	}
	fmt.Printf("Merged %d duplicate label(s)\n", result.Merged)
}

func handleIteration(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart iteration create|list")
		os.Exit(2)
	}
	switch args[0] {
	case "create":
		handleIterationCreate(args[1:], jsonOut)
	case "list":
		handleIterationList(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown iteration subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleIterationCreate(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("iteration create", flag.ContinueOnError)
	projectID := fs.String("project", "", "project ID (required)")
	name := fs.String("name", "", "iteration name (required)")
	startDate := fs.String("start", "", "start date YYYY-MM-DD (required)")
	endDate := fs.String("end", "", "end date YYYY-MM-DD (required)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *projectID == "" || *name == "" || *startDate == "" || *endDate == "" {
		fmt.Fprintln(os.Stderr, "usage: beart iteration create --project <id> --name \"...\" --start YYYY-MM-DD --end YYYY-MM-DD")
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.Iteration
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIterationCreate, proto.IterationCreateParams{
		ProjectID: *projectID,
		Name:      *name,
		StartDate: *startDate,
		EndDate:   *endDate,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Iteration %q created (ID: %s)\n", result.Name, result.ID)
}

func handleIterationList(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("iteration list", flag.ContinueOnError)
	projectID := fs.String("project", "", "filter by project ID")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.Iteration]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	params := proto.IterationListParams{}
	if *projectID != "" {
		params.ProjectID = *projectID
	}
	if err := c.Call(ctx, proto.MethodIterationList, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Name", "Start", "End"},
		collect(result.Items, func(it proto.Iteration) []string {
			return []string{it.ID, it.Name, it.StartDate, it.EndDate}
		}),
	)
}

func handleSearch(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart search \"<query>\"")
		os.Exit(2)
	}
	query := strings.Join(args, " ")

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.SearchResult]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodSearchIssues, proto.SearchIssuesParams{
		Query: query,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"Key", "Title", "Snippet", "Rank"},
		collect(result.Items, func(s proto.SearchResult) []string {
			return []string{s.Issue.IssueKey, s.Issue.Title, s.Snippet, fmt.Sprintf("%.2f", s.Rank)}
		}),
	)
}

func handleActivity(args []string, jsonOut bool) {
	if len(args) == 0 || args[0] != "list" {
		fmt.Fprintln(os.Stderr, "usage: beart activity list [--issue <id-or-key>] [--limit N] [--cursor ID]")
		os.Exit(2)
	}
	handleActivityList(args[1:], jsonOut)
}

func handleActivityList(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("activity list", flag.ContinueOnError)
	issueID := fs.String("issue", "", "filter by issue ID or key")
	limit := fs.Int("limit", 50, "max results (default 50, max 200)")
	cursor := fs.String("cursor", "", "pagination cursor (activity ID)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.Activity]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	params := proto.AuditListActivitiesParams{
		PageRequest: proto.PageRequest{
			Limit:  *limit,
			Cursor: *cursor,
		},
	}
	if *issueID != "" {
		params.IssueID = *issueID
	}
	if err := c.Call(ctx, proto.MethodAuditListActivities, params, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"ID", "Event", "Actor", "Created"},
		collect(result.Items, func(a proto.Activity) []string {
			return []string{a.ID, a.EventType, a.ActorID, a.CreatedAt}
		}),
	)
}

func collect[T any](items []T, fn func(T) []string) [][]string {
	out := make([][]string, len(items))
	for i, item := range items {
		out[i] = fn(item)
	}
	return out
}

func handleInit(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	systemd := fs.Bool("systemd", false, "install systemd user unit")
	force := fs.Bool("force", false, "overwrite existing configuration")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	configDir := defaultConfigDir()
	dataDir := defaultDataDir()
	configPath := configFilePath()
	dbPath := dataDBPath(dataDir)

	if !*force {
		if _, err := os.Stat(configPath); err == nil {
			fmt.Fprintln(os.Stderr, "Already initialized. Use --force to reinitialize.")
			os.Exit(1)
		}
		if _, err := os.Stat(dbPath); err == nil {
			fmt.Fprintln(os.Stderr, "data.db already exists. Use --force to reinitialize.")
			os.Exit(1)
		}
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		fmt.Fprintf(os.Stderr, "error generating token: %v\n", err)
		os.Exit(1)
	}
	userToken := "bt_" + base64.RawURLEncoding.EncodeToString(tokenBytes)

	hmacKeyBytes := make([]byte, 32)
	if _, err := rand.Read(hmacKeyBytes); err != nil {
		fmt.Fprintf(os.Stderr, "error generating HMAC key: %v\n", err)
		os.Exit(1)
	}
	hmacKeyHex := hex.EncodeToString(hmacKeyBytes)

	installID := core.NewUUIDv7()

	if err := os.MkdirAll(configDir, 0700); err != nil {
		fmt.Fprintf(os.Stderr, "error creating config dir: %v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		fmt.Fprintf(os.Stderr, "error creating data dir: %v\n", err)
		os.Exit(1)
	}

	if *force {
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
	}

	db, err := openAndMigrate(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error initializing database: %v\n", err)
		os.Exit(1)
	}

	userActorID := core.NewUUIDv7()
	currentUser, err := user.Current()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error getting current user: %v\n", err)
		os.Exit(1)
	}
	userName := currentUser.Username

	tokenHashBytes := sha256.Sum256([]byte(userToken))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	caps, _ := json.Marshal(proto.AllCapabilities())
	now := core.NowMS()

	tx, err := db.Begin()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error beginning transaction: %v\n", err)
		os.Exit(1)
	}

	if _, err := tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'user', ?, ?, 1, ?, ?)`,
		userActorID, userName, tokenHash, string(caps), now, now,
	); err != nil {
		_ = tx.Rollback()
		fmt.Fprintf(os.Stderr, "error seeding user actor: %v\n", err)
		os.Exit(1)
	}

	if err := core.CreateGenesis(tx, hmacKeyBytes, installID); err != nil {
		_ = tx.Rollback()
		fmt.Fprintf(os.Stderr, "error creating chain genesis: %v\n", err)
		os.Exit(1)
	}

	if err := tx.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "error committing init: %v\n", err)
		os.Exit(1)
	}

	_ = db.Close()

	if err := writeConfig(configPath, userToken, hmacKeyHex, installID); err != nil {
		fmt.Fprintf(os.Stderr, "error writing config: %v\n", err)
		os.Exit(1)
	}

	if *systemd {
		if err := installSystemdUnit(); err != nil {
			fmt.Fprintf(os.Stderr, "error installing systemd unit: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Systemd unit installed.")
	}

	if jsonOut {
		printJSON(map[string]string{
			"install_id": installID,
			"token":      userToken,
			"config":     configPath,
			"data_db":    dbPath,
		})
		return
	}

	fmt.Println("Beart initialized.")
	fmt.Println()
	fmt.Printf("  Config:  %s\n", configPath)
	fmt.Printf("  Data:    %s\n", dbPath)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Println("  1. Start the daemon:")
	if *systemd {
		fmt.Println("     systemctl --user enable --now beart-daemon")
	} else {
		fmt.Println("     beart daemon")
	}
	fmt.Println("  2. Create a project:")
	fmt.Println("     beart project create --name \"My Project\" --identifier MP")
	fmt.Println("  3. Add an agent (for MCP):")
	fmt.Println("     beart agent add my-agent")
}

func openAndMigrate(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}

	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("pragma %q: %w", p, err)
		}
	}

	var currentVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&currentVersion); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("read user_version: %w", err)
	}

	if currentVersion < 1 {
		migSQL := core.MigrationSQL()
		checksum := sha256.Sum256([]byte(migSQL))
		tx, err := db.Begin()
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("begin migration: %w", err)
		}
		if _, err := tx.Exec(migSQL); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return nil, fmt.Errorf("apply migration 001: %w", err)
		}
		if _, err := tx.Exec("PRAGMA user_version = 1"); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return nil, fmt.Errorf("set user_version: %w", err)
		}
		now := core.NowMS()
		if _, err := tx.Exec(
			"INSERT INTO schema_migrations (version, applied_at, checksum) VALUES (1, ?, ?)",
			now, hex.EncodeToString(checksum[:]),
		); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return nil, fmt.Errorf("record migration: %w", err)
		}
		if err := tx.Commit(); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("commit migration: %w", err)
		}
	}

	return db, nil
}

func installSystemdUnit() error {
	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		home, _ := os.UserHomeDir()
		xdgConfig = filepath.Join(home, ".config")
	}
	unitDir := filepath.Join(xdgConfig, "systemd", "user")
	if err := os.MkdirAll(unitDir, 0700); err != nil { // #nosec G703 -- path is chosen by the local operator or process config
		return err
	}

	unit := `[Unit]
Description=Beart issue tracker daemon
Documentation=https://github.com/toman92/beart

[Service]
ExecStart=%s/beartd daemon
Type=simple
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict

[Install]
WantedBy=default.target
`

	unitPath := filepath.Join(unitDir, "beart-daemon.service")

	binPath, err := os.Executable()
	if err != nil {
		binPath = "/usr/local/bin/beartd"
	}

	unitContent := fmt.Sprintf(unit, filepath.Dir(binPath))
	if err := os.WriteFile(unitPath, []byte(unitContent), 0600); err != nil { // #nosec G703 -- path is chosen by the local operator or process config
		return err
	}

	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}
