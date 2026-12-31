# Beart

A local-first issue tracker for Linux. Plan and track work across projects — for people and AI agents.

> **Beart** (pronounced *byart*) is an Irish word for *plan*, *measure*, *action*, or *step*. Sounds like “Bart” with a light *y* after the *b*.
>
> The icon is a minimalist three-stone cairn—a quiet nod to Beart’s Irish roots and to stacked stones traditionally used to mark trails and steps, kept calm and free of clichés.

No cloud account required. No telemetry. Data stays on your machine by default. You can optionally run one shared server so several devices and AI agents use the same projects.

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

## Who it’s for

- Solo developers and small setups who want issues on their own Linux machine
- People who also use AI coding agents (Cursor, Claude, etc.) and want those agents to track work with clear attribution
- Anyone who may later share one self-hosted server across a home lab or VPS — without a SaaS account

## What you get

- Issues across multiple projects, with blockers and sub-tasks
- A CLI and a keyboard-driven terminal UI
- AI agents via [MCP](https://modelcontextprotocol.io) (Model Context Protocol — how an editor talks to Beart tools), with per-agent tokens and an audit trail
- Offline by default, or one shared `beart-server` for multiple devices

## Why use it

| | |
|--|--|
| **Yours** | Personal mode stores data under `~/.local/share/`. Offline by default. |
| **Agent-ready** | MCP tools with tokens, permissions, and attribution built in. |
| **Small** | Pure-Go daemon (~12 MB binary; personal idle RSS target under 30 MB). Rust terminal UI — no heavy desktop stack. |
| **Auditable** | Changes are recorded in a checkable history (`beart audit verify`). |
| **Optional sharing** | Self-host `beart-server` for multi-device and remote agents. Not a cloud product by default. |

## Quick start (one machine)

Full install options: [docs/install.md](docs/install.md).

```bash
# Prefer: download, inspect, then run
curl -sLO https://raw.githubusercontent.com/toman92/beart/master/deploy/install.sh
chmod +x install.sh && ./install.sh
```

```bash
beart status
beart project create --name "My App" --identifier APP
beart issue create --project <project-id> --title "Fix the login bug" --priority high
beart issue list
beart-tui
```

Connect an agent (token printed once — save it):

```bash
beart agent add my-devbot
beart mcp config --token YOUR_TOKEN
```

Paste the printed JSON into your MCP host (Cursor, Claude Desktop, etc.). On one machine the config uses a local socket path. To join a **shared server** instead, see [docs/connect-remote.md](docs/connect-remote.md).

## Pick a path

| I want to… | Doc |
|------------|-----|
| Install on one Linux machine | [docs/install.md](docs/install.md) |
| Day-to-day CLI / terminal UI / agents | [docs/usage.md](docs/usage.md) |
| Run a shared server (VPS / Docker) | [docs/self-host.md](docs/self-host.md) |
| Run a shared server on a Raspberry Pi | [docs/self-host-raspberry-pi.md](docs/self-host-raspberry-pi.md) |
| Connect a **new** laptop to an existing server | [docs/connect-remote.md](docs/connect-remote.md) |
| Move personal data onto a server | [docs/migrate.md](docs/migrate.md) |
| Contribute / build from source | [CONTRIBUTING.md](CONTRIBUTING.md) · [docs/development.md](docs/development.md) |
| Use Beart from an AI agent (MCP or CLI) | [skills/beart/SKILL.md](skills/beart/SKILL.md) |
| Full docs map | [docs/README.md](docs/README.md) |

## Components

| Binary | Role |
|--------|------|
| `beartd` | Local background service (data + audit on this machine) |
| `beart-server` | Optional shared server (encrypted connection) |
| `beart` | CLI |
| `beart-tui` | Terminal UI |
| `beart-mcp` | Bridge for AI agents |

## Building

```bash
# Go (see go.mod) + Rust (stable), Linux
go build ./cmd/beartd ./cmd/beart ./cmd/beart-mcp ./cmd/beart-server
cargo build --release
go test ./...
cargo test
```

See [docs/development.md](docs/development.md).

## Security

Report vulnerabilities privately — see [SECURITY.md](SECURITY.md).

## License

[GPL-3.0-only](LICENSE)
