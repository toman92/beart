# Architecture Decisions (Locked)

This is the authoritative ADR-style record of every architectural decision reached during
the design grilling. Each decision has an ID, status (LOCKED), context, decision, and
consequences. All other docs elaborate these. **If any other doc conflicts with this
file, this file wins.**

Status legend: **LOCKED** = decided for v1, do not revisit without an explicit re-scope.

---

## D-01 — Process topology & lifecycle  · LOCKED

**Context.** The sketch assumed a Go daemon + Rust UI + MCP clients over UDS but never
specified daemon vs embedded core, whether the daemon itself speaks MCP, or who
starts/supervises/discovers it. For a single-user local SQLite app the daemon is a
non-trivial choice.

**Decision.** Three-process model with systemd socket activation:
1. **Go daemon** (`beartd`) as a systemd **user** unit that owns the UDS fd + SQLite +
   all invariants; zero footprint when idle; supervised/auto-restarted.
2. **Rust TUI** (`beart`) as a thin UDS client.
3. **MCP server** (`beart-mcp`) as a small stdio process the MCP host spawns per
   session that dials the fixed UDS path (triggering activation if the daemon is down).

**Consequences.** Daemon stays generic (no MCP-spec coupling); clean separation; low
footprint; robust supervision. Depends on systemd (standard on modern Linux);
client-spawn fallback is a roadmap nicety. See `architecture.md`.

**Update (2026-06):** Socket activation was removed. `beartd` binds
`$XDG_RUNTIME_DIR/local-tracker/core.sock` directly when the service starts. Upgrade and
install scripts disable legacy `beart-daemon.socket`.

---

## D-02 — Actor identity & authorization  · LOCKED

**Context.** The sketch's `actor IN ('user','agent')` cannot tell *which* agent did what
— fatal for a tool "heavily used by AI agents" with a "cryptographically audited"
history. Single-user local machine; UDS owned by the user (0600); network attackers out
of scope. Real threats: buggy/rogue agent, data corruption, audit tampering.

**Decision.** Per-agent API tokens + capabilities:
- Each agent has its own token + capability set, minted via `beart agent add`.
- `actors` table holds per-agent identity; audit records both `actor` (type) and
  `actor_id` (who) for precise attribution.
- Capability policy keyed on actor type: agents may create/update issues, link deps,
  change state — but **not** delete projects, hard-delete issues, or rewrite audit
  history; the `user` actor is unrestricted.

**Consequences.** Strong attribution + revocation (disable row). More setup overhead
than self-declared identity. See `security.md`.

---

## D-03 — Auth handshake & user escalation  · LOCKED

**Context.** UI + every MCP server run as the same OS user, so UDS 0600 cannot
distinguish them. If "no token = user", a rogue agent skipping its token gets full user
privileges, defeating the capability model.

**Decision.** **Every** connection authenticates as its first frame (`session.hello`
carrying a token; no other methods honored until it succeeds). First-run creates a
single `user` token in `config.toml` (0600) — unrestricted. Each agent gets its own token
via `beart agent add`, printed **once**, stored as **SHA-256** hash (high-entropy tokens
→ fast hash is fine; no Argon2). Tokens: 32-byte crypto/rand, formatted
`bt_<base64url>`. Revocation = disable the actor row. UDS 0600 + OS user is the only
real authentication boundary.

**Consequences.** Prevents agent→user escalation; clean per-agent attribution +
revocation. Minor first-run friction. Roadmap: per-agent real auth + revocation UI. See
`protocol.md`, `security.md`.

---

## D-04 — Audit chain crypto design  · LOCKED

**Context.** The sketch said "cryptographically audited" but never specified algorithm,
genesis anchor, chain granularity, or tamper detection. On a local box an attacker with
full filesystem access can rewrite DB rows AND any secret in config.

**Decision.**
1. **Honest threat model** — tamper-evident against DB-row-level edits + accidental
   corruption/torn writes; **not** against full-filesystem compromise (documented).
   Roadmap: out-of-DB anchor + Ed25519 signatures for exportable verifiable logs.
2. **HMAC-SHA256 GLOBAL chain** (single append-only log across all issues AND system
   events): `current_hash = HMAC(key, prev_hash || canonical_json(activity_fields))`;
   `prev_hash = previous activity.current_hash`; genesis = `HMAC(key, "genesis"||install_id)`.
   `install_id` + HMAC key generated at first-run, stored in config 0600 (libsecret/keyring
   if available, file fallback).
3. **Canonical JSON**: fixed field order, no whitespace, UTC ISO-8601 timestamps.
4. **`beart audit verify`** walks the chain, recomputes HMACs, reports the first broken
   link + affected issues.

**Consequences.** Strong cross-issue tamper-evidence; fine because the daemon is a single
serialized writer. See `audit-and-deletion.md`.

---

## D-05 — Daemon concurrency model  · LOCKED

**Context.** The global HMAC chain, per-project sequence allocation, and the recursive
cycle-detection + dependency insert all require atomicity — two concurrent writers would
corrupt the chain or create duplicate keys.

**Decision.** **Single-writer goroutine + WAL read pool.**
1. One writer goroutine owns a dedicated write connection; all mutations are funneled to
   it via a request+reply channel, each executed as **one transaction** — so chain-head
   read + activity insert + HMAC compute, sequence allocation, and cycle-check +
   dependency insert are all atomic and race-free.
