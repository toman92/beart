# Beart

A local-native issue tracker for Linux. Plan and track issues across projects — built for developers and AI agents alike.

> **Beart** (pronounced *byart*) is an Irish word meaning *plan*, *measure*, *action*, or *step* — a fitting name for a tool about planning and tracking work. Pronounced like "Bart" with a subtle *y* sound after the *b*.

Beart is a lightweight, secure, offline-first issue tracker that runs on your machine by default — **no mandatory cloud, no account, no telemetry**. Optional self-hosted **connected mode** (`beart-server`) adds multi-device and cloud-agent access over TLS. It's designed to be heavily used by AI agents via a robust [MCP](https://modelcontextprotocol.io) implementation, while remaining a fast, keyboard-driven tool for humans.

```
┌───────────────┬─────────────────────────────────────┬──────────────────────┐
│ Sidebar       │ Issue List                           │ Detail               │
│               │                                      │                      │
│ ▾ Projects    │ ENG-104  ▶ high  Fix login bug   @db │ Fix login bug        │
│   • ENG (12)  │ ENG-105  ○ med   Add search      —  │ state: in_progress   │
│   • INFRA (3) │ ENG-107  ⏸ low   Refactor X     @me │ priority: high       │
│ ▾ Iterations  │ ENG-110  ✓ done  Doc deploy        │ assignee: @db        │
│   • Sprint 14 │                                      │ due: 2026-07-01      │
│ ▾ Labels      │                                      │ labels: bug, auth    │
│   • bug       │                                      │ ── description ──    │
│   • auth      │                                      │ # Fix login bug      │
│               │                                      │ The session expires… │
├───────────────┴─────────────────────────────────────┴──────────────────────┤
│ All 15 · ENG · backlog+todo+in_progress  [n]ew [s]tate [/]search [:]palette  │
└────────────────────────────────────────────────────────────────────────────┘
```

## Why Beart?

