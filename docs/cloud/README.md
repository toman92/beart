# Cloud-native Beart — planning index

> **Status:** revised plan ready for user review (BRT-92). **No cloud feature implementation started.**
> **Date:** 2026-07-25 (revision 2 — “do it right first time”)
> **Parent issue:** [BRT-92](https://localhost/BRT-92) (planning epic)
> **Primary product epic:** [BRT-75](https://localhost/BRT-75) (`beart-server`)
> **Locked baseline:** D-31 + `docs/superpowers/specs/2026-06-22-long-term-product-vision.md`
> **Locked decisions:** see [AGENT_MEMORY.md](AGENT_MEMORY.md) § Decisions (D-CN-01…D-CN-08)

This folder is the working set for making Beart **secure and production-grade** for **multi-machine** and **cloud-agent** use while preserving **local-first** personal mode (offline, no mandatory account, small footprint, single-writer integrity).

## Documents

| Doc | Purpose |
|-----|---------|
| [01-status-analysis.md](01-status-analysis.md) | Current state vs cloud goals; what exists; what's missing |
| [02-architecture-options.md](02-architecture-options.md) | Compared approaches + **recommended direction (Option G)** |
| [03-security-model.md](03-security-model.md) | Threat model, authn/z, encryption, tokens, audit, tenancy |
| [04-performance-lightweight.md](04-performance-lightweight.md) | Budgets, offline-first, what stays local |
| [05-ux-local-cloud.md](05-ux-local-cloud.md) | Seamless CLI/MCP/TUI; cloud agent + multi-device story |
| [06-gap-analysis-grill.md](06-gap-analysis-grill.md) | Risks, decisions answered, residual questions, security grill |
| [07-phased-implementation-plan.md](07-phased-implementation-plan.md) | **Build order** toward the final system (not throwaway MVP) |
| [08-migration.md](08-migration.md) | Personal → `beart-server` promote (audit chain + two-writer rules) |
| [09-cloud-agents.md](09-cloud-agents.md) | Mint/revoke cloud agents; MCP config with `BEART_REMOTE` |
| [10-multi-human.md](10-multi-human.md) | Server human actors (`beart user add`) — BRT-105 |
| [AGENT_MEMORY.md](AGENT_MEMORY.md) | Decisions, invariants, file pointers for coder agents |

## Related plans / specs

| Path | Role |
|------|------|
| `docs/superpowers/specs/2026-06-22-long-term-product-vision.md` | Approved long-term vision (D-31) |
| `docs/superpowers/plans/2026-07-25-cloud-native.md` | Bite-sized implementation plan (writing-plans format) |
| `.agents/memory/cloud-native.md` | Short pointer + locked decisions for agent discovery |

## Issue map (BRT)

| Key | Role |
|-----|------|
| **BRT-92** | This planning analysis (docs + ticket breakdown) |
| **BRT-75** | **Primary epic:** production `beart-server` (multi-device + cloud agents) |
| **BRT-91** | CRITICAL: `search_issues` FTS bug (parallel; do not block planning) |
| **BRT-73** | **Demoted:** optional local-daemon expose — not the cloud-native architecture |
| **BRT-36** | Offsite backup sync (restic/rclone) — durability; complementary |
| **BRT-74** | One-way read replica — complementary later; not the write path |
| **BRT-76** | Bidirectional peer federation — far; not required if server is sole writer |
| **BRT-78** | Official hosted — same server binary; ops/product later, design now |
| **BRT-93–95** | Shared prep (backup RPC, unsafe-sync docs, dial seam) — keep |
| **BRT-96, BRT-98** | Cancelled relay shortcut tickets |
| **BRT-97, BRT-99, BRT-100** | Rewritten toward server path (execute with BRT-75) |
| **BRT-101–105** | New BRT-75 children (skeleton, security, migrate, deploy, multi-human) |

## One-line verdict

**Cloud-native for Beart means: personal local mode stays complete offline; multi-device and cloud agents use a production-grade `beart-server` as the sole remote writer — not a throwaway home-PC relay MVP, and not mandatory SaaS.**
