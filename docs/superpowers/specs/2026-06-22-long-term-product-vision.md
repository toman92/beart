# Long-term product vision

> Status: **approved** (2026-06-22). Strategic direction for Beart beyond v1/v2.
> Near-term implementation batch: BRT-27–37 (ops → integrity → agent ergonomics).
> Full spec: drives new long-term epics in iteration **Long-term Vision**.

## Overview

Beart is **local-first and agent-native by default**. Optional federation layers exist
for people who want them — **none are required**.

The product must remain valuable for solo developers and personal projects (fully offline,
no account, small footprint) while the architecture stays compatible with teams, cloud
agents, and years of scale on one machine.

**North star (5-year):** Architect for **hybrid local + optional remote** (decision D-31).
Build local + ops hardening first; defer server and live sync until the protocol and
self-host story are proven.

## Architecture tiers

```mermaid
flowchart TB
  subgraph always [Tier 0 — always core]
    L[beartd + SQLite on your machine]
    MCP[MCP / CLI / TUI]
    AUDIT[HMAC audit chain]
  end

  subgraph tier1 [Tier 1 — ops, near-term]
    MET[Prometheus metrics — BRT-37]
    BKP[Offsite backup sync — BRT-36]
    PKG[Distro packaging — BRT-35]
    SPAWN[Client-spawn fallback — BRT-29]
  end

  subgraph tier2 [Tier 2 — integrity & scale, near-term]
    SEQ[project_sequences — BRT-27]
    ANCHOR[Ed25519 + out-of-DB anchor — BRT-28]
    PURGE[Physical purge — BRT-31]
    CODEGEN[Generated protocol bindings — BRT-30]
    PROMPTS[MCP prompts — BRT-33]
  end

  subgraph future [Tier 3+ — long-term optional]
    RELAY[Agent relay — remote MCP to local daemon]
    REPLICA[One-way read replica]
    SERVER[Reference federation server — self-hosted teams]
    HOST[Third-party or official hosted — not required]
  end

  L --> MCP
  L --> AUDIT
  L --> tier1
  L --> tier2
  L --> RELAY
  L --> REPLICA
  SERVER -.->|same JSON-RPC over TLS| MCP
  HOST -.->|optional hosted| SERVER
```

### Tier 0 — Local canonical (now)

- `beartd` owns SQLite, invariants, audit chain, single writer (D-05).
- Works fully offline; no cloud account; no telemetry by default.
- One human user; many agents with capability tokens (D-02).

### Tier 1 — Ops hardening (BRT batch A)