2. Reads run concurrently against a read-only connection pool (WAL = snapshot
   isolation; readers never block the writer and vice-versa).
3. Each client connection = a goroutine handling its JSON-RPC stream; reads hit the
   pool, writes post to the writer goroutine.

**Consequences.** Production-grade, race-free, efficient under multi-agent load; more
code than a naive mutex. See `architecture.md`.

---

## D-06 — Identifiers & timestamps  · LOCKED

**Context.** The sketch used UUID v4 (random → B-tree fragmentation + WAL churn) and
second-precision TEXT timestamps via SQLite `strftime` (sub-second collisions; can't do
millis).

**Decision.**
1. **UUID v7** for ALL PKs — time-ordered, append-friendly PK B-tree, free chronological
   ordering; still 36-char TEXT so `CHECK(length(id)==36)` is unchanged. Generated in Go
   (crypto/rand + unix-time), never via SQLite.
2. Timestamps as **TEXT ISO-8601 UTC with millisecond precision**, generated by the Go
   daemon (not SQLite strftime): `2026-06-20T19:21:54.123Z`. Lexicographic sort works;
   millis cuts collisions to near-zero.
3. Add `updated_at` to issues (and other mutable entities) — cheap denormalized cache
   for "last modified" ordering, sync, and MCP list calls; the audit trail still records
   precise field-level diffs.
4. Strict ordering never relies on `created_at` alone — use UUID v7 or sequence for
   tie-breaking.

**Consequences.** Better perf, ordering, readability. See `schema.md`.

---

## D-07 — Sequence & key allocation  · LOCKED

**Context.** The sketch had `sequence_number` + `issue_key` (e.g. ENG-104) but no
minting strategy, gap/reuse policy, or concurrency handling.

**Decision.** Per-project, gap-tolerant, monotonic.
1. Allocate inside the write transaction:
   `SELECT COALESCE(MAX(sequence_number),0)+1 FROM issues WHERE project_id=?` — O(log n)
   via an index on `(project_id, sequence_number)`; atomic because the writer is
   serialized.
2. `issue_key = <identifier>-<sequence_number>` (e.g. ENG-104), stored UNIQUE globally.
3. **No padding** (ENG-104, not ENG-000104) — `issue_key` is display/lookup only;
   **always** sort by the INTEGER `sequence_number`, never by `issue_key` lexicographically
   (ENG-9 > ENG-10 lexically).
4. Deleted issues leave gaps; numbers **never reused** (preserves referential meaning in
   the audit trail + external references).
5. Defensive `UNIQUE(project_id, sequence_number)` as a safety net.
6. Roadmap: `project_sequences` counter table for O(1) allocation at very high volume.

**Consequences.** Matches Linear/Jira norms; simple + atomic. See `schema.md`,
`state-and-dag.md`.

---

## D-08 — Schema migration strategy  · LOCKED

**Context.** The sketch shipped static DDL with no versioning — impossible to evolve
columns/constraints, killing maintainability/extensibility/roadmap.

**Decision.** Embedded forward-only migrations in Go, tracked via
`PRAGMA user_version` (zero external dependencies).
- Each migration is a Go function or embedded `.sql` string run as **one transaction at
  daemon startup, BEFORE the listener accepts connections** (hold an exclusive lock so no
  reader sees a half-migrated schema).
- On failure, abort startup with a clear error + instruct to restore from backup
  (forward-only = no destructive down-migrations).
- Migrations logged to the daemon log + a `schema_migrations` table
  (version, applied_at, checksum) — **not** part of the issue-activity HMAC chain.
- Ship v1 schema as migration 001; every future schema change is a numbered migration.

**Consequences.** SQLite-idiomatic, dependency-free, lightweight; clean extensibility. See
`schema.md`, `ops.md`.

---

## D-09 — Issue-level field scope (v1)  · LOCKED

**Context.** The sketch's issues table had only title/description/state/parent/cycle —
missing labels, assignee, priority, due date — and its `event_type` CHECK would **reject**
audit rows for any new field's events (a latent correctness bug).

**Decision.** V1 ships: (a) labels = `labels(id, project_id, name, color)` +
  `issue_labels(issue_id, label_id)` junction; (b) **single** assignee =
  `assignee_id` nullable column referencing `actors` (multi-assignee is roadmap); (c)
  `priority` enum column (urgent/high/medium/low/none); (d) `due_date` nullable TEXT
  ISO-8601 DATE (not datetime); (e) `description` stored as **markdown**, rendered by the
  UI; (f) **FIX**: drop the `event_type` CHECK, make it free TEXT validated against a
  versioned vocabulary in the app layer so new event types never need a migration.

**Consequences.** Linear-credible v1 without over-building. Roadmap: estimate/points,
start_date, custom statuses/workflows, multi-assignee, attachments, subscribers,
time tracking. See `schema.md`.

---

## D-10 — Comments & search (v1)  · LOCKED

**Context.** An issue tracker without discussion + search is barely usable, yet the
sketch had neither. Both are cheap in SQLite (comments = one table; FTS5 = built-in
virtual table + triggers).

