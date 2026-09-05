# Deploy (operators)

End-user install: **[docs/install.md](../docs/install.md)**.  
Shared server: **[docs/self-host.md](../docs/self-host.md)** · Pi: **[docs/self-host-raspberry-pi.md](../docs/self-host-raspberry-pi.md)** · New machine: **[docs/connect-remote.md](../docs/connect-remote.md)**.  
`beart-server` notes: **[SERVER.md](SERVER.md)**.

This file covers upgrade, config, daemon control, and troubleshooting for a **personal** `beartd` install.

## Prerequisites

- Linux with systemd (user services)
- Go (see [`go.mod`](../go.mod)) only if building from source; Rust for the TUI

## Upgrade

Do **not** `cp` over `~/.local/bin/beart-mcp` while MCP hosts are running (`Text file busy`). Use unlink-and-replace via the scripts below.

### From a git checkout

```bash
cd beart
./deploy/upgrade.sh --tui --restart-mcp
```

Options: `--skip-build`, `--no-daemon`, `--tui`, `--restart-mcp`.

### With `beart upgrade`

```bash
go build -o bin/ ./cmd/beart ./cmd/beartd ./cmd/beart-mcp
cargo build --release && cp target/release/beart-tui bin/
beart upgrade --bin-dir ./bin --tui --restart-mcp
```

### From GitHub releases

Re-run [install.sh](install.sh) (same safe install path as first install).

After any upgrade: `beart doctor`. Toggle Beart MCP in the IDE if doctor shows an old `beart-mcp`.

### Full reinstall (keep data)

```bash
systemctl --user stop beart-daemon
./deploy/upgrade.sh --tui --restart-mcp
```

Use `beart init --force` only for a true wipe. Migrations run on daemon restart.

## Configuration

Config: `~/.config/local-tracker/config.toml` (0600). The `local-tracker` dirname is historical; the product name is Beart. Template: [config.toml.example](config.toml.example).

```bash
beart config show
beart config validate
```

| Section | Description |
|---------|-------------|
| `[daemon]` | Socket path, data dir, timeouts |
| `[limits]` | Frame/body/title size limits |
| `[rate_limit]` | Per-actor write rate limiting |
| `[backup]` | Schedule and retention |
| `[logging]` | Level and format |
| `[policy]` | Parent auto-complete / reopen |
| `[security]` | HMAC key file, tamper response |

## Daemon control

```bash
systemctl --user enable --now beart-daemon
systemctl --user stop beart-daemon
systemctl --user restart beart-daemon
systemctl --user status beart-daemon
```

If you still have legacy socket activation:

```bash
systemctl --user disable --now beart-daemon.socket
systemctl --user enable --now beart-daemon
```

## Agents (personal mode)

```bash
beart agent add my-agent
beart agent add my-agent --caps '{"allow":["issue.*"],"deny":["issue.delete"]}'
beart agent list
beart agent revoke <agent-id>
```

For a shared server, mint tokens against `BEART_REMOTE` — see [docs/connect-remote.md](../docs/connect-remote.md).

## Backups

Automatic on schedule (default weekly) and on startup.

```bash
beart backup
beart restore ~/.local/share/local-tracker/backups/data-<date>.db
```

Backups live under `~/.local/share/local-tracker/backups/` (0600). Offsite notes: [docs/ops.md](../docs/ops.md).

## Troubleshooting

```bash
journalctl --user -u beart-daemon -f
journalctl --user -u beart-daemon --since "5m ago"
beart status
beart audit verify   # 0=clean, 1=broken (read-only), 2=error
beart config validate
```

Daemon won't start: check logs → `beart config validate` → restore backup if migration failed → `beart audit verify` if the chain is broken.
