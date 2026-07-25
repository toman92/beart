# 04 — Performance & lightweight constraints

> Parent: **BRT-92**. Budgets from D-27 / `docs/testing.md` remain binding for personal `beartd`.
> **Revision 2:** connected mode adds server budgets; still no security cuts for speed.

## 1. Existing budgets (must not regress — personal daemon)

| Metric | Budget |
|--------|--------|
| Daemon idle RSS | < 30 MB |
| Cold start (incl. migration) | < 200 ms |
| p99 indexed issue get | < 20 ms |
| p99 FTS5 search | < 100 ms |
| p99 mutation + audit append | < 50 ms |
| Daemon binary size | < 15 MB |
| TUI cold start | < 150 ms |
| Concurrent agent connections | ≥ 32 without p99 degradation |

Cloud features that force permanent personal-daemon budget misses are **out of bounds**.

## 2. What stays local (lightweight principle)

| Concern | Personal mode | Connected mode |
|---------|---------------|----------------|
| Canonical SQLite + writer | On user machine | On `beart-server` host |
| HMAC key | On writer host | On server host |
| TUI rendering | Always local | Always local |
| Full-text index | On writer host | On server (remote search OK) |
| systemd AF_UNIX sandbox | `beartd` yes | N/A for server unit (different sandbox profile) |

Connected mode is **opt-in**. Personal mode idle-zero regarding network.

## 3. Offline-first requirements

1. Personal CRUD/search/audit verify work with **network down**.
2. Enabling server mode must not require phone-home license server.
3. `beart upgrade check` remains off-by-default (D-26).
4. Failure when server unreachable: **connected clients error cleanly**; personal local datasets still work.

## 4. Connected-mode performance targets

| Operation | Target | Notes |
|-----------|--------|-------|
| TLS dial + `session.hello` (LAN / same-region) | p99 < 100 ms | Includes handshake |
| TLS round-trip overhead vs personal UDS (LAN) | p99 add < 30 ms | Framing unchanged; ~≤2× get/list OK |
| WAN cloud-agent mutation | Document p50/p99; no unbounded retries hanging MCP | Align with MCP resilience |
| Mutation + audit on server host | Same core writer budgets | Network RTT additive for clients |
| Reconnect | < 2 s to healthy | Align with `docs/mcp.md` |
| Offsite backup push (BRT-36) | Async; never block writer path | After integrity gate |
| Large project list | Same pagination (50/200) | No unbounded dumps |
| Server idle RSS (single tenant) | Prefer < 50–64 MB | Soft; measure and lock later |
| Server binary size | Prefer < 20 MB static | Soft target |

**BRT-99:** attribution + protocol checks live in `internal/server` TLS tests. Capture absolute
TLS-vs-UDS p99 with `go test -bench` on deploy hardware; never regress personal UDS budgets.

Large projects (100k issues): existing indexes + pagination; **do not** full-DB sync over MCP.

## 5. Footprint of new components

| Component | Footprint rule |
|-----------|----------------|
| `beart-server` | Separate binary; not linked into personal `beartd`; static Go preferred |
| Client TLS dial | In existing clients; negligible when unused |
| restic/rclone | **External** binaries; shell out; do not vendor into daemon |
| Demoted optional relay | If ever built: optional; zero RSS when unused — **not** on critical path |

## 6. Performance anti-patterns

- Polling entire issue tables from cloud agents every turn.
- Embedding full DB in object storage as “live sync.”
- Running CRDT merge on every keystroke.
- Opening Postgres in personal `beartd` “just in case.”
- Holding writer lock during restic upload.
- Shipping a “temporary” relay product that doubles long-term maintenance.

## 7. Test strategy additions

- Benchmark personal UDS vs TLS-to-server p99 mutation.
- Chaos: kill server mid-request → MCP reconnect; personal local unaffected.
- Load: N remote agents within connection cap.
- Security tests from [03](03-security-model.md) §10 run in CI for server path.
- Budgets CI gate continues to fail on personal daemon RSS/binary size.

See phased plan for concrete test tasks.
