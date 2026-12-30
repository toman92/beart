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

## 2. GitHub Actions CI

Hosted CI lives in [`.github/workflows/ci.yml`](../.github/workflows/ci.yml). It runs on
pull requests and pushes to `master`. The workflow is two jobs so a private-repo
Actions quota stays small:

| Job | What it runs |
|-----|----------------|
| `lint-and-test` | `gofmt`, `go vet`, `staticcheck`, `gosec`, `govulncheck`, `cargo fmt`, `cargo clippy`, `go test ./... -count=1 -timeout 120s`, `cargo test`, and `TestPerfBudgets` |
| `footprint` | `./scripts/ci/footprint.sh` (binary size, idle RSS, TUI cold start) |

Go and Cargo dependencies are cached. CI uses Go 1.26.x so `govulncheck` sees a
patched standard library; `go.mod` still declares the language minimum.

The same commands run locally. See [AGENTS.md](../AGENTS.md).

```bash
# Lint + tests (same as the lint-and-test job)
gofmt -l .
go vet ./...
staticcheck ./...
gosec -quiet -exclude=G115 ./...
govulncheck ./...
cargo fmt --check
cargo clippy -- -D warnings
go test ./... -count=1 -timeout 120s
cargo test
go test ./internal/core/ -run TestPerfBudgets -count=1 -timeout 120s

# Footprint checks (same as the footprint job)
./scripts/ci/footprint.sh
```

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
| Core DB open | < 200 ms | `TestPerfBudgets` / `BenchmarkDBOpen` |
| Indexed issue get | < 20 ms | `TestPerfBudgets` / `BenchmarkIssueGet` |
| FTS5 search | < 100 ms | `TestPerfBudgets` / `BenchmarkFTSSearch` |
| Mutation create / update_state (+ audit) | < 50 ms | `TestPerfBudgets` / `BenchmarkIssueCreate` / `BenchmarkIssueUpdateState` |
| Daemon idle RSS | < 30 MB | `scripts/ci/measure-idle-rss.sh` (warning until strict mode) |
| Daemon cold start (incl. migration) | < 200 ms | Target (not automated today) |
| Binary size (daemon) | < 15 MB | `scripts/ci/check-binary-size.sh` (**hard gate**, 15,000,000 bytes) |
| TUI cold start | < 150 ms | `scripts/ci/measure-tui-cold-start.py` (warning until strict mode) |
| Concurrency | >= 32 conns w/o p99 degradation | Optional load test (`-tags=load`) |

### Footprint scripts

`./scripts/ci/footprint.sh` is the local and CI entry point:

1. Builds static `beartd` with the [AGENTS.md](../AGENTS.md) flags for `linux/amd64`
   and `linux/arm64`. Either binary that is not under **15,000,000 bytes** fails
   the job. Sizes are printed.
2. Starts that real `beartd` with a temporary `HOME`, config, data dir, and socket.
   It never reads or writes the caller's live Beart data. After the socket accepts
   connections and an idle wait, the script samples `VmRSS` from
   `/proc/<pid>/status` several times and reports the **max** and **median**
   against 30 MB (`30 × 1024 × 1024` bytes).
3. Builds release `beart-tui`, starts it in a pseudo-terminal against that daemon,
   and times launch to the first rendered frame. The reported number is the
   **median** of several runs, against 150 ms.

Binary size is a hard gate. Idle RSS and TUI cold start currently **warn**:
the job summary is annotated and the job still succeeds. Measurement failures
(daemon did not start, TUI never drew a frame) still fail the job.

To make RSS and TUI timing hard gates later:

```bash
FOOTPRINT_STRICT=1 ./scripts/ci/footprint.sh
```

In CI, set `FOOTPRINT_STRICT: "1"` on the `footprint` job in
`.github/workflows/ci.yml`.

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
