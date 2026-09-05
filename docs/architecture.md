# Architecture

Developer reference for how Beart processes fit together. Day-to-day install and use: [install.md](install.md), [usage.md](usage.md).

## 1. Process topology

Beart is a **three-process** local application on Linux, coordinated over a local Unix
socket (often abbreviated UDS):

```
                ┌─────────────────────────────┐
                │   beartd (Go daemon)         │
                │   systemd user unit          │
                │   - binds UDS on startup     │
                │   - owns SQLite (WAL)         │
                │   - enforces all invariants   │
                │   - writer goroutine +       │
                │     read pool                │
                │   - HMAC audit chain         │
                └──────────────┬───────────────┘
                               │ UDS (0600)
                               │ JSON-RPC 2.0
              ┌────────────────┼────────────────┐
              │                │                │
        ┌─────┴─────┐    ┌─────┴──────┐   ┌──────┴──────┐
        │ beart TUI │    │ beart CLI  │   │ beart-mcp   │
        │ (Rust,    │    │ (Go, thin │   │ (Go, stdio, │
        │  ratatui) │    │  client)  │   │  spawned by │
        │           │    │           │   │  MCP host)  │
        └───────────┘    └───────────┘   └─────────────┘
```

- **Daemon** (`beartd`): long-lived systemd **user service** (`beart-daemon.service`).
  Supervised/auto-restarted. Binds the UDS path on startup, owns SQLite + all invariants
  + the HMAC audit chain. Generic — no MCP-spec coupling.
- **TUI** (`beart-tui`, Rust): thin UDS client; subscribes on connect for live updates.
- **CLI** (`beart`, Go): thin UDS client using the user token.
- **MCP server** (`beart-mcp`): small **stdio** process the MCP host spawns per session;
  reads `BEART_AGENT_TOKEN` + `BEART_SOCKET_PATH` from env, dials the fixed UDS path,
  authenticates via `session.hello`.

### Discovery & activation

- Socket path: `$XDG_RUNTIME_DIR/local-tracker/core.sock`
  (fallback `/run/user/$UID/local-tracker/core.sock`).
- Start the daemon with `systemctl --user enable --now beart-daemon`; `beartd` creates
  the socket under `RuntimeDirectory=local-tracker`. Clients dial the path — if the
  daemon is down, connection fails until the service is started.
- Roadmap: a client-spawn fallback for non-systemd environments.

### Why a daemon (and not an embedded core)

Single source of truth for invariants + the audit chain + sequence allocation; one
serialized writer (D-05); clean separation of UI/MCP/CLI from storage; live
notifications across clients (D-11). Tradeoff: systemd dependency, addressed by D-21.

## 2. Concurrency model

**Single-writer goroutine + WAL read pool.**

```
                           ┌──────────────────────────────────┐
 client conn goroutine ───▶│  request channel (req, reply)    │
 (read)  ─────────────────▶│                                  │──▶ read pool (WAL, snapshot)
                           │       writer goroutine           │
 client conn goroutine ───▶│  (owns write conn, one txn/req)  │
 (write) ─────────────────▶│  - chain head read + activity    │
                           │    insert + HMAC (atomic)        │
                           │  - sequence allocation (atomic)  │
                           │  - cycle check + dep insert       │
                           │    (atomic)                       │
                           │  - emits notifications after     │
                           │    commit                         │
                           └──────────────────────────────────┘
```

- **Writer goroutine**: owns a dedicated write connection; all mutations funneled via a
  request+reply channel; each executed as **one transaction** so the chain-head read +
  activity insert + HMAC compute, sequence allocation, and cycle-check + dependency
  insert are all atomic and race-free.
- **Read pool**: read-only connections; WAL gives snapshot isolation; readers never
  block the writer and vice-versa. Important for heavy multi-agent concurrent queries.
- **Per-connection goroutine**: handles the JSON-RPC stream; reads hit the pool, writes
  post to the writer goroutine.
- **Notifications**: emitted by the writer goroutine after commit (D-11).

### SQLite pragmas (applied to every connection)

```sql
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
```

Read-only connections additionally: `PRAGMA query_only = ON;` (defense in depth).

