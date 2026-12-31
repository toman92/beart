# Install Beart (one machine)

Canonical guide for installing the CLI and local daemon on a Linux PC. Data stays on this machine. For a shared house/cloud server, see [self-host.md](self-host.md) or [self-host-raspberry-pi.md](self-host-raspberry-pi.md). To join a server that already exists, see [connect-remote.md](connect-remote.md).

Upgrades, systemd details, and operator troubleshooting: [deploy/README.md](../deploy/README.md).

## Requirements

- Linux with systemd (user services)
- For source builds: Go (version in [`go.mod`](../go.mod)) and Rust (stable)

## Option A — install script

Download, inspect, then run (preferred):

```bash
curl -sLO https://raw.githubusercontent.com/toman92/beart/master/deploy/install.sh
chmod +x install.sh
./install.sh
```

One-liner (pipe to bash) is convenient but skips inspection — use only if you trust the URL and TLS path.

The script downloads the release binaries for your architecture (`beart`, `beartd`, `beart-mcp`, and `beart-tui`) into `~/.local/bin/`, verifies them against the release's `SHA256SUMS`, runs `beart init --systemd` if needed, and starts `beart-daemon`.

Options:

- `./install.sh v0.1.0` — pin a release tag (default: `latest`).
- `./install.sh --no-tui` — skip `beart-tui`. The TUI is installed by default.

Checksums only prove the download matches the release. Release assets are not signed yet (see [ops.md](ops.md#6-versioning-distribution--updates-d-26)).

## Option B — build from source

```bash
git clone https://github.com/toman92/beart.git
cd beart

# Builds beart, beartd, beart-mcp. Pass --tui to also build beart-tui
# (install.sh installs it by default; upgrade.sh only with --tui).
./deploy/upgrade.sh --tui --restart-mcp

# First time only
beart init --systemd
systemctl --user enable --now beart-daemon
```

Do **not** `cp` over `~/.local/bin/beart-mcp` while MCP hosts are running (`Text file busy`). Prefer `./deploy/upgrade.sh` or `beart upgrade`.

## Check

```bash
beart doctor
beart status
```

## Config and data (defaults)

On-disk paths still use the historical directory name **`local-tracker`** (product name is Beart). Binaries are `beartd` / `beart` / `beart-mcp` / `beart-tui` / `beart-server`.

| What | Where |
|------|--------|
| Config | `~/.config/local-tracker/config.toml` (mode `0600`) |
| Data | `~/.local/share/local-tracker/` (see `beart config show`) |
| Socket | `$XDG_RUNTIME_DIR/local-tracker/core.sock` |

## Next steps

- Day-to-day use: [usage.md](usage.md)
- Add an AI agent: `beart agent add …` then `beart mcp config --token YOUR_TOKEN`
- Share with other devices: [self-host.md](self-host.md) or [migrate.md](migrate.md)