| Item | Issue | Notes |
|------|-------|-------|
| Metrics | BRT-37 | Inform scale decisions before BRT-27 |
| Offsite backup sync | BRT-36 | See [BRT-36 evolution](#brt-36-offsite-sync-evolution) |
| Distro packaging | BRT-35 | AUR, COPR, Debian — not Flatpak |
| Client-spawn fallback | BRT-29 | Non-systemd Linux; prerequisite for portable installs |

### Tier 2 — Data integrity & agent surface (BRT batch B → C)

| Item | Issue | Notes |
|------|-------|-------|
| Sequence counter | BRT-27 | O(1) allocation at 100k+ issues/project |
| Audit anchor | BRT-28 | Ed25519 + out-of-DB anchor; before purge |
| Physical purge | BRT-31 | Tombstone reclaim; chain re-link |
| Protocol codegen | BRT-30 | Schema → Go/Rust; reduces drift |
| MCP prompts | BRT-33 | Triage/plan templates |

Implementation order: **A → B → C** (metrics/ops → integrity → agent ergonomics).

### Tier 3+ — Optional federation (long-term epics)

Deferred until local + Tier 1–2 are mature. Protocol and audit design must not assume
local-only forever, but **do not bloat local `beartd`** with multi-writer sync.

| Track | Purpose | When |
|-------|---------|------|
| Agent relay | Cloud MCP hosts reach user's local daemon (tunnel/Tailscale) | 1–2 years |
| One-way read replica | Read-only mirror for remote agents; no conflict resolution | 2–4 years |
| Reference `beart-server` | Self-hosted team mode; same RPC over TLS | 2–4 years |
| Official optional hosted | Only if self-host proves demand | 4+ years |

## BRT-36 offsite sync evolution

**Agreed evolution** — three phases; only Phase 1 is BRT-36 scope.

### Phase 1 — Backup sync (BRT-36, now)

- **What:** After local `VACUUM INTO` backup, opt-in push via **restic** and/or **rclone**
  to S3, B2, etc.
- **What it is not:** Live sync, multi-writer, or application-level replication.
- **Config:** New `[offsite]` section (opt-in, default off); credentials same care as HMAC key.
- **Security:** Encrypted backups (restic native or age); DB-only vs include `config.toml`
  — decide at implementation (document in BRT-36 child issues).
- **Gate:** Run only after local backup passes integrity + chain verify (D-23 intent).

### Phase 2 — One-way read replica (future epic)

- Local `beartd` remains **sole writer**.
- Periodic or streaming export to a read-only mirror (file, object store, or read replica DB).
- Cloud agents may read fresh state without bidirectional conflict resolution.
- Does **not** replace Phase 1; complements it for agent workflows.

### Phase 3 — Bidirectional federation (future epic, far term)

- Multi-writer with **server authority** or explicit conflict policy.
- Hard problem: global audit chain linearity vs merged histories.
- **Not** filesystem sync (Syncthing on data dir) — document as unsafe (two writers corrupt SQLite).
- Only if team mode via `beart-server` is a committed product direction.

## Cloud & hosting

### Principles

1. **No mandatory cloud dependency** — local install remains complete.
2. **No official SaaS until self-host is mature** — avoid mission drift.
3. **Lead with agent relay + reference server** — not hosted beart.com on day one.

### Recommended path

| Phase | Deliverable |
|-------|-------------|
| Now–2y | Local canonical + offsite backup + metrics + optional **agent relay** |
| 2–4y | **Reference `beart-server`** (self-hosted); documented multi-human auth |
| 4y+ | Evaluate **official optional hosted** only if community demand |

Third parties may host `beart-server`; protocol stays open. Official hosted is optional,
minimal, and never required.

## Multi-user & teams

**Stance:** Local `beartd` stays **solo-optimized** (one human, many agents). Team
collaboration is an **optional federation path**, not feature creep in the local daemon.

| Mode | Users | Deployment |
|------|-------|------------|
| Personal | 1 human + agents | Local `beartd` |
| Team | Multiple humans | Self-hosted `beart-server` (future) |

Do not add OAuth/SSO/multi-human RBAC to local `beartd` v1/v2; design RPC and capabilities
so a future server can enforce team policy without forking the protocol.

## Scale targets (local)

Design local SQLite for **years of one power user's data**:

| Dimension | Target | Mitigation |
|-----------|--------|------------|
| Projects | Hundreds | Existing indexes; no change required |
| Issues | Hundreds of thousands | BRT-27, BRT-31, BRT-37 metrics |
| Agents | High concurrent read | WAL read pool (D-05) |
| Writes | Extreme agent load | Writer queue + BRT-27; benchmark before server mode |

**Cloud/multi-tenant scale** (many teams) is a **different product** (Postgres, federation
server). Do not turn local `beartd` into a server to hit that scale.

## Platform & distribution

### Flatpak

**Avoid** for the integrated daemon (UDS + user systemd + data paths break in sandbox).
Revisit only if a split packaging model becomes worthwhile (low priority).

### macOS & Windows

**Goal:** Support multiple OSes where feasible via the thin platform interface (D-21).

| OS | Transport | Supervisor | Status |
|----|-----------|------------|--------|
| Linux | UDS | systemd user service (`beart-daemon`) | v1 |
| Linux (no systemd) | UDS | client-spawn (BRT-29) | near-term |
| macOS | UDS | launchd | explore — epic |
| Windows | named pipes | client-spawn | explore — epic |

macOS/Windows need further design (paths, keychain/DPAPI, MCP spawn story). See long-term
epic **Multi-platform support**; do not block Tier 1–2 on ports.

## Non-goals (revised)

Replaces absolute wording in `roadmap.md` §3.

| Still non-goal | Rationale |
|----------------|-----------|
| Mandatory cloud account or network for core features | Local-first identity |
| Flatpak for integrated daemon | Sandbox vs UDS |
| Real-time collaborative editing | Complexity vs markdown v1 |
| Mobile clients | Out of scope |
| Rich-text editor | Markdown only v1 |
| Filesystem-level live sync of data dir | SQLite corruption risk |

| No longer absolute non-goal | New stance |
|-----------------------------|------------|
| Cloud / hosted backend | Optional; self-host first, official hosted later |
| Live / multi-writer sync | Tier 3+ only; not BRT-36 |
| Multi-user teams | Via future `beart-server`, not local daemon bloat |
| Distro packaging | Near-term (BRT-35), not “never” |

### Desktop GUI (GTK4)

**BRT-32** — optional native desktop UI that **complements** the TUI (SSH/agents stay on
TUI/MCP). Implementation deferred until after TUI dogfooding. Phased epic: shared client
extract → read-only → board DnD → create/edit. See
`docs/superpowers/specs/2026-06-22-brt-32-gtk4-gui-design.md`.

## Related documents

- `docs/roadmap.md` — open risks + revised non-goals
- `docs/superpowers/specs/2026-06-22-brt-32-gtk4-gui-design.md` — GTK4 GUI phased design
- `docs/decisions.md` — **D-31** (this vision, locked)
- `docs/architecture.md` — process topology + platform table
- `docs/ops.md` — backup, metrics, distribution
- `docs/state-and-dag.md` — audit chain constraints for future sync

## Open items (not in this spec)

Discuss before documenting further:

- macOS/Windows implementation order and MCP-on-Windows story
- `beart-server` storage backend (Postgres vs SQLite-per-tenant)
- Official hosted business model (if ever)
- Phase 2 read-replica wire format
