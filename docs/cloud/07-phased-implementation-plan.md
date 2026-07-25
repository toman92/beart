# 07 — Phased implementation plan (build order)

> Parent: **BRT-92**. Detailed tasks: `docs/superpowers/plans/2026-07-25-cloud-native.md`.
> **This is a build order for the final Option G system — not a throwaway MVP plan.**
> **Status:** M0–M7 and M8 (token humans) implemented; epic **BRT-75** in review. Remaining: OIDC (**BRT-108**), far M9.

## Build order vs throwaway MVP

| | Build order (allowed) | Throwaway MVP (forbidden) |
|--|----------------------|---------------------------|
| Meaning | Construct the **same** final architecture in safe stages | Ship a temporary architecture knowing it will be discarded |
| Example | Dial seam → shared core packaging → `beart-server` TLS → migrate → cloud agent UX | “Docs-only Tailscale to home laptop now; rewrite to server later” |
| Rule | Each milestone is a permanent part of Option G (or a pure reliability fix) | D-CN-01 forbids temporary product architecture |

## Milestone overview

```
M0 Reliability gates
        │
        ▼
M1 Client dial seam (unix + TLS-ready)
        │
        ▼
M2 Shared core / server skeleton (TLS + sole writer + SQLite-per-tenant)
        │
        ▼
M3 Security hardening (authz, isolation, doctor, acceptance tests)
        │
        ▼
M4 Migration personal → server + backups
        │
        ▼
M5 Cloud agent + multi-device UX (docs, tokens, MCP config)
        │
        ├──────────────────────────────────────┐
        ▼                                      ▼
M6 Easy deploy (Docker/systemd)     M7 Offsite backup (BRT-36) parallelizable after M0/M4
        │
        ▼
M8 Multi-human auth (password → OIDC)
        │
        ▼
M9 Hosted-ready polish (BRT-78 design complete; ops later)
```

Demoted: home-PC relay epic (BRT-73) — **not** on this critical path.

## M0 — Reliability gates

| Work | Issue | Acceptance |
|------|-------|------------|
| Fix FTS `search_issues` | **BRT-91** | Hyphenated/OR queries no longer E_INTERNAL (parallel OK) |
| Fix `daemon.backup` RPC or CLI | **BRT-93** | `beart backup` works end-to-end |
| Doctor warns against multi-writer sync | **BRT-94** | Doc + optional doctor hint |

**Exit:** MCP/CLI reliable; backups triggerable. Does not implement connected mode yet.

## M1 — Transport seam (permanent)

| Work | Issue | Acceptance |
|------|-------|------------|
| Abstract client dial (unix + TLS config shape) | **BRT-95** | CLI/MCP/TUI pass; unix default identical; TLS dial stub or interface ready for server |

**Exit:** Callers ready for `BEART_REMOTE` without rewrite.

## M2 — `beart-server` skeleton (primary product)

| Work | Issue | Acceptance |
|------|-------|------------|
| Server binary + TLS listen + session.hello | **BRT-101** | Same JSON-RPC surface; sole writer; SQLite-per-tenant |
| Package shared `internal/core` for dual deploy | **BRT-101** | No forked business logic |

**Exit:** Remote client can create/list issues against server over TLS with agent token.

## M3 — Security hardening (non-negotiable before “ready”)

| Work | Issue | Acceptance |
|------|-------|------------|
| Full §10 security checklist from [03](03-security-model.md) | **BRT-102** | CI tests for isolation, revoke, no cleartext, no WAN on personal daemon |
| Rate limits / connection caps for remote | **BRT-102** | Documented defaults |

**Exit:** Security acceptance criteria checked off.

## M4 — Migration & server backup

| Work | Issue | Acceptance |
|------|-------|------------|
| Logical export/import or promote | **BRT-103** | Personal → server without two-writer hazard; audit semantics documented |
| Server backup/restore hooks | **BRT-103** (+ BRT-36 later) | Encrypted path compatible with offsite |

**Exit:** Existing Beart users can move to connected mode safely.

## M5 — Cloud agent + multi-device UX

| Work | Issue | Acceptance |
|------|-------|------------|
| Token mint/revoke UX for server agents | **BRT-97** | Dedicated cloud agent; docs |
| Integration + degrade tests | **BRT-99**, **BRT-100** | Mutation+audit; server down → clean errors; personal OK |

**Exit:** Cursor cloud agent and second laptop both use Beart via server — no Linear required.

## M6 — Easy deploy

| Work | Issue | Acceptance |
|------|-------|------------|
| Docker Compose + systemd units | **BRT-104** | Secure defaults; TLS; durable-host docs |

**Exit:** One secure happy-path install.

## M7 — Offsite backup (durability)

| Work | Issue | Acceptance |
|------|-------|------------|
| `[offsite]` + restic/rclone | **BRT-36** | Opt-in; after integrity+chain verify; encrypted; includes key material per D-CN-09; push outside writer lock |

## M8 — Multi-human auth

| Work | Issue | Acceptance |
|------|-------|------------|
| Bootstrap admin + human actors | **BRT-105** | Beyond single admin agent — **done** (token humans) |
| OIDC (later within M8) | **BRT-108** | Optional IdP follow-on |

## M9 — Hosted-ready / far

- BRT-78 official hosted = operate same server
- BRT-74 read replica if needed
- BRT-76 only if peer multi-writer becomes a real requirement
- BRT-73 optional local expose — only if still desired after server ships

## Dependencies

```
BRT-91 (parallel) ──┐
BRT-93 ─────────────┼──▶ M1 (BRT-95) ──▶ M2 (BRT-101) ──▶ M3 (BRT-102) ──▶ M4–M6
BRT-94 ─────────────┘         │                              │
                              ├──▶ M5 (BRT-97, 99, 100)       ├──▶ M8 (BRT-105)
BRT-36 (M7) ◀──── after M0; ideally after M4 backup hooks
BRT-73 ◀──── demoted; not blocking
BRT-78 ◀──── design constraints from M2–M3; ops later
```

## Test strategy (cross-cutting)

- Unit: dial interface; token path; tenant binding.
- Integration: temp server + TLS client mutation + audit actor.
- Security: §10 checklist automated where possible.
- Chaos: drop connection mid-RPC; revoke mid-session.
- Perf: p99 mutation via TLS within budget; personal daemon budgets unchanged.
- Fuzz: framing on TLS path.

## Milestone status (2026-07-26)

| Milestone | Status |
|-----------|--------|
| M0–M6 | **Shipped** (BRT-91/93–95, 101–104, 97/99/100) |
| M7 offsite | **Shipped** (BRT-36) |
| M8 token humans | **Shipped** (BRT-105); OIDC = BRT-108 backlog |
| M9 hosted / replica / bi-di | **Deferred** (BRT-78 / 74 / 76) |

User verification still open: **BRT-106** (doctor TLS) and epic **BRT-75** close.
