# Roadmap & Open Risks

> Post-v1 scope and risks to watch. Items here are **explicitly out of v1** unless
> re-scoped.

## 1. Roadmap (post-v1)

### Audit & security
- **Ed25519 signed audit chain** — exportable, third-party-verifiable audit logs;
  private key in keyring/config, public key exportable. Replaces/augments HMAC for
  stronger guarantees.
- **Out-of-DB anchor** — libsecret/HSM/remote notary to defeat full-filesystem-compromise
  tampering (the documented HMAC limitation).
- **Per-agent token revocation UI** + **capability-aware MCP tool listing** (hide
  disallowed tools for nicer agent UX).
- **Stronger per-agent real auth** (beyond self-declared identity).

### Issues & data model
- **Estimates/points**, **start_date**, **custom statuses/workflows** (replace the fixed
  5-state enum with per-project configurable state machines).
- **Multi-assignee** (junction table instead of single `assignee_id`).
- **Attachments** stored by content hash (no path-traversal surface); served via a
  method, never filesystem paths.
- **Subscribers / notifications** (in-app + desktop notifications).
- **Time tracking**.
- **Multiple iterations per issue** (junction).
- **Comments FTS** (a second `comments_fts` table) + **comment edit-history** +
  **threading**.
- **Project-level query DSL** (advanced filtering beyond the v1 filter params).
- **Webhooks** (emit events to external services on mutation).
- **`project_sequences` counter table** for O(1) sequence allocation at very high
  volume (only if a project exceeds ~hundreds of thousands of issues).

### UI
- **Rust + GTK4 GUI** (`BRT-32`) — GNOME-native boards/timelines, **complements** TUI (not
  replacement). Deferred until after TUI dogfooding. Shared UDS client; board/timeline views,
  drag-and-drop state transitions, markdown editor. See
  `docs/superpowers/specs/2026-06-22-brt-32-gtk4-gui-design.md`.
- **Desktop notifications** (issue assigned to you, blocker resolved, agent updated an
  issue you're watching).

### Platform
- **macOS port** — launchd socket activation + UDS + `~/Library` dirs + macOS keychain.
- **Windows port** — named pipes instead of UDS + `%APPDATA%` dirs + client-spawn
  fallback (no systemd) + DPAPI for secrets.

### Distribution & ops
- **Distro packaging** — Arch AUR, Fedora COPR, Debian/PPA.
- **Offsite backup sync** — shipped opt-in `[offsite]` restic/rclone (BRT-36); see
  `docs/ops.md` § Backups.
- **Prometheus metrics** endpoint (beyond journald + `daemon.status`).
- **Generated protocol bindings** — from a schema (e.g. JSON Schema / protobuf) to Go +
  Rust, replacing the hand-maintained `tui/proto` mirror.
- **Physical purge of tombstones** — admin op to hard-delete soft-deleted rows
  post-backup, with careful chain re-linking + re-verify (see `audit-and-deletion.md §8`).

### Connected mode & federation
- **`beart-server` connected mode** — **shipped MVP** (BRT-75): TLS sole writer, promote, Docker/systemd, multi-human tokens, cloud-agent MCP. See `docs/cloud/`.
- **OIDC/IdP for humans** — follow-on (**BRT-108**); token humans already work.
- **Official optional hosted** — same binary later (**BRT-78**); not required.
- **One-way read replica** — complementary later (**BRT-74**).
- **Peer bi-di federation** — far (**BRT-76**); not required if server is sole writer.
- **Optional local-daemon expose** — demoted (**BRT-73**); not the product path.

## 2. Open risks to watch

| Risk | Impact | Mitigation / validation |
|------|--------|-------------------------|
| SQLite single-writer ceiling under extreme agent concurrency | Write throughput saturates; p99 mutations blow past 50ms under very high agent write load | Nightly load test (D-27); if hit, roadmap `project_sequences` counter + batched writes or a writer queue depth limit with backpressure |
| FTS5 trigger write overhead | Every issue insert/update runs 3 triggers → mutation cost rises with FTS size | Benchmark `p99 mutation` on the 10k fixture; if exceeded, consider periodic (non-trigger) FTS rebuild or external-content with manual sync |
| Audit threat model honesty | Users may over-trust the "cryptographic" label | **Document** the FS-compromise limitation prominently; roadmap Ed25519 + out-of-DB anchor |
| systemd dependency | Users on non-systemd Linux (rare) can't use the user unit | Thin platform interface (D-21); roadmap client-spawn fallback |
| Rust ↔ Go proto drift | TUI breaks silently when `internal/proto` changes | Round-trip integration tests in CI (D-27); generated bindings roadmap |
| Reproducible-build drift across Go versions | Release artifacts differ by Go version | Pin Go toolchain in CI (D-22, D-26); reproducible-build verification step |
| `modernc.org/sqlite` FTS5 build flags | FTS5 may not be enabled in the vendored build → `issues_fts` creation fails at runtime | **Verify at init/CI** that `CREATE VIRTUAL TABLE ... USING fts5` works against the linked driver; add a CI assertion; if missing, build with the FTS5-enabled tag |
| Audit chain startup-verify latency | Full `audit.verify` at startup could exceed the <200ms cold-start budget on large chains | Measure; if exceeded, verify only a configurable tail window at startup + full verify on the daily cron (D-22) |
| Notification backpressure under bursty agent writes | Slow subscribers drop events + must re-fetch | Documented drop-oldest + `subscription.lag` (D-11); nightly load test exercises this |
| Soft-delete growth | Soft-deleted rows accumulate, slowing filtered queries | `idx_issues_deleted` + filter `deleted_at IS NULL`; physical purge roadmap for long-running installs |

## 3. Non-goals & product boundaries

> Revised 2026-06-22 per **D-31** and
> `docs/superpowers/specs/2026-06-22-long-term-product-vision.md`. Local-first remains
> the default deployment; optional federation is roadmap, not mandatory.

### Permanent non-goals

- **Mandatory cloud dependency** — core features work offline with no account.
- **Flatpak for the integrated daemon** — UDS + user session paths conflict with sandbox
  (CLI-only Flatpak is low value).
- **Real-time collaborative editing** (multi-cursor / OT).
- **Mobile clients**.
- **Rich-text (ProseMirror-style) editor** (markdown only in v1).
- **Filesystem-level live sync** of the data directory while two daemons may write (SQLite
  corruption risk). See [usage](usage.md#do-not-sync-the-data-directory) and
  [cloud](cloud/README.md) — use backups or `beart-server`, never Syncthing `data.db`.

### Not in local `beartd` (use optional server mode instead)

- **Multi-human team collaboration** — solo-optimized local daemon; teams via future
  self-hosted `beart-server`.
- **Bidirectional live sync** — Tier 3+ federation only; not BRT-36 backup sync.
- **OAuth / SSO** — single local human in personal mode; team auth on server track.

### Optional long-term (not required)

- Self-hosted or third-party **hosted backend**.
- **Agent relay** and **read replica** for cloud agent workflows.
- **Official optional SaaS** — only after self-host reference server is mature.
