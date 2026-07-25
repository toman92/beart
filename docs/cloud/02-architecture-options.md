# 02 — Architecture options

> Parent: **BRT-92**. **Recommended: Option G** (locked 2026-07-25 revision).
> Prior recommendation (Option C relay-first MVP) is **superseded** — see §8 decisions answered.

## 1. Design constraints (non-negotiable)

From D-04, D-05, D-31, roadmap permanent non-goals, plus **cloud decisions D-CN-***:

1. Local install remains **complete** without network/account (personal mode).
2. **No filesystem live sync** of the data directory (SQLite corruption).
3. Exactly **one writer process** per logical dataset; global HMAC chain assumes that.
4. Do not bloat local `beartd` into multi-tenant SaaS.
5. Security, performance, and lightweight footprint remain paramount (D-22, D-27) — **never cut security for schedule**.
6. Prefer reusing **JSON-RPC + capabilities + agent tokens** over inventing a parallel API.
7. **Do it right first time** — build order may stage delivery, but must not invent a throwaway architecture that is later discarded (D-CN-01).
8. Multi-device + cloud agents must be **production-grade**: not dependent on a sleeping laptop / fragile “home always-on” assumption (D-CN-02).

## 2. Option matrix

### Option A — Filesystem / backup-file sync (Syncthing, shared `data.db`)

| | |
|--|--|
| Idea | Sync `~/.local/share/local-tracker/` across machines |
| Pros | Seems “simple”; no new protocol |
| Cons | **Two writers corrupt SQLite**; WAL/shm races; breaks audit chain; explicitly forbidden |
| Verdict | **Reject** |

### Option B — Hosted SaaS first (official Beart cloud)

| | |
|--|--|
| Idea | Move canonical store to hosted multi-tenant API day one; local becomes thin client only |
| Pros | Native cloud agents; multi-device; familiar SaaS UX |
| Cons | Violates local-first default; GDPR/ops cost day-one; abandons offline personal mode as first-class |
| Verdict | **Reject as required path**; design `beart-server` so **BRT-78 hosted is the same binary** later |

### Option C — Hybrid: local canonical + agent relay (home PC) — **SUPERSEDED**

| | |
|--|--|
| Idea | Keep SQLite sole writer on user’s laptop/desktop. Expose JSON-RPC via Tailscale/SSH/`beart-relay`. |
| Pros | Minimal new code; preserves offline; reuses tokens |
| Cons | **Requires home machine always online** for cloud agents / second laptop; fragile for production; docs-only Tailscale MVP is a **throwaway shortcut** relative to the ultimate goal |
| Verdict | **Not the primary architecture.** Optional niche “expose personal daemon” may exist later (BRT-73 demoted) — **must not** be the plan we build first and throw away |

### Option D — CRDT / OT multi-writer sync layer

| | |
|--|--|
| Idea | CRDT or OT over issues; merge across devices |
| Pros | True multi-device offline edits |
| Cons | Massive complexity; conflicts with global HMAC linearity; real-time collab is permanent non-goal |
| Verdict | **Reject** for Beart product shape |

### Option E — Event-log / peer federation (eventual)

| | |
|--|--|
| Idea | Append-only signed events; peers merge; server may order history |
| Pros | Principled multi-writer offline |
| Cons | New storage model; years of work; not needed if sole writer is a durable server |
| Verdict | **Defer (BRT-76)** — not required for multi-device if clients share one server writer |

### Option F — One-way read replica only

| | |
|--|--|
| Idea | Push snapshots to read-only mirror; cloud agents read-only |
| Pros | No conflicts |
| Cons | Does **not** solve cloud agents **writing** issues |
| Verdict | **Complementary later (BRT-74)**; not sufficient alone |

### Option G — Local personal mode + production `beart-server` **RECOMMENDED (LOCKED)**

| | |
|--|--|
| Idea | **Two first-class modes.** (1) Personal: local `beartd` + SQLite, offline, no account. (2) Connected: always-available `beart-server` is sole writer; laptops, NAS clients, and cloud MCP hosts are thin clients over TLS using the same JSON-RPC + agent tokens. Server is self-hostable first; design is hosted-capable (BRT-78) without rewrite. |
| Pros | Production uptime for cloud agents; best multi-device UX (any device → same server); secure TLS + token model; preserves local-first personal mode; aligns effort with ultimate goal (D-CN-01); no home-PC dependency |
| Cons | Real server product (deploy, TLS, migration, backups); more work than a Tailscale doc — **accepted** (effort must not drive the decision) |
| Verdict | **Build this.** Build order stages construction of *this* system — not a temporary relay product |

## 3. Conflict / consistency model

| Model | Fit for Beart |
|-------|---------------|
| Last-write-wins on rows | Local optional (omit `expected_version`); unsafe across devices without sole writer |
| Optimistic concurrency (`version`) | Keep; works once there is a single writer endpoint |
| CRDT | Overkill; reject for issues/comments markdown |
| Peer multi-writer + merge | Far (BRT-76); not needed for Option G |
| Sole writer + thin clients | **Correct for Option G** (local *or* server owns the dataset) |

**Consistency rule (locked):** There is exactly **one writer process** for a given logical dataset (`beartd` in personal mode, or `beart-server` in connected mode). Clients are thin. Two online writers on one dataset remain **unsupported**.

