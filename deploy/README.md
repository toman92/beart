# Beart Deployment

Beart is a local-native issue tracker with a daemon (beartd), CLI (beart),
MCP server (beart-mcp), and TUI.

## Prerequisites

- Linux with **systemd** (user-level service management)
- Go 1.22+ (only if building from source)

## Quick Install (personal mode)

```bash
curl -sL https://raw.githubusercontent.com/toman92/beart/main/deploy/install.sh | bash
```

**Connected mode (`beart-server`):** start with **[docs/self-host.md](../docs/self-host.md)** (secure VPS/Docker for humans + cloud agents). Operator notes: [SERVER.md](SERVER.md).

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
4. Installs the systemd unit to `~/.config/systemd/user/`
5. Runs `beart init --systemd` if not yet initialized
6. Starts `beart-daemon` (disables legacy socket activation if present)

## Manual Install (build from source)

```bash
git clone https://github.com/toman92/beart.git
cd beart

# Recommended: build, install, start daemon, run doctor
./deploy/upgrade.sh --tui --restart-mcp

# First-time only (creates config, database, systemd unit)
beart init --systemd
systemctl --user enable --now beart-daemon
```

Low-level manual steps (avoid `cp` over running `beart-mcp` — use `./deploy/upgrade.sh` instead):

```bash
go build -o bin/ ./cmd/beart ./cmd/beartd ./cmd/beart-mcp
mkdir -p ~/.config/systemd/user
cp deploy/systemd/beart-daemon.service ~/.config/systemd/user/
beart upgrade --bin-dir ./bin --restart-mcp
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
# Enable and start (daemon creates the socket on startup)
systemctl --user enable --now beart-daemon

systemctl --user stop beart-daemon
systemctl --user restart beart-daemon
systemctl --user status beart-daemon
```

If you previously used `beart-daemon.socket`, disable it after upgrading:

```bash
systemctl --user disable --now beart-daemon.socket
systemctl --user enable --now beart-daemon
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

**Do not** `cp` over `~/.local/bin/beart-mcp` while MCP hosts are running — Linux returns
`Text file busy`. Use the upgrade script or `beart upgrade` instead (unlink-and-replace).

### From a git checkout (recommended for development)

```bash
cd beart
./deploy/upgrade.sh --tui --restart-mcp
```

This builds, stops the daemon, installs all binaries safely, optionally restarts
`beart-mcp`, starts the daemon, and runs `beart doctor`.

Options: `--skip-build`, `--no-daemon`, `--tui`, `--restart-mcp`.

### After `beart upgrade` is available in your installed CLI

```bash
cd beart
go build -o bin/ ./cmd/beart ./cmd/beartd ./cmd/beart-mcp
cargo build --release && cp target/release/beart-tui bin/
beart upgrade --bin-dir ./bin --tui --restart-mcp
```

### From GitHub releases

```bash
curl -sL ... | bash   # deploy/install.sh — uses the same safe install path
```

Or re-run `./install.sh` after pulling a new release tag.

### After any upgrade

```bash
beart doctor
```

Toggle Beart MCP off/on in your IDE if `--restart-mcp` was not used and doctor shows
running `beart-mcp` processes on an old build.

### Full reinstall (keep data)

```bash
systemctl --user stop beart-daemon
./deploy/upgrade.sh --tui --restart-mcp
```

Config and database are preserved. Use `beart init --force` only for a true wipe.

Migrations run automatically on daemon restart.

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
