package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func handleMcp(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart mcp config [--token <bt_...>] [--format cursor|kilo]")
		os.Exit(2)
	}
	switch args[0] {
	case "config":
		handleMcpConfig(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown mcp subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleMcpConfig(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("mcp config", flag.ContinueOnError)
	token := fs.String("token", "", "agent token (bt_...); required unless BEART_AGENT_TOKEN is set")
	format := fs.String("format", "cursor", "Output format: cursor (mcpServers) or kilo (kilo.jsonc mcp key)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if *token == "" {
		*token = os.Getenv("BEART_AGENT_TOKEN")
	}
	if *token == "" {
		fmt.Fprintln(os.Stderr, "usage: beart mcp config --token <bt_...> [--format cursor|kilo]")
		fmt.Fprintln(os.Stderr, "Mint a token with: beart agent add <name>")
		os.Exit(2)
	}

	socketPath := defaultSocketPath()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.SocketPath != "" {
		socketPath = cfg.Daemon.SocketPath
	}

	cfg := buildMCPConfig(strings.ToLower(*format), resolveBeartMCPPath(), *token, socketPath)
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
	switch strings.ToLower(*format) {
	case "kilo":
		fmt.Println("Add the \"beart\" entry under the top-level \"mcp\" key in ~/.config/kilo/kilo.jsonc or project .kilo/kilo.jsonc.")
		fmt.Println("Kilo requires type \"local\", command as an array, and environment (not env).")
	default:
		fmt.Println("Add the \"beart\" entry to your MCP host config (merge into mcpServers).")
	}
	fmt.Println("Then restart or reconnect the MCP server in your host — do not wrap beart-mcp in a shell script.")
}

func buildMCPConfig(format, command, token, socketPath string) map[string]any {
	switch format {
	case "kilo":
		return map[string]any{
			"mcp": map[string]any{
				"beart": map[string]any{
					"type":    "local",
					"command": []string{command},
					"environment": map[string]string{
						"BEART_AGENT_TOKEN": token,
						"BEART_SOCKET_PATH": socketPath,
					},
					"enabled": true,
					"timeout": 10000,
				},
			},
		}
	default:
		return mcpHostConfig(command, token, socketPath)
	}
}

func mcpHostConfig(command, token, socketPath string) map[string]any {
	return map[string]any{
		"mcpServers": map[string]any{
			"beart": map[string]any{
				"command": command,
				"env": map[string]string{
					"BEART_AGENT_TOKEN": token,
					"BEART_SOCKET_PATH": socketPath,
				},
			},
		},
	}
}

func printMCPConfigHint(token string) {
	socketPath := defaultSocketPath()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.SocketPath != "" {
		socketPath = cfg.Daemon.SocketPath
	}
	fmt.Println("MCP host config (add to your agent's mcpServers):")
	out, _ := json.MarshalIndent(mcpHostConfig(resolveBeartMCPPath(), token, socketPath), "", "  ")
	fmt.Println(string(out))
	fmt.Println()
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