## 3. Repository layout

Single monorepo, one Go module, plus a Rust crate:

```
beart/
├── cmd/
│   ├── beartd/            # daemon entrypoint (main.go)
│   ├── beart/             # CLI entrypoint (main.go)
│   └── beart-mcp/         # MCP server entrypoint (main.go)
├── internal/
│   ├── proto/             # JSON-RPC methods, error codes, request/response types (shared)
│   ├── client/            # shared UDS client + auth handshake (used by CLI, MCP, TUI adapter)
│   ├── core/              # storage, state machine, DAG, audit chain, writer goroutine
│   │   └── migrations/    # *.sql embedded via go:embed, applied in order
│   └── ipc/               # server framing + session + notifications
├── tui/                   # Rust crate (ratatui), shares proto via tui/proto mirror (round-trip tested)
│   ├── src/
│   └── proto/             # hand-maintained mirror of internal/proto (generated bindings = roadmap)
├── deploy/
│   ├── systemd/
│   │   └── beart-daemon.service
│   └── config.toml.example
├── docs/                  # this directory
├── go.mod / go.sum
└── Cargo.toml (workspace, includes tui/)
```

- **One Go module**: shared `internal/proto` + `internal/client` keep all three
  binaries in sync; one release tag for all (D-26).
- **One CI** at root: build + test + lint + release for all components.
- **Rust TUI** mirrors `internal/proto` by hand in `tui/proto`, validated by round-trip
  integration tests; generated protocol bindings are roadmap.

## 4. Platform scope

> Long-term product vision notes (if present) live under local-only `docs/internal/`.

**Linux-only v1**, with a thin platform interface so macOS/Windows are a realistic
roadmap rather than a rewrite:

| Concern | Linux (v1) | macOS (roadmap) | Windows (roadmap) |
|---------|------------|-----------------|-------------------|
| Supervisor | systemd user unit | launchd | client-spawn fallback |
| IPC transport | UDS | UDS | named pipes |
| Runtime dir | `$XDG_RUNTIME_DIR` | `$TMPDIR` | `%TEMP%` |
| Config dir | `$XDG_CONFIG_HOME` | `~/Library/Application Support` | `%APPDATA%` |
| Data dir | `$XDG_DATA_HOME` | `~/Library/Application Support` | `%LOCALAPPDATA%` |
| Secret store | file 0600 / keyring | macOS keychain | DPAPI |

The seam lives behind an interface in the daemon (`platform`): supervisor, socket path,
runtime/config/data dirs, secret store. No premature cross-platform abstraction or
dual-OS CI in v1; porting later is localized to one module.

## 5. Data directory layout (XDG)

```
~/.config/local-tracker/
├── config.toml               # daemon behaviors, limits, policy, secrets (0600)
└── agents/                    # (optional per-agent metadata cache)

~/.local/share/local-tracker/
├── data.db                    # primary SQLite database (0600)
├── data.db-wal                # WAL (0600, volatile)
├── data.db-shm                # shared memory (0600, volatile)
├── backups/                   # online backups (0600)
│   └── data-2026-06-20T0300Z.db
└── schema_migrations.db       # (optional; or table in data.db — see schema.md)

/run/user/$UID/local-tracker/
└── core.sock                  # volatile UDS (0600)
```

All created with `umask 0077`; files `0600`, dirs `0700`, owned by the user (D-22).

## 6. Connected mode (optional)

Personal topology above is the **default**. Multi-device and cloud agents use
optional self-hosted **`beart-server`**: same JSON-RPC clients dial
`BEART_REMOTE=tls://…` instead of the UDS path. Sole remote writer, SQLite-per-tenant
(same single-writer + WAL read-pool model as personal mode).

Client latency includes **TLS + network RTT** on top of writer/DB time. Local UDS
budgets in [testing.md](testing.md) do not transfer unchanged to remote clients.

- Operator guide: [self-host.md](self-host.md) (includes performance limits)
- New machine: [connect-remote.md](connect-remote.md)
- Promote personal DB: [migrate.md](migrate.md)
- Security overview: [security.md](security.md)
