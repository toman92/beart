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

## 2. CI pipeline (single, at repo root)

```yaml
# .github/workflows/ci.yml  (sketch)
jobs:
  lint:
    - gofmt -l, go vet, staticcheck, gosec, govulncheck
    - cargo fmt --check, cargo clippy -- -D warnings
  test:
    - go test ./... (unit + integration + golden)
    - go test -fuzz=FuzzCycleDetection ./internal/core (time-bounded)
    - go test -fuzz=FuzzFraming ./internal/ipc
    - go test -fuzz=FuzzAuditChain ./internal/core
    - cargo test (tui + insta)
  build:
    - GOFLAGS=-trimpath go build (static, linux/amd64 + linux/arm64)
    - cargo build --release (tui)
    - reproducible-build verification (build twice, compare sha256)
  budgets:
    - go test -run Benchmark -bench (perf budget gate — fails if exceeded)
    - daemon idle RSS + cold-start harness
    - TUI cold-start harness
  release: (on tag)
    - build signed static binaries + checksums + cosign + SLSA provenance
    - upload artifacts
```

- Lint + test + build + budgets run on every PR; release only on tags.
- Pin the Go + Rust toolchain versions in CI for reproducible builds (D-22, D-26).

## 3. Performance & footprint budgets (measurable, CI-enforced)

A benchmark suite (`testing.B` + Rust `criterion`) + a footprint gate that **FAILS the
build** if any budget is exceeded. Baseline dataset: a fixture DB with ~10k issues, ~50k
activities, ~5 projects, ~20 labels (regenerated deterministically).

| Metric | Budget | How measured |
|--------|--------|--------------|
| Daemon idle RSS | < 30 MB | `ps`/`getrusage` after 60s idle |
| Daemon cold start (incl. migration) | < 200 ms | harness: `beartd` start → `daemon.status` returns |
| p99 indexed issue lookup | < 20 ms | `get_issue` by id (index hit) |
| p99 FTS5 search | < 100 ms | `search.issues` over 10k-issue fixture |
| p99 mutation (incl. audit-chain append) | < 50 ms | `issue.update_state` end-to-end |
| Binary size (daemon) | < 15 MB | `ls -l` of static build |
| TUI cold start | < 150 ms | harness: `beart` → first frame rendered |
| Concurrency | >= 32 conns w/o p99 degradation | load harness |

The concurrency + p99 budgets are validated by the **nightly load test** (below), not
per-commit (too slow for PRs).

## 4. Nightly load test

- **Not per-commit** (too slow). Runs nightly on the main branch.
- Spawns the daemon + N simulated agent clients (e.g. 32) doing a mixed read/write
  workload (list, get, create, update_state, add_dependency, search) for a fixed
  duration (e.g. 10 min).
- Asserts: no panics, no chain corruption, p99 budgets held, no notification drops beyond
  the documented backpressure, writer goroutine never deadlocks, WAL grows bounded +
  checkpoints.
- Reports: throughput, p50/p99/p999 latencies, RSS over time, WAL size, any errors.
- This validates the writer-goroutine + read-pool design under sustained multi-agent
  load (D-05) and the SQLite single-writer ceiling (open risk — `roadmap.md`).

## 5. Test data & fixtures

- Deterministic fixture DB generator (seeded) so budget numbers are comparable across
  runs.
- Integration/fuzz tests use temp dirs (`t.TempDir()`) + ephemeral sockets so they can
  run in parallel without collision.
- Never touch the user's real `~/.local/share/local-tracker/data.db`.
