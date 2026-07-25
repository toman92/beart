# Beart — Documentation

Beart is a local-native issue tracker for Linux: a Linear-like but lighter tool for
planning and tracking issues **across projects**, designed to be **heavily used by AI
agents** via a robust MCP implementation. Target properties: efficient, lightweight,
secure, low-footprint, maintainable, extensible, with a solid roadmap.

## For users

| Doc | Scope |
|-----|-------|
| **[../README.md](../README.md)** | Project overview, quick start, features, architecture summary |
| **[self-host.md](self-host.md)** | Secure self-host: humans + cloud agents on one `beart-server` (Option G) |
| **[usage.md](usage.md)** | Full usage guide: CLI commands, TUI keybindings, agent setup, workflows |
| **[../deploy/README.md](../deploy/README.md)** | Installation, systemd, config, backups, troubleshooting |

## For developers

This directory is the **authoritative design** for implementation. The original
`beart-architecture.md` at the repo root is the starting sketch and is **superseded** by
these docs where they conflict.

- Read **`decisions.md` first** — it is the locked record of every architectural decision
  (ADR-style). All other docs elaborate those decisions; if a doc contradicts
  `decisions.md`, the decision log wins.
- Every "ROADMAP" item is explicitly out of v1 scope; do not implement it unless
  re-scoped.

| Doc | Scope |
|-----|-------|
| [decisions.md](decisions.md) | ADR-style log of all 30 locked decisions (authoritative) |
| [architecture.md](architecture.md) | Process topology, concurrency model, repo layout, platform scope |
| [schema.md](schema.md) | Complete SQLite DDL, indexes, FTS5, migrations |
| [protocol.md](protocol.md) | UDS JSON-RPC 2.0 framing, auth handshake, error catalog, limits, pagination, notifications |
| [state-and-dag.md](state-and-dag.md) | State transitions, blocker rule, parent-child rollups, DAG cycle detection |
| [audit-and-deletion.md](audit-and-deletion.md) | HMAC-SHA256 global audit chain, threat model, verification, deletion semantics |
| [mcp.md](mcp.md) | MCP server, tool/resource surface, error mapping, result shape |
| [tui.md](tui.md) | ratatui TUI layout, views, keybindings, live updates |
| [security.md](security.md) | Auth, capabilities, hardening, sandbox, supply chain |
| [ops.md](ops.md) | Backups, logging, config schema, CLI, first-run, versioning, distribution |
| [testing.md](testing.md) | Test strategy, CI pipeline, performance/footprint budgets |
| [roadmap.md](roadmap.md) | Post-v1 roadmap and open risks to watch |
| [cloud/](cloud/README.md) | **Cloud-native / connected mode** (Option G, BRT-75): analysis, security, deploy, phased plan |
| [superpowers/specs/2026-06-22-long-term-product-vision.md](superpowers/specs/2026-06-22-long-term-product-vision.md) | Approved long-term vision (D-31) |
| [superpowers/plans/2026-07-25-cloud-native.md](superpowers/plans/2026-07-25-cloud-native.md) | Cloud-native implementation plan (Option G / `beart-server`) |

## One-line summary of what changed from the original sketch

Topology made explicit (systemd socket-activated Go daemon + Rust TUI + Go stdio MCP
server); real security model (per-agent tokens + capabilities + every-connection auth);
honest, unified, **global** HMAC audit chain (the original per-issue nullable chain +
cascade-delete would have broken tamper-evidence on any deletion); serialized writer
goroutine + WAL read pool (the original would race the chain head and sequence
allocation); soft-delete + parent re-parenting (the original cascade was silent mass
data loss + chain breakage); optimistic versioning + idempotency for multi-agent
correctness; schema gaps filled (labels, assignee, priority, due date, comments,
search, `updated_at`, version, actors table, `cycles`→`iterations` rename, event_type
CHECK fix); and operations added (migrations, backups, journald logging, config/CLI/
first-run, versioning/distribution, CI-enforced perf budgets).