## 4. Recommended architecture (Option G detail)

```
Mode A — Personal (default, unchanged)
┌─────────────────────────────────────┐
│  User laptop                        │
│  beartd (UDS) + SQLite sole writer  │
│  CLI / TUI / local MCP              │
│  Fully offline                      │
└─────────────────────────────────────┘

Mode B — Connected (multi-device + cloud agents)
┌──────────────┐  ┌──────────────┐  ┌────────────────────┐
│ Laptop A     │  │ Laptop B     │  │ Cursor cloud host  │
│ beart-mcp/   │  │ beart CLI/   │  │ beart-mcp +        │
│ CLI → TLS    │  │ TUI → TLS    │  │ agent token → TLS  │
└──────┬───────┘  └──────┬───────┘  └─────────┬──────────┘
       │                 │                    │
       └─────────────────┼────────────────────┘
                         │ TLS 1.3 + session.hello
              ┌──────────▼──────────┐
              │  beart-server       │
              │  sole writer        │
              │  SQLite-per-tenant  │
              │  HMAC chain owner   │
              │  (VPS / NAS / box)  │
              └─────────────────────┘
```

### Components

1. **`beartd`** — personal-mode sole writer; UDS; AF_UNIX sandbox; unchanged mission.
2. **`beart-server`** — connected-mode sole writer; TLS; same JSON-RPC method surface; owns audit chain for that dataset.
3. **Transport seam** — clients dial unix (personal) or TLS (connected) via one `DialConfig`.
4. **Agent tokens** — dedicated `bt_` actors for cloud hosts; user credentials never leave personal machine / never go to cloud MCP env.
5. **Migration** — logical export/import (or guided promote) from personal DB → server tenant; restore story first-class.
6. **Optional later:** demoted relay (BRT-73) only as niche “expose personal daemon while traveling” — **not** on the critical path and **not** a substitute for server.
7. **Hosted (BRT-78):** same `beart-server` operated by Beart — design for tenant isolation now; ship ops later.

### What “cloud native” is *not*

- Not mandatory SaaS account for personal use.
- Not Syncthing of `data.db`.
- Not CRDT peer sync between two laptops.
- Not OAuth bolted onto local `beartd`.
- Not a Tailscale-docs “MVP” that we throw away when the real server arrives.

## 5. Multi-machine (second laptop) — chosen path

| Path | Role under Option G |
|------|---------------------|
| **A. Both devices → `beart-server`** | **Chosen** — best UX, secure, performant; always-available writer |
| **B. Relay to sleeping home laptop** | Rejected as primary (fragile “home always-on”) |
| **C. Restore backup on second machine** | Disaster recovery only; single active writer after restore |
| **D. Offsite backup (BRT-36)** | Durability of personal or server snapshots — complementary |
| **E. Read replica (BRT-74)** | Optional reporting/mirror later — not the write path |
| **F. Offline-offline merge of two writers** | Unsupported (would need BRT-76); not promised |

**UX:** Pick a durable host for `beart-server` (small VPS, home NAS, or always-on mini PC — **not** a lid-closed laptop). Point every device and cloud agent at it.

## 6. Auth model sketch (server era)

- Reuse `bt_` agent tokens + capability prefixes (D-02/D-03) over TLS.
- `session.hello` remains the auth handshake; transport never elevates privileges.
- Mint **dedicated agent actors** per cloud host (`cursor-cloud`) with deny-set for destructive ops.
- Personal user token stays on personal machine; server humans use server-issued credentials (password/OIDC — phased in build order after agent-token path works).
- HMAC key lives with the sole writer (personal machine *or* server). Relays (if any) never need it.
- Design tenant isolation APIs so hosted multi-tenant (BRT-78) does not require protocol rewrite.

## 7. Storage for `beart-server` (default locked)

| Backend | Pros | Cons |
|---------|------|------|
| Postgres multi-tenant | Real SaaS scale | Ops weight; diverges from local SQLite early |
| **SQLite-per-tenant** | Max reuse of `internal/core`; simple deploy; enough for self-host + early hosted | Ops at very large tenant counts |

**Default (D-CN-06):** **SQLite-per-tenant** until proven need for Postgres. Hosted path may introduce Postgres later without changing client protocol.

## 8. Decisions answered (“home always-on” and friends)

See also [06-gap-analysis-grill.md](06-gap-analysis-grill.md) §3.

| Former open question | Locked answer |
|----------------------|---------------|
| Relay docs-only vs binary MVP? | **Neither as primary.** Primary is `beart-server`. Docs-only Tailscale MVP cancelled as throwaway. |
| Home always-on OK? | **Clarified:** meant “must the home daemon stay online for cloud agents via relay?” **No as production assumption.** Prefer always-available server host. |
| Second laptop? | **Best UX path:** both devices are clients of `beart-server`. |
| Timeline? | **Irrelevant** — quality/security over schedule; build order only for delivery safety. |

## 9. Decision for implementers

- **Build toward Option G.**
- **Primary product epic:** BRT-75 (+ new children).
- **Build order** in [07](07-phased-implementation-plan.md) constructs the final system in safe stages — **not** a temporary architecture.
- **BRT-73** demoted to optional/non-critical.
- **Do not** start “relay MVP then rewrite server” work.
- Reliability fixes (BRT-91, BRT-93) remain valuable and may proceed in parallel.