**Decision.** Both in v1.
1. `issue_comments(id, issue_id, author_id→actors, body TEXT markdown, created_at,
   updated_at)` — **flat** (no threading) for v1; editable (`updated_at`) with **no
   edit-history** in v1. Comment add/update/delete recorded in the activity chain as
   events (event_type + comment_id) for auditability; the full body lives in
   `issue_comments` to keep the chain compact.
2. FTS5 virtual table `issues_fts` over (title, description, issue_key) with
   AFTER INSERT/UPDATE/DELETE triggers keeping it in sync; both UI and MCP search via
   `MATCH`. Searching comments is roadmap.

**Consequences.** Near-zero footprint; orders of magnitude better than LIKE. See
`schema.md`.

---

## D-11 — Real-time push / subscription  · LOCKED

**Context.** With agents mutating issues via MCP, the human's TUI must see those changes
live. The sketch had only request/response, no push; polling is laggy + wasteful under
heavy agent load.

**Decision.** JSON-RPC notifications to subscribed clients.
1. A client calls `subscribe(filter)` (e.g. by project_id and/or event types); the
   daemon tracks subscriptions per connection.
2. On each committed mutation the writer goroutine emits a JSON-RPC **notification** (no
   `id`): `issue.created` / `issue.updated` / `issue.state_changed` / `issue.deleted` /
   `dependency.changed` to every matching subscriber, carrying issue_id + changed fields +
   `actor_id` (so the UI shows WHO changed it).
3. The TUI subscribes on connect + renders live; MCP clients may subscribe for reactive
   context.
4. **Backpressure**: bounded per-subscriber queue (256); on overflow drop the **oldest**
   notifications (liveness over completeness) + emit a `subscription.lag` notice so the UI
   can re-fetch full state; configurable to close-slow-subscribers instead.
5. Subscriptions optional — unsubscribed clients can still poll list methods.

**Consequences.** Live UI without polling; clean backpressure. See `protocol.md`.

---

## D-12 — Pagination & list semantics  · LOCKED

**Context.** The sketch had no pagination — list methods would return entire tables,
breaking on the unbounded audit chain and at scale, especially under concurrent agent
inserts.

**Decision.** Cursor-based pagination on ALL list methods.
1. Opaque cursor encoding the last row's sort key; **stable under concurrent inserts**
   (no skips/dupes when an agent inserts mid-pagination, unlike offset).
2. Default page size 50, hard max 200.
3. Default sort `updated_at DESC` (recently-touched, Linear-like) with `sequence_number`
   as deterministic tiebreaker; sort is a request param (also created_at, priority,
   due_date).
4. Rich filter params: project_id, state, assignee_id, label_id, priority, iteration_id,
   parent_id, due_date range, has_parent/has_children, blocked_by/blocking.
5. `list_activities` paginated by `(created_at, id)` — stable since append-only.
6. Cursor format aligns with MCP's `ListPaginatedResult` for 1:1 mapping, no reshaping.

**Consequences.** Stable + efficient; aligns with MCP. See `protocol.md`.

---

## D-13 — Errors, limits & DoS guards  · LOCKED

**Context.** The sketch promised "explicit architectural error codes" but defined none,
no frame/body size limits, no timeouts, no validation bounds. A local UDS still needs
guards (a malformed multi-MB frame can exhaust memory; a runaway agent can flood writes).

**Decision.**
1. **Error taxonomy** — JSON-RPC error object `{code, message, data}`; reuse predefined
   -32700/-32701/-32702/-32703; app errors in -32000..-32099 as a **stable, enumerated,
   versioned** catalog of named constants: `E_INTERNAL(-32000)`, `E_CAPABILITY_DENIED(-32001)`,
   `E_NOT_FOUND(-32002)`, `E_VALIDATION(-32003)`, `E_CYCLE_DETECTED(-32004)`,
   `E_BLOCKER_PENDING(-32005)`, `E_STATE_TRANSITION_INVALID(-32006)`, `E_CONFLICT(-32007)`,
   `E_AUDIT_TAMPER(-32008)`, `E_RATE_LIMITED(-32009)`. Each carries **structured** `data`
   (field name for validation, issue_id for not-found, blocking issue ids for blocker
   errors).
2. **Framing**: max frame 4 MiB — reject larger + close conn.
3. **Body limits**: title max 512 chars, description/comment body max 64 KiB, identifier
   2-5; enforced as `E_VALIDATION`.
4. **Connections**: max 64 concurrent; per-request deadline 30s; per-connection idle read
   timeout 5m.
5. **Validation**: all params validated (lengths/enums/UUID/date format/existence) before
   any DB write.
6. **Rate limit**: simple per-actor token-bucket on writes, configurable, default
   generous/off — `E_RATE_LIMITED`.

**Consequences.** Production-grade robustness. See `protocol.md`.

---

## D-14 — State transitions & blocker rule  · LOCKED

**Context.** The sketch's 5 states had no transition graph, and its blocker rule
("check dependencies when moved OUT of backlog or todo") would block even backlog→todo
triage and never addressed backward/reopen/skip transitions.

**Decision.**
1. **Free transitions** — any state to any state, including backward (reopen:
   done→in_progress, review→todo) and skips (backlog→done, backlog→in_progress).
2. **Blocker check** applies **only on entering {in_progress, review, done}**: all
   issues in `issue_dependencies` where this issue is the `blocked_issue_id` must be
   `state='done'`, else reject with `E_BLOCKER_PENDING` carrying the blocking issue ids.
   Entering todo or backlog is free (you can triage/plan a blocked issue).
