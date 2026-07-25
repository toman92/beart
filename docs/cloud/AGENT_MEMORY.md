# Agent memory — Cloud-native Beart

> **For implementing/coder agents.** Read before any cloud/server/sync work.
> Canonical planning index: `docs/cloud/README.md`
> Planning issue: **BRT-92**. Primary product epic: **BRT-75** (`beart-server`).
> Build order: `docs/cloud/07-phased-implementation-plan.md`. M0–M6 and M8 (token humans) largely shipped; M7 offsite = **BRT-36**; OIDC = **BRT-108**.

## Decisions (treat as law until user revises)

### Product / architecture (D-CN-*)

1. **D-CN-01 — Do it right first time.** No throwaway “relay MVP now, real cloud later.” Build order stages the **final** system only.
2. **D-CN-02 — No fragile home always-on as primary.** “Home always-on” meant: home `beartd` must stay online for relay-based cloud agents. Rejected as production assumption. Prefer durable `beart-server` host.
3. **D-CN-03 — Multi-device = best UX/security/performance.** Both devices are clients of the same server. Effort must not drive the decision.
4. **D-CN-04 — Timeline irrelevant.** Secure, performant, lightweight, easy — no security shortcuts.
5. **D-CN-05 — Offsite backup is durability, not live MCP.** BRT-36 complementary; does not replace server.
6. **D-CN-06 — Storage default: SQLite-per-tenant** for `beart-server`.
7. **D-CN-07 — Hosted (BRT-78) = same server binary later.** Design isolation now; don’t require SaaS day one.
8. **D-CN-08 — Relay-first / Tailscale-docs MVP cancelled** as the product architecture. BRT-73 demoted.
9. **D-CN-09 — Offsite backups include key material, encrypted**, for restore completeness.

### Standing (unchanged)

10. **Local-first forever** — no mandatory account/network for personal core features (D-31).
11. **Recommended architecture = Option G** — personal `beartd` + production `beart-server` for connected mode. Not SaaS-first; not CRDT; not Syncthing of `data.db`; not relay-first.
12. **One writer per dataset** — global HMAC chain assumes sole writer (D-04/D-05).
13. **Filesystem live sync is never a feature.**
14. **User/personal token never goes to cloud hosts** — mint dedicated agent actors.
15. **Keep personal `beartd` AF_UNIX-only** — network belongs on `beart-server` (or a demoted optional helper, not critical path).

## Invariants — do not break

| Invariant | Where |
|-----------|-------|
| Single-writer goroutine | `internal/core/writer.go` |
| Global HMAC append in same txn as mutation | `internal/core/audit.go` |
| Soft-delete preserves chain | D-29 |
| Capabilities enforced in writer process | `internal/ipc/conn.go`, `internal/proto/capabilities.go` |
| Perf budgets (personal) | `docs/testing.md` / D-27 |
| Protocol negotiation | `session.hello` / D-26 |
| Optimistic version + idempotency | D-28 |
| Tenant isolation (server) | Every RPC bound to authenticated tenant |

## File pointers

| Area | Paths |
|------|-------|
| Daemon open/backup/offsite | `internal/core/db.go`, `internal/daemon/backup.go`, `internal/daemon/offsite.go`, `internal/daemon/server.go` |
| IPC UDS | `internal/ipc/server.go`, `internal/client/conn.go` |
| Auth hello | `internal/ipc/session.go` |
| MCP dial | `internal/mcp/server.go` |
| Vision / ADR | `docs/decisions.md` D-31, `docs/superpowers/specs/2026-06-22-long-term-product-vision.md` |
| This plan | `docs/cloud/*`, `docs/superpowers/plans/2026-07-25-cloud-native.md` |
| Future server | `cmd/beart-server/` (to create), reuse `internal/core` |

## Gotchas

- `scripts/sync_tracker` is **label maintenance**, not product sync.
- `beart backup` triggers `daemon.backup` (BRT-93); optional `[offsite]` push is BRT-36.
- `search_issues` can E_INTERNAL on some FTS queries (**BRT-91** CRITICAL) — fix in parallel; do not revert unrelated WIP.
- systemd `RestrictAddressFamilies=AF_UNIX` on personal daemon — do not “fix” remote by opening `beartd` to TCP.
- README still says absolute “No cloud” — update only after user approves messaging.
- Restoring same backup on two running writers = unsupported.
- **Do not** resurrect Option C relay MVP as the plan.

## Issue keys quick map

| Key | Meaning |
|-----|---------|
| BRT-92 | Planning docs (this effort) |
| BRT-75 | **Primary** — `beart-server` / connected mode |
| BRT-91 | CRITICAL search FTS (parallel) |
| BRT-73 | **Demoted** — optional local expose (not architecture) |
| BRT-36 | Offsite backup |
| BRT-74 | Read replica (complementary) |
| BRT-76 | Peer bi-di federation (far) |
| BRT-78 | Official hosted (same binary; later) |
| BRT-93 | Fix `daemon.backup` RPC |
| BRT-94 | Unsafe multi-writer sync docs/doctor |
| BRT-95 | Client DialConfig seam |
| BRT-96, 98 | Cancelled relay shortcuts |
| BRT-97, 99, 100 | Rewritten toward server path (execute with BRT-75) |
| BRT-101 | Server TLS skeleton + SQLite-per-tenant |
| BRT-102 | Security acceptance suite (§10) |
| BRT-103 | Personal→server migration |
| BRT-104 | Secure Docker + systemd deploy |
| BRT-105 | Multi-human auth (bootstrap → OIDC) |

## When blocked

If MCP returns Not connected / Connection closed / repeated failures: follow `.cursor/rules/beart-critical-reliability.mdc` — stop feature work, file CRITICAL, fix core first. Do not interfere with in-flight CRITICAL fixes (e.g. BRT-91) when doing planning.
