# Documentation

Start here. This map is short on purpose.

## Pick a path

| Situation | Go to |
|-----------|--------|
| First install on **one** PC | [install.md](install.md) |
| Everyday CLI / terminal UI / agents | [usage.md](usage.md) |
| Which issue features each client supports | [parity.md](parity.md) |
| Shared server on a **VPS or Docker** | [self-host.md](self-host.md) |
| Shared server on a **Raspberry Pi** (home) | [self-host-raspberry-pi.md](self-host-raspberry-pi.md) |
| **New laptop** joining a server that already exists | [connect-remote.md](connect-remote.md) |
| Move **existing personal data** onto a server | [migrate.md](migrate.md) |
| Let an AI agent use Beart well | [../skills/beart/SKILL.md](../skills/beart/SKILL.md) |

Product overview and quick start: [../README.md](../README.md).

## Operators

| Goal | Doc |
|------|-----|
| Personal install / upgrades | [../deploy/README.md](../deploy/README.md) |
| Short `beart-server` deploy notes | [../deploy/SERVER.md](../deploy/SERVER.md) |

## Develop / contribute

| Goal | Doc |
|------|-----|
| How to contribute | [../CONTRIBUTING.md](../CONTRIBUTING.md) |
| Build, test, layout | [development.md](development.md) |
| Architecture | [architecture.md](architecture.md) |
| Protocol, schema, MCP, security, ops | [protocol.md](protocol.md), [schema.md](schema.md), [mcp.md](mcp.md), [security.md](security.md), [ops.md](ops.md) |
| Report a security issue | [../SECURITY.md](../SECURITY.md) |
| Code of conduct | [../CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md) |

## Design detail (still public)

For people changing code or reviewing security — not required to start using Beart.

| Doc | Topic |
|-----|--------|
| [state-and-dag.md](state-and-dag.md) | States, blockers, parent/child |
| [audit-and-deletion.md](audit-and-deletion.md) | Audit history, soft delete |
| [tui.md](tui.md) | Terminal UI |
| [testing.md](testing.md) | Tests and CI |

## Local-only material

Planning notes and agent scratchpads live under `docs/internal/` and `.agents/` on developer machines. Both are **gitignored** and not published. See [CONTRIBUTING.md](../CONTRIBUTING.md).
