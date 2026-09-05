package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/mcp"
)

func handleMcp(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart mcp config|tools [--token <bt_...>]")
		os.Exit(2)
	}
	switch args[0] {
	case "config":
		handleMcpConfig(args[1:], jsonOut)
	case "tools":
		handleMcpTools(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown mcp subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleMcpConfig(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("mcp config", flag.ContinueOnError)
	token := fs.String("token", "", "agent token (bt_...); required unless BEART_AGENT_TOKEN is set")
	format := fs.String("format", "cursor", "Output format: cursor (mcpServers) or kilo (kilo.jsonc mcp key)")
	remote := fs.String("remote", "", "connected-mode URL (tls://host:port); default BEART_REMOTE env")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *token == "" {
		*token = os.Getenv("BEART_AGENT_TOKEN")
	}
	if *token == "" {
		fmt.Fprintln(os.Stderr, "usage: beart mcp config --token <bt_...> [--remote tls://host:8443] [--format cursor|kilo]")
		fmt.Fprintln(os.Stderr, "Mint a server agent with: BEART_REMOTE=tls://… BEART_AGENT_TOKEN=<user> beart agent add cursor-cloud")
		os.Exit(2)
	}
	if *remote == "" {
		*remote = strings.TrimSpace(os.Getenv("BEART_REMOTE"))
	}

	socketPath := defaultSocketPath()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.SocketPath != "" {
		socketPath = cfg.Daemon.SocketPath
	}

	cfg := buildMCPConfig(strings.ToLower(*format), resolveBeartMCPPath(), *token, socketPath, *remote)
	if jsonOut {
		printJSON(cfg)
		return
	}

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
	fmt.Println()
	if *remote != "" {
		fmt.Println("SECURITY: This config targets beart-server (connected mode). Use a dedicated agent token only.")
		fmt.Println("Never put your personal user token (or bootstrap-user.token) in cloud MCP / CI env.")
	}
	switch strings.ToLower(*format) {
	case "kilo":
		fmt.Println("Add the \"beart\" entry under the top-level \"mcp\" key in ~/.config/kilo/kilo.jsonc or project .kilo/kilo.jsonc.")
		fmt.Println("Kilo requires type \"local\", command as an array, and environment (not env).")
	default:
		fmt.Println("Add the \"beart\" entry to your MCP host config (merge into mcpServers).")
	}
	fmt.Println("Then restart or reconnect the MCP server in your host — do not wrap beart-mcp in a shell script.")
}

func handleMcpTools(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("mcp tools", flag.ContinueOnError)
	token := fs.String("token", "", "agent token (bt_...); required unless BEART_AGENT_TOKEN is set")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *token == "" {
		*token = os.Getenv("BEART_AGENT_TOKEN")
	}
	if *token == "" {
		fmt.Fprintln(os.Stderr, "usage: beart mcp tools --token <bt_...>")
		os.Exit(2)
	}

	socketPath := defaultSocketPath()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.SocketPath != "" {
		socketPath = cfg.Daemon.SocketPath
	}

	cl, err := client.NewClient(socketPath, *token)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cl.Call(ctx, "session.ping", nil, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: token auth failed: %v\n", err)
		os.Exit(1)
	}

	actor := cl.Actor()
	access := mcp.ToolAccessForActor(actor.Capabilities)
	callable := 0
	for _, a := range access {
		if a.Callable {
			callable++
		}
	}

	if jsonOut {
		printJSON(map[string]any{
			"registered": len(access),
			"callable":   callable,
			"actor":      actor.Name,
			"tools":      access,
		})
		return
	}

	fmt.Printf("MCP tools for agent %q: %d registered, %d callable with current capabilities\n",
		actor.Name, len(access), callable)
	for _, a := range access {
		mark := "ok"
		if !a.Callable {
			mark = "denied"
		}
		fmt.Printf("  %-22s %s\n", a.Name, mark)
	}
	fmt.Println()
	fmt.Println("tools/list always returns all registered tools; tools/call enforces capabilities.")
	fmt.Println("After upgrading beart-mcp, rename the MCP server in mcp.json to force hosts to refresh tools/list.")
}

func buildMCPConfig(format, command, token, socketPath, remote string) map[string]any {
	env := mcpEnv(token, socketPath, remote)
	switch format {
	case "kilo":
		return map[string]any{
			"mcp": map[string]any{
				"beart": map[string]any{
					"type":        "local",
					"command":     []string{command},
					"environment": env,
					"enabled":     true,
					"timeout":     10000,
				},
			},
		}
	default:
		return mcpHostConfig(command, token, socketPath, remote)
	}
}

func mcpEnv(token, socketPath, remote string) map[string]string {
	env := map[string]string{
		"BEART_AGENT_TOKEN": token,
	}
	if remote != "" {
		env["BEART_REMOTE"] = remote
		return env
	}
	env["BEART_SOCKET_PATH"] = socketPath
	return env
}

func mcpHostConfig(command, token, socketPath, remote string) map[string]any {
	return map[string]any{
		"mcpServers": map[string]any{
			"beart": map[string]any{
				"command": command,
				"env":     mcpEnv(token, socketPath, remote),
			},
		},
	}
}

func printMCPConfigHint(token string) {
	socketPath := defaultSocketPath()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.SocketPath != "" {
		socketPath = cfg.Daemon.SocketPath
	}
	remote := strings.TrimSpace(os.Getenv("BEART_REMOTE"))
	fmt.Println("MCP host config (add to your agent's mcpServers):")
	out, _ := json.MarshalIndent(mcpHostConfig(resolveBeartMCPPath(), token, socketPath, remote), "", "  ")
	fmt.Println(string(out))
	fmt.Println()
	if remote != "" {
		fmt.Println("SECURITY: dedicated agent token only — never put personal/bootstrap user tokens in cloud MCP env.")
		fmt.Println("See docs/self-host.md and docs/connect-remote.md")
	}
	fmt.Println("For Kilo Code: beart mcp config --token <token> --format kilo")
	fmt.Println("Run `beart doctor --token <token>` to verify before connecting an agent.")
}

func resolveBeartMCPPath() string {
	if p, err := exec.LookPath("beart-mcp"); err == nil {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "beart-mcp")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "beart-mcp"
}
