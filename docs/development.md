# Development

How to build and work on Beart from source. Day-to-day product use: [install.md](install.md) and [usage.md](usage.md). Contribution process: [../CONTRIBUTING.md](../CONTRIBUTING.md).

## Layout

| Path | Role |
|------|------|
| `cmd/beartd` | Local daemon |
| `cmd/beart` | CLI |
| `cmd/beart-mcp` | MCP server |
| `cmd/beart-server` | Shared-server TLS binary |
| `internal/` | Shared Go packages (core, ipc, daemon, …) |
| `tui/` | Rust terminal UI (`beart-tui`) |
| `deploy/` | Install scripts, systemd units, Compose |
| `docs/` | Public documentation |
| `docs/internal/` | Local-only planning (gitignored; not published) |

## Prerequisites

- Go (see `go.mod`)
- Rust stable (for the TUI)
- Linux (primary target)

## Build

```bash
go build ./cmd/beartd ./cmd/beart ./cmd/beart-mcp ./cmd/beart-server
cargo build --release
```

Convenient upgrade path (installs into `~/.local/bin`, restarts MCP carefully):

```bash
./deploy/upgrade.sh --tui --restart-mcp
```

Do not commit `bin/` build artifacts.

## Test

```bash
go test ./... -count=1 -timeout 120s
cargo test
```

Hosted CI and footprint checks: [testing.md](testing.md). Automation command cheat sheet: [AGENTS.md](../AGENTS.md).

## Local daemon

```bash
go run ./cmd/beartd/ daemon
# or after install:
systemctl --user restart beart-daemon
beart doctor
```

## Design docs

| Topic | Doc |
|-------|-----|
| Process topology | [architecture.md](architecture.md) |
| Wire protocol | [protocol.md](protocol.md) |
| SQLite schema | [schema.md](schema.md) |
| Security | [security.md](security.md) |
| MCP | [mcp.md](mcp.md) |
| Ops / backups | [ops.md](ops.md) |

## Shared server

Product guides: [self-host.md](self-host.md), [connect-remote.md](connect-remote.md), [migrate.md](migrate.md).