3. **Backward transitions** are free of blocker checks (reopening isn't advancing).
4. **done is NOT terminal** — reopenable via done→in_progress, recorded as a
   `state_changed` audit event; config can forbid done→backlog (force reopen via
   in_progress).
5. Every transition writes an `activities` row (`event_type='update_state'`, old/new
   state) into the HMAC chain.

**Consequences.** Flexible + sensible; corrects the sketch's over-strict triage-blocking
rule. See `state-and-dag.md`.

---

## D-15 — Parent-child rollups & nesting  · LOCKED

**Context.** The sketch said "when all sub-tasks are done the parent auto-updates to
review or done depending on project constraints" but had no constraints field, no
downward propagation, no nesting depth limit, and no reopen rule.

**Decision.**
1. Per-project `auto_complete_parent` setting in {review, done, off}, **default review**
   (human confirms completion; done for auto-close; off to disable rollups).
2. **Upward**: when a child → done, IF all sibling children are done AND parent state is
   in {backlog, todo, in_progress, review} (not already done), set parent to the
   `auto_complete_parent` target; if parent already done, leave it.
3. **Downward reopen**: when a child leaves done AND parent state is {done, review}, set
   parent → in_progress — controlled by per-project `auto_reopen_parent` flag, default ON.
4. **Downward start**: parent → in_progress cascades all **backlog** descendants (not
   just direct children; recursive) → in_progress, capped at max nesting depth; children
   already in todo/in_progress/review/done are untouched.
5. **Nesting**: unlimited in schema but enforce configurable **max depth (default 10)** on
   create/move-parent to bound recursion in rollups + cycle detection + UI.
6. **Cycle inheritance**: a child defaults to its parent's `iteration_id` on create
   (overridable); changing a parent's iteration does NOT auto-propagate to existing
   children in v1 (roadmap).
7. **Same-project**: enforce `child.project_id == parent.project_id` (app-level
   validation).

**Consequences.** Predictable, safe rollups under agent use. See `state-and-dag.md`.

---

## D-16 — Cross-project deps + DAG guards  · LOCKED

**Context.** The sketch's `issue_dependencies` FKs only reference `issues(id)` with no
project scoping, so cross-project deps are structurally allowed but never decided — yet
the product's whole point is cross-project planning. The recursive cycle-detection CTE
had no depth bound, and `cycles` (time iterations) collides with "cycle detection" (DAG).

**Decision.**
1. **Allow** cross-project dependencies (ENG-104 blocks INFRA-7); the blocker check and
   cycle detection work across the single shared `issues` table; the UI/MCP render
   cross-project keys.
2. **Depth cap** in the cycle-detection CTE (track depth, cap 1000): if recursion hits
   the cap before resolving, reject with `E_DEPENDENCY_DEPTH` (graph too deep to safely
   validate) rather than silently allowing a possible cycle or hanging.
3. **Rename** `cycles` → `iterations` (and `issues.cycle_id` → `iteration_id`) to
   disambiguate from DAG cycles; keep "cycle detection" terminology only for the DAG.
4. Enforce an issue's iteration belongs to the **same project** as the issue
   (`iteration.project_id == issue.project_id`, app-level validation).
5. Derive iteration status (active/upcoming/completed) from start/end vs today rather
   than storing it.
6. **One iteration per issue** in v1; multiple-iterations-per-issue is roadmap.

**Consequences.** Cross-project value; safe validation; clear naming. See
`state-and-dag.md`, `schema.md`.

---

## D-17 — MCP surface design  · LOCKED

**Context.** The sketch only said "MCP clients use the Go core via UDS" — never defined
the MCP server's transport/process, exposed primitives, tool granularity, token
passthrough, or capability-enforcement location.

**Decision.**
1. MCP server = a small **Go** binary using **stdio** transport (the MCP host spawns it);
   reads `BEART_AGENT_TOKEN` + `BEART_SOCKET_PATH` from env, dials the daemon UDS, calls
   `session.hello` with that token — every call authenticated + attributed to a specific
   agent_id. Go shares JSON-RPC client + type definitions + tests with the daemon.
2. Target the **current stable MCP spec** at release time; pin the negotiated protocol
   version in server capabilities.
3. Expose **tools** (primary, fine-grained, ~20: create_project/list_projects,
   create_issue/update_issue/update_issue_state, add_dependency/remove_dependency,
   list_issues/get_issue/get_issue_tree, search, list_activities, add_comment/
   update_comment/list_comments, manage_labels, list_iterations/create_iteration — each
   with a clear JSON schema) + **resources & resource templates** (read-only context:
   `issue://{key}`, `project://{id}`, `iteration://{id}`, `activity://{issue}/log`) in v1;
   **prompts** (triage/plan-iteration templates) on roadmap.
4. **Fine-grained** tools (agents compose; unambiguous schemas) over coarse mega-tools.
5. **Capability enforcement**: the **daemon** is the source of truth (per token); the MCP
   server exposes all standard tools and maps a denied call to an MCP error; roadmap adds
   capability-aware tool listing (hide disallowed tools).

**Consequences.** Clean, robust, attributed agent interface. See `mcp.md`.

---

## D-18 — MCP errors & result shape  · LOCKED

**Context.** Agents must distinguish recoverable ("issue is blocked, do X first") from
fatal ("daemon crashed") errors, and tool results must not dump unbounded nested data
into the agent's context window.

**Decision.**
1. **Error mapping** — business errors (`E_VALIDATION`, `E_NOT_FOUND`,
   `E_CAPABILITY_DENIED`, `E_CYCLE_DETECTED`, `E_BLOCKER_PENDING`,
   `E_STATE_TRANSITION_INVALID`, `E_DEPENDENCY_DEPTH`) map to an MCP tool result with
   `isError=true` + **structured** content `{code, message, data}` (e.g. `E_BLOCKER_PENDING`
   carries the blocking issue keys so the agent can resolve + retry); transport/protocol/
   internal errors (`E_INTERNAL`, parse, framing) map to an MCP JSON-RPC error response.
2. **Result sizing** — `list_*` tools return one page + `nextCursor` (same cursor format as
   the daemon, 1:1); `get_issue` returns issue fields + **refs/counts** (parent_id, child
   count + first page of child keys, blocking/blocked-by issue ids, label names, assignee)
   but NOT full nested expansion; `get_issue_tree` returns full nested expansion paginated
   by depth+breadth; `search` returns paginated results with snippet + rank. No unbounded
   responses.
3. **Structured content** — tool results use structured JSON as primary content (agents
   parse reliably) + a short human-readable text summary, using MCP content blocks; never
   text-only prose that agents must scrape.

**Consequences.** Agents can branch on recoverable vs fatal; context-efficient. See
`mcp.md`.

---

## D-19 — UI form factor  · LOCKED

**Context.** The sketch said "Native UI (Rust)" but never specified TUI vs GUI — a major
fork. Constraints: lightweight, low-footprint, native-Linux, dev workflow, heavy agent
use; Linear (the reference) is a GUI.

**Decision.** **TUI v1** using **ratatui**, accepted only on the hard bar that it is
genuinely easy to use and information-dense for looking + managing quickly (see D-20).
Lowest footprint (pure terminal, no GPU/window-system/webview dependency, tiny binary,
instant start), keyboard-driven triage, SSH/tmux-friendly, live updates via the
subscribe path. A **Rust + GTK4 GUI** is the roadmap milestone for GNOME-50-native
boards/timelines, reusing the shared Rust UDS-client crate.

**Consequences.** Focused, lightweight v1; GUI deferred. See `tui.md`.

---

## D-20 — TUI usability & info architecture  · LOCKED

**Context.** The TUI was accepted only if genuinely easy to use and shows all info quickly
— so the information architecture + interaction model must be fixed now or it becomes a
stripped-down afterthought.

**Decision.**
1. **Layout** — dense 3-pane: left sidebar (project/iteration/label filter tree), center
   issue list (compact rows: key | state glyph | priority | title | assignee | labels |
   due | #children), right detail pane (selected issue: markdown-rendered description,
   sub-tasks, blocking/blocked-by deps, recent activity/audit tail, comments); bottom
   command/status bar.
2. **Global command palette** (Ctrl-K or `:`) for fuzzy jump-to-issue + action launching —
   the single biggest "easy + fast" affordance, like Linear's cmd-K.
3. **Dual keybindings**: vim (hjkl) AND arrow keys both work; single-key actions: s=cycle
   state, a=assign, l=labels, d=due, p=priority, c=comment, x=delete, /=search, n=new,
   r=refresh, Enter=open.
4. **Views** (1-2 keys): All Issues (cross-project), Project, Iteration, Board
   (horizontal state-grouped kanban panes), Backlog, Mine (assignee=user), Blocked
   (pending blockers), Search results, Activity (global audit feed).
5. **Quick filters** (1-2 keys): by state/assignee/label/priority/project/iteration/
   blocked/due-soon/overdue.
6. **Info density**: configurable compact/comfortable; show counts + which agent last
   touched (`actor_id`) inline.
7. **Live**: subscribes on connect, re-renders affected rows, shows a subtle "agent X
   updated" indicator.
8. **Markdown** rendering for descriptions/comments.
9. GTK4 GUI roadmap reusing a shared Rust UDS-client crate.

**Consequences.** Meets the "easy + all info quickly" bar. See `tui.md`.

---

## D-21 — Platform scope  · LOCKED

**Context.** Every foundational decision (systemd socket activation, UDS, XDG dirs,
GNOME/GTK4 roadmap) is Linux-specific. The stated target is "native linux".

**Decision.** **Linux-only v1**, with a thin **platform interface** in the daemon
(supervisor, socket path, runtime/config/data dirs, secret store) behind which macOS
(launchd socket activation + UDS + `~/Library` dirs + macOS keychain) and Windows (named
pipes instead of UDS + `%APPDATA%` dirs + no systemd → client-spawn fallback + DPAPI) sit
as roadmap. Small seam, no premature cross-platform abstraction or dual-OS CI in v1.
GNOME/GTK4 GUI is the Linux-desktop roadmap.

**Consequences.** Focused v1; not painted into a corner. See `architecture.md`.

---

## D-22 — Security hardening pass  · LOCKED

**Context.** Auth/caps/limits/DoS/audit threat model are decided; remaining items: SQLite
driver (cgo vs pure-Go), startup tamper response, file perms, secret logging, SQL
injection, supply chain, systemd sandboxing.

**Decision.**
1. **SQLite driver** = `modernc.org/sqlite` (**pure Go, no cgo**) — reproducible static
   builds, no C toolchain, smaller attack surface, easier cross-compile; perf ample at
   single-user scale.
2. **Startup tamper response**: chain integrity check at boot; on a broken link start in
   **read-only** mode (recoverable — user can export/verify), reject all writes with
   `E_AUDIT_TAMPER`, log prominently; config option for fail-closed.
3. **File permissions**: daemon sets `umask 0077`; data.db, config.toml, socket,
   schema_migrations all 0600/0700 owned by the user.
4. **Secrets**: tokens stored SHA-256-hashed; HMAC key in config 0600 or keyring; **never**
   logged — redact token/key from all log lines.
5. **SQL injection**: parameterized queries/prepared statements **only**; gosec + code
   review enforces.
6. **Supply chain**: pinned deps via go.sum, minimal dependency set, govulncheck + gosec
   in CI, reproducible builds (`-trimpath`, pinned Go).
7. **Systemd sandboxing** in the unit: `NoNewPrivileges`,
   `RestrictAddressFamilies=AF_UNIX`, `PrivateTmp`, `ProtectSystem=strict`,
   `ReadWritePaths` only the data dir, `CapabilityBoundingSet=` (drop all caps),
   `RestrictNamespaces`, `MemoryDenyWriteExecute`.
8. No file storage in v1 (attachments roadmap) so no path-traversal surface yet; when
   added, store by content hash not user filenames.

**Consequences.** Production-grade hardening without overkill. See `security.md`.

---

## D-23 — Backups & durability  · LOCKED

**Context.** The sketch had zero backup story, yet "secure/maintainable" + an
append-only audit trail in a single SQLite file demand one. modernc's SQLite Online
Backup API is the correct tool (consistent snapshot while the DB is live, no torn
writes).

**Decision.**
1. Daemon performs an **online backup** via the SQLite Online Backup API on startup
   (cheap, consistent) + on a configurable weekly cron schedule (default Sunday 03:00).
2. **Retention**: keep last 8 by default (configurable), older pruned, all backups 0600
   in a `backups/` dir under the data dir.
3. Each backup's integrity is verified immediately (`PRAGMA integrity_check` +
   audit-chain verify) before considered good; corrupt backups logged + skipped.
