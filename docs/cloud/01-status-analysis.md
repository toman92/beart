# 01 — Status analysis: current state vs cloud goals

> Parent: **BRT-92**. Baseline: **D-31**, long-term vision (2026-06-22).
> **Revision 2 (2026-07-25):** primary path elevated from relay MVP → production `beart-server`.

## 1. User pain (motivation)

Beart works well for **local personal** project planning/tracking. Pain:

- Everything is **local to one machine**.
- **Cursor cloud agents** (and other remote MCP hosts) cannot reach `beartd` over UDS.
- Agents fall back to **Linear** (or similar) for cloud workflows — splitting the source of truth.
- A **second laptop** needs the same projects with good UX — without fragile “home PC must be awake” assumptions.

Goal: projects work **across machines** and with **cloud agents**, **secure and production-grade**, without losing local-first personal strengths (offline, no mandatory account, lightweight).

## 2. What "cloud-native" must mean here

| Meaning | In scope? | Notes |
|---------|-----------|-------|
| Hosted Beart SaaS (`beart.com`) | Optional later (BRT-78) | Same `beart-server` binary; design isolation now |
| Sync protocol / multi-writer peer merge | Far (BRT-76) | Not required if server is sole writer |
| Production remote writer (`beart-server`) | **Yes — primary** (BRT-75) | Cloud MCP + multi-device clients |
| Personal local mode | **Yes — forever** | Offline `beartd`; no account |
| Home-PC agent relay as product MVP | **No** (BRT-73 demoted) | Fragile always-on; throwaway vs ultimate goal |
| Offsite encrypted backups | Complementary (BRT-36) | Not live agent access |
| One-way read replica | Later (BRT-74) | Complementary |

**Working definition (revision 2):** Beart is cloud-native when a user can (a) keep using Beart fully offline in personal mode, and (b) opt into a **production-grade `beart-server`** so cloud agents and every device share one secure sole-writer endpoint — without mandatory SaaS and without depending on a sleeping laptop.

## 3. Current architecture (facts)

```
Local machine only (today)
┌─────────────────────────────────────────┐
│  beartd (Go) — SQLite WAL, single writer │
│  HMAC global audit chain (D-04/D-05)     │
│  UDS 0600 + systemd AF_UNIX sandbox      │
└──────────────┬──────────────────────────┘
               │ JSON-RPC framed
     ┌─────────┼─────────┐
  beart-tui  beart CLI  beart-mcp (stdio)
                        ↑
                   MCP host (local only)
```

| Layer | State | Cloud implication |
|-------|-------|-------------------|
| Storage | SQLite `data.db`, XDG paths | Cannot live-sync via Syncthing (corruption) |
| Auth | Per-agent `bt_` tokens, SHA-256 hashes, capabilities | Reusable over TLS to server |
| IPC | **UDS only** | Blocks remote clients today |
| MCP | Stdio + dial UDS | Needs `DialConfig` + TLS remote dial |
| Audit | Global linear HMAC, sole writer | Server must own chain in connected mode |
| Backup | Local `VACUUM INTO`; restore offline | Offsite push not implemented |
| Export/import | **None** (logical dump/merge) | **Required** for personal → server promote |
| `daemon.backup` RPC | **Missing** (CLI expects it) | Fix for personal + server backup UX |
| `beart-server` | **Zero implementation** | Primary gap for Option G |

## 4. What already exists in docs / tickets

| Artifact | Status |
|----------|--------|
| D-31 hybrid local + optional remote | **LOCKED** |
| Long-term vision tiers 0–3+ | Approved 2026-06-22; **server accelerated** by D-CN-* |
| BRT-75 `beart-server` | Epic elevated to **primary** product path |
| BRT-73 Agent relay | **Demoted** — optional niche, not MVP architecture |
| BRT-36 Offsite backup | Backlog — complementary durability |
| BRT-74/76/78 | Epics; 74/76 complementary/far; 78 design-compatible |
| restic/rclone / TLS server code | **Zero implementation** |
| README marketing | Still absolute “No cloud” (stale vs D-31) — update after user confirms plan |

## 5. Gap summary (high level)

1. **No `beart-server`** — TLS sole writer, deploy story, backups.
2. **No remote client dial** — UDS-only clients.
3. **No logical export/import** — cannot promote personal DB cleanly.
4. **No production multi-device story** that is safe (two writers forbidden).
5. **Cloud agent token UX against server** — mint/rotate/revoke for remote hosts.
6. **Server security checklist** — TLS, mTLS/options, tenant isolation, key management, rate limits.
7. **Easy setup** — Docker/systemd one-path install without sacrificing security defaults.
8. **Version skew** policy for remote clients beyond local negotiation.

## 6. Discovered blockers during analysis

| Key | Issue | Impact on cloud plan |
|-----|-------|----------------------|
| **BRT-91** | `search_issues` FTS → `no such column: device` | MCP search unreliable; fix in parallel (do not block planning) |
| (code) | `beart backup` → missing `daemon.backup` RPC | Fix for ops integrity (BRT-93) |

## 7. Recommended priority shift (vs 2026-06 vision + prior Option C)

Keep D-31 principles. **Accelerate Tier-3 `beart-server` (BRT-75)** to the **primary near-term product architecture** for multi-device + cloud agents.

**Do not** accelerate “docs-only Tailscale relay MVP” as the architecture — that was Option C and is superseded (D-CN-01, D-CN-02).

BRT-36 remains valuable durability; it does **not** replace live MCP against a server.

## 8. Success criteria (planning-level)

When the connected-mode system ships:

1. Keep using Beart **fully offline** with no account in personal mode (unchanged).
2. Deploy `beart-server` on an always-available host with **secure defaults** (TLS, tokens, sandbox).
3. Mint a **scoped agent token** for a cloud agent host; MCP tools hit the **server**.
4. Second laptop uses the **same server** — seamless, no home-PC dependency.
5. Promote personal data → server via **supported migration**.
6. Server or network down: **personal local mode still works** on machines that have a local dataset; connected clients error cleanly.
7. Never be told to Syncthing `data.db`.

See [02-architecture-options.md](02-architecture-options.md) for Option G detail.
