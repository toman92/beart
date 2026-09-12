# Testing, CI & Performance Budgets

> Decisions: D-27 (testing/CI/budgets).

## 1. Test strategy

### Go

- **Unit tests** (`*_test.go`) for core logic in `internal/core`:
  - state machine (every transition in the matrix; blocker check on enter active/done;
    forbidden done→backlog; reopen)
  - cycle detection incl. cross-project edges + depth cap (`E_DEPENDENCY_DEPTH`)
  - bidirectional rollups (upward complete, downward reopen, downward start cascade;
    max depth enforcement; same-project enforcement)
  - HMAC chain verify (clean; detects tampered row; detects broken linkage; genesis)
  - validation (lengths/enums/UUID/date format/existence ordering)
  - sequence allocation (gap-tolerant, no reuse, `UNIQUE(project_id, sequence_number)`
    safety net)
  - capability checks (allow-list prefix match; deny wins; user = `["*"]`)
  - optimistic version (`E_CONFLICT`) + idempotency cache hit/miss/TTL/expiry
- **Integration tests** over a **real UDS**: spawn `beartd` in a temp dir with a temp
  data.db, drive a Go `internal/client` client, assert end-to-end: auth handshake
  (success + failure + protocol-version mismatch), pagination (cursor stability under
  concurrent inserts), notifications (subscribe + receive + backpressure drop + lag),
  error envelopes (each `E_*`), optimistic conflict, idempotency.
- **Golden tests**: canonical audit-JSON (the exact `canonical_json(activity_fields)`
  bytes that feed the HMAC — must be stable forever), and expected error envelopes
  (code + data shape) per `E_*`.
- **Fuzz / property tests** (`go test -fuzz`):
  - **Cycle detection never misses a cycle** under random DAG mutations (insert random
    edges; assert no cycle is ever committed; assert `E_CYCLE_DETECTED` when one would
    form).
  - **JSON-RPC framing survives** truncated, oversized (just under/over 4 MiB),
    malformed, and zero-length frames **without panic or memory blowup**.
  - **The audit chain verifies** after arbitrary valid mutation sequences and
    **detects tampering** (flip a byte in a `current_hash` → verify reports the broken
    link).
  - **Pagination is stable**: random concurrent inserts during pagination never skip or
    duplicate rows.

### Rust (TUI)

- `cargo test` for `tui/client` (UDS client + framing + session.hello).
- **insta** snapshot tests for TUI rendering (each view + the command palette + an
  activity-feed row + a notification toast) — guards against layout regressions.
- Round-trip integration tests guarding `tui/proto` drift vs `internal/proto` (a Go test
  that round-trips request/response structs through the Rust mirror).

### MCP server

- Tool `inputSchema` matches `internal/proto` (a test compiles both + diffs).
- Error mapping: business errors → `isError=true` structured content; fatal → JSON-RPC
  error.
- Pagination cursor pass-through (daemon cursor ↔ MCP `nextCursor` 1:1).
- Capability denial mapping (`E_CAPABILITY_DENIED`).

## 2. What to run locally (no GitHub Actions right now)

There is **no** GitHub Actions CI on this repo at the moment. Use the commands in
[AGENTS.md](../AGENTS.md) and [development.md](development.md):

- Lint: `gofmt`, `go vet`, `staticcheck`, `gosec`, `govulncheck`, `cargo fmt` / `clippy`
- Test: `go test ./...`, time-bounded fuzz targets, `cargo test`
- Build: static `go build` for linux/amd64 + arm64; `cargo build --release`
- Budgets: `go test -bench` under `./internal/core/` (see table below)
- Optional load: `go test -tags=load … ./test/`

Re-adding hosted CI is tracked separately (see BRT-120 / BRT-121).

## 3. Performance & footprint budgets

**Scope:** these numbers apply to **personal `beartd`** talking over a **local Unix
socket** (and to in-process core microbenchmarks). They are **not** SLAs for
`beart-server` over TLS, Tailscale/WAN RTT, Raspberry Pi SD-card storage, or NFS.
Connected-mode operators should read [self-host.md](self-host.md) § Performance &
limits and [self-host-raspberry-pi.md](self-host-raspberry-pi.md).

Baseline dataset for load/nightly work: a fixture DB with ~10k issues, ~50k
activities, ~5 projects, ~20 labels (regenerated deterministically).

| Metric | Budget | Enforced how |
|--------|--------|--------------|
| Core DB open | < 200 ms | Local `BenchmarkDBOpen` |
| Indexed issue get | < 20 ms | Local `BenchmarkIssueGet` |
| FTS5 search | < 100 ms | Local `BenchmarkFTSSearch` |
| Mutation create / update_state (+ audit) | < 50 ms | Local `BenchmarkIssueCreate` / `BenchmarkIssueUpdateState` |
| Daemon idle RSS | < 30 MB | Target (not automated today) |
| Daemon cold start (incl. migration) | < 200 ms | Target (not automated today) |
| Binary size (daemon) | < 15 MB | Target (not automated today) |
| TUI cold start | < 150 ms | Target (not automated today) |
| Concurrency | >= 32 conns w/o p99 degradation | Optional load test (`-tags=load`) |

Run the core microbenchmarks locally and treat overruns as failures before you merge.
RSS / binary size / TUI cold-start / full end-to-end p99 remain documented targets.

## 4. Load test (optional)

- Too slow for every commit. Run when you care about sustained multi-agent load:
  `go test -tags=load -count=1 -timeout=15m ./test/ -v`
- Spawns the daemon + N simulated agent clients (e.g. 32) doing a mixed read/write
  workload (list, get, create, update_state, add_dependency, search) for a fixed
  duration (e.g. 10 min).
- Asserts: no panics, no chain corruption, p99 budgets held, no notification drops beyond
  the documented backpressure, writer goroutine never deadlocks, WAL grows bounded +
  checkpoints.
- Reports: throughput, p50/p99/p999 latencies, RSS over time, WAL size, any errors.
- This validates the writer-goroutine + read-pool design under sustained multi-agent
  load (D-05) and the SQLite single-writer ceiling (known scaling limit).

## 5. Test data & fixtures

- Deterministic fixture DB generator (seeded) so budget numbers are comparable across
  runs.
- Integration/fuzz tests use temp dirs (`t.TempDir()`) + ephemeral sockets so they can
  run in parallel without collision.
- Never touch the user's real `~/.local/share/local-tracker/data.db`.
