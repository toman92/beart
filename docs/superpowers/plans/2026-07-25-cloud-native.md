# Cloud-native Beart (Option G — beart-server) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship production-grade multi-device and cloud-agent access via `beart-server` (sole remote writer over TLS), while personal local `beartd` remains complete offline — with no throwaway relay architecture.

**Architecture:** Option G — personal mode (`beartd` + UDS) + connected mode (`beart-server` + TLS + SQLite-per-tenant). Same JSON-RPC/capabilities/tokens. See `docs/cloud/02-architecture-options.md`.

**Tech Stack:** Go (`beartd`, `beart`, `beart-mcp`, new `beart-server`), existing framing + `session.hello`, TLS 1.3, optional restic/rclone (BRT-36).

## Global Constraints

- Local-first personal mode: core features work offline with no account (D-31).
- One writer per dataset; never Syncthing `data.db`.
- User/personal token never shipped to cloud MCP hosts.
- Keep personal `beartd` systemd unit `AF_UNIX`-only.
- **D-CN-01:** Build order stages the final system — no temporary relay product.
- **D-CN-02:** Do not depend on sleeping home PC for cloud agents.
- Do not start M2+ connected-mode code until user approves revised `docs/cloud/`.
- Fix CRITICAL BRT-91 in parallel; do not revert/interfere with that WIP.
- Perf budgets in `docs/testing.md` remain binding for personal `beartd`.
- Security acceptance criteria in `docs/cloud/03-security-model.md` §10 are mandatory before calling connected mode done.
- Do not commit unless user asks (Beart workflow).

## File map (expected)

| File | Responsibility |
|------|----------------|
| `internal/client/conn.go` | Dial abstraction (unix + TLS) |
| `internal/mcp/server.go` | Env: socket and/or `BEART_REMOTE` |
| `internal/ipc/server.go` | Remain UDS listen for personal beartd |
| `cmd/beart-server/` | TLS server sole writer |
| `internal/server/` (or similar) | Server listen, tenant DB open, sandbox |
| `docs/mcp.md`, `docs/usage.md` | Connected-mode + cloud agent setup |
| `docs/cloud/*` | Planning — update if decisions change |
| `internal/core` | Shared mutations/search; BRT-91 FTS fix |
| `internal/proto/methods.go` + daemon handlers | `daemon.backup` RPC |

---

### Task 1: Fix CRITICAL search_issues FTS (BRT-91) — parallel OK

**Files:**
- Modify: `internal/core/` search/FTS query path
- Test: `internal/core/*_test.go`
- Issue: BRT-91

**Interfaces:**
- Consumes: existing Search / FTS MATCH API
- Produces: hyphenated / OR queries return empty or hits, never `E_INTERNAL`

- [ ] **Step 1: Reproduce** hyphenated/`device` FTS failure
- [ ] **Step 2: Write failing regression test**
- [ ] **Step 3: Run — expect FAIL**
- [ ] **Step 4: Fix FTS escaping/tokenization**
- [ ] **Step 5: Run — expect PASS; move BRT-91 to review**

Run: `go test ./internal/core/ -count=1 -timeout 60s`

---

### Task 2: Fix daemon.backup RPC (BRT-93)

**Files:**
- Modify: `internal/proto/methods.go`, daemon handler registration, backup wiring
- Test: integration over UDS
- Issue: BRT-93

- [ ] **Step 1: Failing integration test** for `daemon.backup`
- [ ] **Step 2: Register method + handler**
- [ ] **Step 3: `beart backup` succeeds with daemon up**
- [ ] **Step 4: Move BRT-93 to review**

---

### Task 3: Doctor / docs — unsafe multi-writer sync (BRT-94)

**Files:**
- Modify: `docs/usage.md`, `docs/ops.md`, optional doctor
- Issue: BRT-94

- [ ] **Step 1: Document** Syncthing/`data.db` sync unsupported
- [ ] **Step 2: Optional doctor hint**
- [ ] **Step 3: Move BRT-94 to review**

---

### Task 4: Client dial seam (BRT-95)

**Files:**
- Modify: `internal/client/conn.go`, MCP/CLI callers
- Issue: BRT-95

**Interfaces:**
- Produces: `Dial(ctx, DialConfig) (net.Conn, error)` with `Network` (`unix`|`tls`) + address + TLS config

- [ ] **Step 1: Introduce DialConfig; unix behavior identical**
- [ ] **Step 2: Route MCP/CLI through DialConfig**
- [ ] **Step 3: `go test ./internal/client/ ./internal/mcp/ ./... -count=1 -timeout 120s`**
- [ ] **Step 4: Move BRT-95 to review**

---

### Task 5: beart-server TLS skeleton + agent hello (BRT-75 child)

**Files:**
- Create: `cmd/beart-server/`, `internal/server/`
- Reuse: `internal/core`, framing, session.hello
- Issue: new child under BRT-75