- **Local-first**: Personal mode keeps all data in a single SQLite file under `~/.local/share/` — offline, no network required. Your data is yours. Multi-device / cloud agents use optional self-hosted [`beart-server`](docs/cloud/README.md) (not SaaS-by-default).
- **Agent-native**: Built from the ground up for AI agent use via MCP. Per-agent authentication, capability-based authorization, full audit trail with attribution. Agents can create issues, manage state, add dependencies, comment, and search — all with fine-grained, recoverable error responses.
- **Lightweight**: Pure-Go daemon (~12 MB static binary), zero runtime dependencies, < 30 MB RAM idle. Rust TUI with no GUI toolkit.
- **Secure**: Per-agent API tokens, capability policies (agents can't delete projects or rewrite audit history), cryptographically audited activity log (HMAC-SHA256 tamper-evident chain), systemd sandboxing, file permissions locked down.
- **Cross-project**: Track issues across multiple projects with cross-project dependencies (ENG-104 blocks INFRA-7), a DAG dependency model with automatic cycle detection, and per-project iterations.
- **Auditable**: Every mutation — by human or agent — is recorded in a global, tamper-evident HMAC chain with full attribution. `beart audit verify` walks the chain and reports any tampering.

## Quick start

### Install

```bash
# Quick install (downloads binaries + sets up systemd)
curl -sL https://raw.githubusercontent.com/toman92/beart/main/deploy/install.sh | bash
```

Or build from source:

```bash
git clone https://github.com/toman92/beart.git
cd beart

# Build and install (recommended — handles running beart-mcp safely)
./deploy/upgrade.sh --tui --restart-mcp

# First-time only: initialize config, database, and systemd unit
beart init --systemd
systemctl --user enable --now beart-daemon
```

See [deploy/README.md](deploy/README.md) for manual steps and upgrade options.

### Use

```bash
# Check the daemon is running
beart status

# Create a project
beart project create --name "My App" --identifier APP

# Create an issue
beart issue create --project <project-id> --title "Fix the login bug" --priority high

# List issues
beart issue list

# Search
beart search "login bug"

# Open the TUI
beart-tui
```

### Connect an AI agent

```bash
# Create an agent token (printed once — save it!)
beart agent add my-devbot
# Output: Token: bt_xxxxxxxxxxxxxxxxxxxxx

# Add to your MCP host config (e.g. Claude Desktop):
```

```json
{
  "mcpServers": {
    "beart": {
      "command": "beart-mcp",
      "env": {
        "BEART_AGENT_TOKEN": "bt_xxxxxxxxxxxxxxxxxxxxx",
        "BEART_SOCKET_PATH": "/run/user/1000/local-tracker/core.sock"
      }
    }
  }
}
```

Your agent can now create issues, manage state, add dependencies, comment, and search — all audited and capability-limited.

### Multi-device / cloud agents (optional)

Self-host one `beart-server` so laptops and Cursor cloud agents share the same projects:

→ **[Secure self-host guide](docs/self-host.md)** (Docker Compose + TLS + tokens)

## Components

| Component | Description | Binary |
|-----------|-------------|--------|
| **Daemon** (`beartd`) | The core: SQLite storage, state machine, audit chain, writer goroutine, IPC server. Runs as a systemd user service. | `beartd` |
| **Server** (`beart-server`) | Optional connected mode: TLS sole-writer with SQLite-per-tenant for multi-device and cloud agents. Same JSON-RPC as local. | `beart-server` |
| **CLI** (`beart`) | Full command-line interface for all operations: init, status, backups, agent management, CRUD for issues/projects/labels/iterations, search, audit verification. | `beart` |
| **TUI** (`beart-tui`) | Terminal UI: 3-pane layout, command palette, 9 views, live updates, keyboard-driven. | `beart-tui` |
| **MCP Server** (`beart-mcp`) | Stdio MCP server exposing ~20 tools + resources for AI agents. Spawned per-session by the MCP host. | `beart-mcp` |

## Features

### Issue management
- Hierarchical sub-tasks (parent-child nesting, up to 10 levels)
- 5 states: `backlog` → `todo` → `in_progress` → `review` → `done` (free transitions, reopenable)
- Priorities: `urgent`, `high`, `medium`, `low`, `none`
- Assignees, due dates, labels with colors
- Markdown descriptions and comments
- Full-text search (FTS5) across issue titles, descriptions, and keys

### Dependencies (DAG)
- Blocker relationships: "issue A blocks issue B"
- Cross-project dependencies (ENG-104 can block INFRA-7)
- Automatic cycle detection with depth cap (prevents infinite loops)
- Blocker enforcement: can't start an issue until its blockers are done

### Parent-child rollups
- Auto-complete parent when all children are done (configurable: `review`, `done`, or `off`)
- Auto-reopen parent when a child is reopened
- Cascade: starting a parent moves backlog children to `in_progress`
- Same-project enforcement (sub-tasks must be in the same project as their parent)

### Iterations
- Time-bounded work cycles (start/end dates)
- Status derived automatically: `active`, `upcoming`, `completed`
- Issues default to their parent's iteration
- One iteration per issue in v1

### Security & audit
- **Per-agent tokens**: Each agent gets its own API token + capability set
- **Capability policies**: Agents can create/update but can't delete projects, rewrite audit history, or manage other agents
- **HMAC-SHA256 audit chain**: Every mutation (by human or agent) is cryptographically chained — tamper-evident against DB-row edits
- **Soft delete**: Issues and projects are archived, not destroyed — the audit chain stays intact
- **Systemd sandboxing**: NoNewPrivileges, restricted address families, read-only filesystem, dropped capabilities, W^X memory

### Multi-agent robustness
- **Optimistic concurrency**: `expected_version` prevents lost updates when agents edit concurrently
- **Idempotency keys**: Retry-safe operations — a retried create with the same key returns the original result, no duplicates
- **Live notifications**: Subscribed clients (the TUI) see agent changes in real-time
- **Rate limiting**: Configurable per-actor write rate limit

### Operations
- **Automatic backups**: Online SQLite backups (weekly + on startup), integrity-checked, 8 retained by default; optional encrypted `[offsite]` push via restic/rclone
- **Structured logging**: journald with queryable fields, secrets redacted
- **Forward-only migrations**: Schema evolves safely, composes across version jumps
- **Health monitoring**: `beart status` / `beart doctor` report version, uptime, connections, DB size, chain status, last backup; connected-mode TLS checks when `BEART_REMOTE` is set

### Connected mode (optional)
- Self-host **`beart-server`** on a durable host (VPS/NAS) — TLS 1.3, agent tokens, SQLite-per-tenant
- Second laptop and Cursor cloud agents dial the **same** server (`BEART_REMOTE=tls://…`); cloud MCP uses a **dedicated agent token** (never a human/user token)
- Step-by-step secure setup: **[docs/self-host.md](docs/self-host.md)** · promote personal data: [docs/cloud/08-migration.md](docs/cloud/08-migration.md)

## Architecture

**Personal mode** (default):

```
┌──────────────┐     UDS (0600)     ┌──────────────────┐
│ beart-tui     │◄──────────────────►│                  │
│   (Rust)     │   JSON-RPC 2.0     │   beartd daemon  │
├──────────────┤   length-prefixed  │   (Go)          │
│   beart CLI  │◄──────────────────►│                  │
│   (Go)       │                    │  - SQLite (WAL)  │
├──────────────┤                    │  - Writer goroutine│
│  beart-mcp   │◄──────────────────►│  - Audit chain   │
│  (Go, stdio) │   auth + caps      │  - IPC server    │
└──────────────┘                    └──────────────────┘
```

All personal clients connect over a Unix Domain Socket using JSON-RPC 2.0 with 4-byte length-prefixed framing. Every connection authenticates first (`session.hello` with a token); capabilities are enforced by the daemon.

**Connected mode** (optional): the same clients set `BEART_REMOTE=tls://host:8443` and talk to self-hosted `beart-server` (sole writer, SQLite-per-tenant). Guide: [docs/self-host.md](docs/self-host.md).

## Documentation

| Document | Audience | Content |
|----------|----------|---------|
| **[docs/self-host.md](docs/self-host.md)** | Operators | Secure self-host: Docker/VPS, TLS, humans + cloud agents on one server |
| **[docs/usage.md](docs/usage.md)** | Users | Full usage guide: CLI commands, TUI keybindings, agent setup, workflows |
| **[deploy/README.md](deploy/README.md)** | Operators | Personal install, systemd, config, backups, troubleshooting |
| **[docs/](docs/)** | Developers | Architecture, schema, protocol, security, testing, roadmap |
| **[AGENTS.md](AGENTS.md)** | AI agents | Build, test, lint commands |

## Building

```bash
# Prerequisites: Go 1.22+, Rust (stable), Linux

# Go binaries
go build ./cmd/beartd ./cmd/beart ./cmd/beart-mcp ./cmd/beart-server

# TUI
cargo build --release

# Tests
go test ./...
cargo test

# Benchmarks
go test -bench . ./internal/core/
```

## Tech stack

- **Daemon + CLI + MCP**: Go 1.22, `modernc.org/sqlite` (pure Go, no cgo), `pelletier/go-toml/v2`
- **TUI**: Rust, `ratatui` + `crossterm`
- **Storage**: SQLite (WAL mode, single file)
- **IPC**: Unix Domain Sockets, JSON-RPC 2.0
- **Transport**: Unix domain socket at `$XDG_RUNTIME_DIR/local-tracker/core.sock`

## Roadmap

See [docs/roadmap.md](docs/roadmap.md) for the full roadmap. Highlights:

- **Connected mode polish** — OIDC humans (BRT-108), optional hosted ops (BRT-78)
- **GTK4 GUI** — native GNOME 50 board/timeline views, reusing the shared client crate
- **Ed25519 signed audit** — exportable, third-party-verifiable audit logs
- **macOS + Windows ports** — via the platform interface seam
- **Estimates, time tracking, custom workflows, multi-assignee**
- **Distro packaging** (Arch AUR, Fedora COPR, Debian)

## License

MIT