4. `beart backup` (manual trigger) + `beart restore <snapshot>` (stops daemon, replaces
   data.db, restarts) CLI commands; restore warns if target DB is newer than snapshot.
5. Config: `backup.enabled` (default true), `backup.schedule` (cron), `backup.keep`
   (default 8).
6. Roadmap: offsite sync (restic/rclone) — not v1 (footprint/attack surface).

**Consequences.** Set-and-forget durability. See `ops.md`.

---

## D-24 — Logging & observability  · LOCKED

**Context.** The sketch mentioned "logging parameters" but defined no sink/format/
levels/content/health surface. The daemon needs operational logging distinct from the
HMAC audit trail.

**Decision.**
1. **Sink** — daemon logs to **journald** (systemd user unit → rotation + journalctl
   querying for free); CLI tools log to stderr.
2. **Format** — structured (Go slog, JSON or logfmt) so fields are queryable (actor_id,
   method, duration, error_code); levels from config (default info).
3. **Content** — startup/shutdown, migration version+result, auth attempts (success/fail
   WITHOUT the token, with actor_id), capability denials, rate-limit hits, errors, chain
   integrity (startup + periodic), backup results, slow-query warnings
   (> configurable ms).
4. **Redact** — never log tokens, the HMAC key, or full issue/comment bodies (truncate to
   ~64 chars).
