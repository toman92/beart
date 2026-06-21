# Beart Deployment

Beart is a local-native issue tracker with a daemon (beartd), CLI (beart),
MCP server (beart-mcp), and TUI.

## Prerequisites

- Linux with **systemd** (user-level service management)
- Go 1.22+ (only if building from source)

## Quick Install

```bash
curl -sL https://raw.githubusercontent.com/toman92/beart/main/deploy/install.sh | bash
```

Or download and inspect first:

```bash
curl -sLO https://raw.githubusercontent.com/toman92/beart/main/deploy/install.sh
chmod +x install.sh
./install.sh
```

The install script:
1. Detects your architecture (amd64/arm64)
2. Downloads the latest release binaries from GitHub
3. Places them in `~/.local/bin/`
4. Installs the systemd unit + socket to `~/.config/systemd/user/`
5. Runs `beart init --systemd` if not yet initialized

## Manual Install (build from source)

```bash
git clone https://github.com/toman92/beart.git
cd beart

go build -o bin/ ./cmd/beart
go build -o bin/ ./cmd/beartd
go build -o bin/ ./cmd/beart-mcp

mkdir -p ~/.local/bin
cp bin/* ~/.local/bin/
chmod 0700 ~/.local/bin/beart ~/.local/bin/beartd ~/.local/bin/beart-mcp

mkdir -p ~/.config/systemd/user
mkdir -p ~/.config/systemd/user
cp deploy/systemd/beart-daemon.service ~/.config/systemd/user/
cp deploy/systemd/beart-daemon.socket ~/.config/systemd/user/

beart init --systemd
systemctl --user daemon-reload
systemctl --user enable --now beart-daemon.socket
systemctl --user start beart-daemon
```

## Configuration

Config file: `~/.config/local-tracker/config.toml` (0600)

### Sections

| Section   | Description                            |
|-----------|----------------------------------------|
| `[daemon]` | Socket path, data dir, timeouts        |
| `[limits]` | Frame/body/title size limits           |
| `[rate_limit]` | Per-actor write rate limiting      |
| `[backup]` | Automatic backup schedule & retention   |
| `[logging]` | Log level (debug/info/warn/error) & format (json/logfmt) |
| `[policy]` | Auto-complete/reopen parent behavior   |
| `[security]` | HMAC key file, tamper response       |

View the active config (secrets redacted):

```bash
beart config show
```

Validate config:

```bash
beart config validate
```

## Starting & Stopping the Daemon

```bash
# Enable socket activation (starts daemon on first connection)
systemctl --user enable --now beart-daemon.socket

# Or manage the daemon directly
systemctl --user start beart-daemon
systemctl --user stop beart-daemon
systemctl --user restart beart-daemon
systemctl --user status beart-daemon
```

## Creating Agent Tokens

```bash
# Create an agent with default capabilities
beart agent add my-agent

# Create an agent with custom capabilities
beart agent add my-agent --caps '{"allow":["issue.*"],"deny":["issue.delete"]}'

# List agents
beart agent list

# Revoke an agent
beart agent revoke <agent-id>
```

## Updating

1. Replace the binary:

```bash
# If built from source:
cd beart && git pull
go build -o ~/.local/bin/ ./cmd/beart ./cmd/beartd ./cmd/beart-mcp

# Or download the latest release:
curl -sL -o ~/.local/bin/beart-tui "https://github.com/toman92/beart/releases/latest/download/beart-tui-linux-amd64"
chmod 0700 ~/.local/bin/beart-tui
# (repeat for beartd and beart-mcp)
```

2. Restart the daemon:

```bash
systemctl --user restart beart-daemon
```

Migrations run automatically on restart.

## Backups

Automatic backups run on schedule (default weekly Sunday 03:00) and on startup.

Manual backup:

```bash
beart backup
```

Restore from backup:

```bash
beart restore ~/.local/share/local-tracker/backups/data-<date>.db
```

Backups are stored in `~/.local/share/local-tracker/backups/` (0600).

## Troubleshooting

### Check daemon logs

```bash
journalctl --user -u beart-daemon
journalctl --user -u beart-daemon -f          # follow live
journalctl --user -u beart-daemon --since "5m ago"
```

### Verify audit chain integrity

```bash
beart audit verify
```

Exit codes: 0 = clean, 1 = broken (daemon is read-only), 2 = error.

### Check daemon status

```bash
beart status
```

Returns version, uptime, connection count, DB size, last backup, chain status.

### Validate config

```bash
beart config validate
```

### Daemon won't start

1. Check logs: `journalctl --user -u beart-daemon --no-pager -n 50`
2. Validate config: `beart config validate`
3. If migration failed: restore from backup
4. If audit chain broken: run `beart audit verify` to find the break