**Interfaces:**
- Produces: TLS listener accepting framed JSON-RPC; sole writer; SQLite-per-tenant open
- Consumes: DialConfig TLS from Task 4

- [ ] **Step 1: Failing integration test** — TLS client `session.hello` + `issue.create`
- [ ] **Step 2: Minimal server** — TLS, one tenant DB, capability enforcement
- [ ] **Step 3: Audit actor_id** correct for agent token
- [ ] **Step 4: Personal beartd still AF_UNIX-only**
- [ ] **Step 5: Move issue to review**

---

### Task 6: Security acceptance suite (BRT-75 child)

**Files:**
- Create: server security tests covering `docs/cloud/03-security-model.md` §10
- Issue: new child under BRT-75

- [ ] **Step 1: Tests for** no cleartext; revoke; deny-set; tenant isolation fixture; refuse plaintext listen
- [ ] **Step 2: Rate limit remote connections**
- [ ] **Step 3: All §10 items checked or explicitly deferred with issue**
- [ ] **Step 4: Move to review**

---

### Task 7: Personal → server migration (BRT-75 child)

**Files:**
- Create: export/import or `beart server promote` path
- Issue: new child under BRT-75

- [ ] **Step 1: Spec audit-chain semantics** for promote (document in issue + docs)
- [ ] **Step 2: Implement export/import** without two-writer hazard
- [ ] **Step 3: Integration test** round-trip subset of issues/comments/labels
- [ ] **Step 4: Move to review**

---

### Task 8: Cloud agent + multi-device UX (rewritten BRT-97 + guide)

**Files:**
- Modify: `docs/mcp.md`, `docs/usage.md`
- Optionally: `beart mcp config --remote`
- Issues: BRT-97 (rewritten) + guide child

- [ ] **Step 1: Document** server deploy + `agent add cursor-cloud` + revoke
- [ ] **Step 2: Second-laptop** connected-mode guide
- [ ] **Step 3: MCP config** emits `BEART_REMOTE` + agent token shape
- [ ] **Step 4: Move to review**

---

### Task 9: Connected-mode integration + degrade tests (rewritten BRT-99/100)

**Files:**
- Create: `test/server_integration_test.go` (or under `internal/server`)
- Issues: BRT-99, BRT-100 (rewritten)

- [ ] **Step 1: Mutation via TLS** attributes correct actor_id
- [ ] **Step 2: Kill server mid-request** → clean error; personal UDS still works
- [ ] **Step 3: Move to review**

---

### Task 10: Easy deploy — Docker + systemd (BRT-75 child)

**Files:**
- Create: `deploy/docker-compose.yml`, `deploy/systemd/beart-server.service`
- Issue: new child under BRT-75

- [ ] **Step 1: Secure-by-default compose** (TLS required)
- [ ] **Step 2: systemd unit** with least privilege
- [ ] **Step 3: Docs link from usage**
- [ ] **Step 4: Move to review**

---

### Task 11: Offsite backup (BRT-36) — after M0; ideally after server backup hooks

**Files:**
- Modify: config schema, backup post-success hook
- Issue: BRT-36

- [ ] **Step 1: `[offsite]` opt-in**
- [ ] **Step 2: After verified backup, restic/rclone**
- [ ] **Step 3: Include encrypted key material per D-CN-09**
- [ ] **Step 4: Never hold writer lock during upload**
- [ ] **Step 5: Move to review**

---

## Cancelled / do-not-implement (former relay MVP)

| Issue | Status |
|-------|--------|
| BRT-96 Tailscale/SSH docs-only decision gate | Cancelled (D-CN-08) |
| BRT-98 `beart-relay` as MVP path | Cancelled as primary; do not build as throwaway |
| BRT-73 as near-term architecture epic | Demoted — optional niche only after server |

## Spec coverage check

| Spec requirement | Task |
|------------------|------|
| Cloud agents reach Beart (production) | 5–9 |
| Multi-device best UX | 5, 8 |
| No mandatory SaaS | Global |
| Sole writer / audit intact | 5–7, 9 |
| Offline personal | Global + 9 |
| Security checklist | 6 |
| Migration | 7 |
| Easy deploy | 10 |
| Offsite durability | 11 |
| Search reliability | 1 |
| No throwaway relay | Cancelled section |

## Placeholder scan

No TBD architecture gates remain; residual preferences in `docs/cloud/06-gap-analysis-grill.md` §4 have defaults.

## Execution handoff

Plan complete and saved to `docs/superpowers/plans/2026-07-25-cloud-native.md`.

**Do not execute** connected-mode tasks until user approves revised `docs/cloud/`.

When approved, recommended execution: **Subagent-Driven** starting Task 1 (BRT-91, if not already done) then Task 2–4, then Task 5 (`beart-server` skeleton).