5. **Health/status** — `daemon.status` JSON-RPC method + `beart status` CLI returning
   version, uptime, conn count, DB size, last backup + integrity, schema version, chain
   status; the UI surfaces this, ops uses it for triage.
6. **Metrics** (Prometheus) — roadmap, not v1.
7. The HMAC audit chain remains the **authoritative** activity log; journald is
   operational/health — two distinct logs.

**Consequences.** Free rotation + querying; clear ops surface. See `ops.md`.

---

## D-25 — Config, CLI & first-run  · LOCKED

**Context.** Many tunables + a first-run bootstrap accumulated, but the sketch only
mentioned an undefined config.toml and a socket path — no schema, no CLI, no bootstrap.

**Decision.**
1. **config.toml** — documented + validated schema with sections: `[daemon]`
   (idle_timeout/max_connections/socket_path/data_dir); `[limits]`
   (frame_max/body_max/title_max/request_timeout/idle_timeout/max_nesting_depth);
   `[rate_limit]` (enabled/per_actor_writes_per_min); `[backup]`
   (enabled/schedule/keep); `[logging]` (level/format); `[policy]`
   (default_auto_complete_parent/default_auto_reopen_parent/forbid_done_to_backlog);
   `[security]` (hmac_key_file/fail_closed_on_tamper). Built-in defaults;
   `~/.config/local-tracker/config.toml` overrides; **validate on load, fail-fast** on
   any invalid field.
2. **CLI `beart`**: `init` (first-run bootstrap), `daemon` (run, for non-systemd),
   `status`, `backup`, `restore <snap>`, `agent add <name> [--caps ...]` (prints token
   ONCE), `agent list`, `agent revoke <id>`, `audit verify`, `migrate`, `config show`,
   `config validate`, plus thin CRUD subcommands (`issue`/`project`/`label`) for
   scripting that use the user token.
3. **First-run**: a single `beart init` bootstraps everything — generates user token +
   HMAC key + install_id, writes config.toml (0600), creates data.db + runs migration
   001, optionally installs the systemd user unit, then prints next steps
   (`systemctl --user enable --now`). No manual multi-step setup.
4. Config is the single source of tunables; CLI flags override config per-invocation.

**Consequences.** Complete + ergonomic bootstrap. See `ops.md`.

---

## D-26 — Versioning, distribution & updates  · LOCKED

**Context.** The sketch never said how the coupled components are versioned, how the
JSON-RPC protocol evolves, how beart is installed, or how migrations compose across
version jumps.

**Decision.**
1. **Product versioning** — a **single semver** for the coupled daemon+MCP+CLI+TUI (they
   share the protocol contract, one release tag, e.g. 0.1.0 → 1.0.0); the daemon reports
   its version in `daemon.status` + MCP server capabilities.
2. **Protocol versioning** — a `protocol_version` integer **negotiated** in
   `session.hello`; the daemon supports a contiguous range and rejects mismatches with a
   clear error; bump on breaking JSON-RPC changes, keep method additions additive (new
   optional fields) so older clients keep working; breaking changes bump the version +
   ship a migration.
3. **Distribution** — **static binary** releases on GitHub (modernc is pure Go so static
   builds are trivial), with checksums + cosign signatures + SLSA provenance, plus a
   small install script that places the binary + systemd unit and runs `beart init` if
   needed; distro packaging (Arch AUR, Fedora COPR, Debian) is roadmap; Flatpak avoided
   (awkward for a UDS user daemon needing socket/filesystem access).
4. **Updates** — manual: replace binary + `systemctl --user restart beart-daemon`;
   migrations auto-run forward-only on restart and compose across any version jump (all
   pending run in order); downgrade unsupported (restore from backup). Optional
   `beart upgrade check` checks GitHub releases but is **off by default** (no telemetry).

**Consequences.** Clean release coupling; privacy-respecting. See `ops.md`.

---

## D-27 — Testing, CI & performance budgets  · LOCKED

**Context.** "Efficient/lightweight/low-footprint/production-grade/secure" are only
credible if measured and CI-enforced, and the riskiest logic (cycle detection, HMAC
chain, JSON-RPC framing) needs fuzz/property testing.

**Decision.**
1. **Testing** — (a) unit tests for core logic (state machine, blocker check, cycle
   detection incl. cross-project + depth cap, bidirectional rollups, HMAC chain verify,
   validation, sequence allocation, capability checks); (b) integration tests over a
   **real UDS** (spawn daemon in a temp dir, drive a Go client, assert end-to-end: auth,
   notifications, pagination, errors); (c) **golden** tests for canonical audit-JSON +
   expected error envelopes; (d) **fuzz/property** tests — cycle detection never misses a
   cycle under random DAG mutations; JSON-RPC framing survives
   truncated/oversized/malformed frames without panic or memory blowup; the audit chain
   verifies after arbitrary valid mutations and detects tampering; (e) Rust: cargo test
   + **insta** snapshot tests for TUI rendering; (f) MCP server tests for tool schemas +
   error mapping.
2. **CI** — single pipeline: lint (gofmt/vet/staticcheck/gosec/govulncheck + cargo
   fmt/clippy); test (Go unit+integration+golden+fuzz + cargo test); build reproducible
   static Linux amd64+arm64; release signed binaries + SLSA on tag; reproducible-build
   verification step.
3. **Performance budgets** (measurable, CI-enforced via `testing.B` + criterion benchmarks
   + a footprint gate that **FAILS** if exceeded): daemon idle RSS < 30 MB; cold start
   incl. migration < 200 ms; p99 indexed issue lookup < 20 ms; p99 FTS5 search < 100 ms;
   p99 mutation incl. audit-chain append < 50 ms; binary < 15 MB; TUI cold start < 150 ms;
   support >= 32 concurrent agent connections without p99 degradation.
4. **Load test** — N-agent concurrent read/write simulation run **nightly** (not
   per-commit) to validate the writer-goroutine + read-pool under sustained load.

**Consequences.** Makes "lightweight/secure/production-grade" real. See `testing.md`.

---

## D-28 — Multi-agent correctness  · LOCKED

**Context.** With many agents concurrent, two failure modes the sketch ignores: (1) lost
updates (A reads v3, B updates to v4, A writes from v3 clobbering B); (2) double-apply on
retry (agent retries after a transient failure and creates a duplicate or applies
twice).

**Decision.**
1. **Optimistic concurrency** — add `version INTEGER NOT NULL DEFAULT 1` to issues +
   comments, incremented on each update; update methods accept an optional
   `expected_version`; if provided and != current, reject with `E_CONFLICT` carrying the
   current version so the caller re-fetches + retries. Omitting it = last-write-wins
   (back-compat). The UI/agents SHOULD send `expected_version`.
2. **Idempotency** — write methods accept an optional client-generated `idempotency_key`
   (UUID); the daemon stores `(actor_id, key, method, response, created_at)` in an
   `idempotency` table with a TTL window (~24h); a repeat call with the same key+actor
   within the window returns the **cached** response **without re-executing**, so a retry
   doesn't double-create/double-apply. Keys scoped per actor; cleanup via TTL.
3. **Both optional** — omitting `expected_version` = last-write-wins, omitting the key =
   non-idempotent — so v1 stays simple to use but robust when agents opt in.

**Consequences.** No lost updates or double-applies; modest cost. See `protocol.md`,
`schema.md`.

---

## D-29 — Deletion semantics & audit completeness  · LOCKED

**Context.** The sketch set `issue_activities ON DELETE CASCADE`, but with a **global**
HMAC chain deleting an issue removes its activity nodes and **breaks `prev_hash` for all
later events**, destroying tamper-evidence. Also, structural events (agent revoke,
project delete) are security-critical but `issue_activities.issue_id` is NOT NULL so they
can't be recorded in the chain at all.

**Decision.**
1. **Soft-delete issues** — add `deleted_at` + `deleted_by` (actor_id); the row +
   activities persist so the global HMAC chain stays intact and a `restore` can
   undelete; queries filter `deleted_at IS NULL`; physical purge is a separate
   admin/roadmap op after a backup.
2. **Parent soft-delete re-parents** its direct children to the grandparent (or top-level
   if none) rather than cascade-deleting them — prevents surprising mass data loss;
   re-parents recorded as audit events.
3. **Projects soft-delete** (archive) too, preserving the chain + issues; hard purge is
   roadmap.
4. **Iterations hard-delete OK** (issues.iteration_id SET NULL) and **labels hard-delete
   OK** (junction cascade) — neither touches the issue chain — but both emit a system
   event.
5. **Unify the audit log**: generalize `issue_activities` into a single `activities`
   table with **nullable** `issue_id` + a `scope` (issue|system) so structural events
   (project/iteration/label/agent create/delete, agent token issued/revoked) share the
   **same global HMAC chain** — a rogue agent revoking another agent or deleting a
   project is exactly what an "audited" product must capture. One unified table is
   simpler to verify than two chains. Verification walks the single table in chain order.

**Consequences.** Preserves tamper-evidence + captures structural events. See
`audit-and-deletion.md`, `schema.md`.

---

## D-30 — Repository & project layout  · LOCKED

**Context.** Three Go binaries (daemon, CLI, MCP server) + a Rust TUI + shared protocol
types + embedded migrations + systemd unit + docs, all tightly coupled by the protocol
contract. Layout affects maintainability and keeping them in sync.

**Decision.** **Single monorepo** with **one Go module** (simplest sync + one release
tag):
```
cmd/beartd        # daemon
cmd/beart         # CLI
cmd/beart-mcp     # MCP server
internal/proto    # shared JSON-RPC methods + error codes + request/response types (imported by all three)
internal/client   # shared UDS client + auth handshake (used by CLI/MCP/TUI-adapter)
internal/core     # storage, state machine, DAG, audit chain, writer goroutine, migrations
internal/ipc      # server framing + session + notifications
internal/core/migrations/*.sql   # embedded via go:embed, applied in order
tui/              # one cargo crate (shares proto via a hand-maintained tui/proto mirror validated by round-trip integration tests; generated bindings roadmap)
deploy/systemd/beart-daemon.service
deploy/config.toml.example
docs/{architecture,protocol,ops,mcp,...}.md
```
One CI at the repo root building+testing all components and producing the coupled release.

**Consequences.** Cohesive, protocol in one place, matches coupled-semver. See
`architecture.md`.

---

## D-31 — Long-term product vision  · LOCKED

**Context.** Post-v1 planning (BRT-27–37 batch + long-term scale) required revisiting
absolute non-goals (no cloud, no live sync, no teams). Agents are moving to cloud
workflows; users want optional federation without Linear-style bloat or mandatory SaaS.

**Decision.**
1. **Local-first default** — `beartd` + SQLite on the user's machine remains the canonical
   deployment; fully offline, no required account, no telemetry by default.
2. **Architect for hybrid (local + optional remote)** — defer server and live sync until
   local + ops/integrity batches are mature; protocol must not assume local-only forever.
3. **BRT-36 evolution** — Phase 1: offsite **backup** sync (restic/rclone, opt-in).
   Phase 2: one-way read replica. Phase 3: bidirectional federation with server authority.
   Filesystem live sync of the data dir is **not** a Beart feature (SQLite corruption).
4. **Cloud/hosting** — no official SaaS until a **reference self-hosted `beart-server`**
   exists; third parties may host; official optional hosted is 4+ year horizon.
5. **Teams** — local `beartd` stays solo-optimized (one human, many agents); multi-human
   teams via optional federation server, not local daemon bloat.
6. **Scale** — local SQLite targets hundreds of projects and hundreds of thousands of
   issues per install; cloud multi-tenant is a separate server product.
7. **Platform** — no Flatpak for integrated daemon; macOS and Windows remain roadmap via
   D-21 platform interface (explore in dedicated epic).
8. **Implementation order** for near-term batch: ops (A) → integrity (B) → agent ergonomics (C).

**Consequences.** See `docs/superpowers/specs/2026-06-22-long-term-product-vision.md` and
revised `roadmap.md` §3.
