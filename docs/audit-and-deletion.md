# Audit Chain & Deletion Semantics

> Decisions: D-04 (HMAC chain), D-22 (tamper response), D-24 (logging distinction),
> D-29 (deletion/audit completeness).

## 1. Threat model (be honest — D-04)

The audit chain is **tamper-evident**, not tamper-proof:

- **Defends against**: DB-row-level edits (rewriting/deleting an `activities` row),
  accidental corruption, torn writes, and naive tampering that doesn't recompute the
  chain.
- **Does NOT defend against**: full-filesystem compromise — an attacker with file
  access can rewrite DB rows **and** the HMAC key in `config.toml`, then recompute a
  valid-looking chain.

This limitation **must be documented** in user-facing docs. Roadmap mitigations:
out-of-DB anchor (libsecret/HSM/remote notary) + Ed25519 signatures for exportable,
third-party-verifiable audit logs.

## 2. Chain design (D-04)

**HMAC-SHA256 global chain** — a single append-only log across **all** issues **and**
system events, in the unified `activities` table.

### Per-row fields

```
current_hash = HMAC-SHA256(key, prev_hash || canonical_json(activity_fields))
prev_hash    = previous activity's current_hash (NULL for genesis)
```

`activity_fields` (canonical JSON, fixed field order, no whitespace, UTC ISO-8601 ms):
`{ id, issue_id, actor_id, scope, event_type, field_changed, old_value, new_value,
created_at }`. `old_value`/`new_value` are null-aware; large values (e.g. full
description) are **truncated** in the chain to keep it compact (store the hash of large
values + a reference; full bodies live in `issues`/`issue_comments`). The exact
truncation policy is a constant in `internal/core`.

### Genesis

At first-run, after creating `install_id` (random UUID) + the HMAC `key`:

```
genesis.current_hash = HMAC-SHA256(key, "" || canonical_json({genesis, install_id}))
genesis.prev_hash    = NULL
genesis.event_type   = "chain_genesis"
```
`chain_meta` is updated: `install_id`, `last_hash = genesis.current_hash`,
`last_activity_id = genesis.id`.

### Key storage

- `install_id` + HMAC `key` generated at first-run (`beart init`).
- Stored in `config.toml` (0600) under `[security]`, or in the system keyring via
  libsecret if available (file fallback). The key file path is configurable
  (`hmac_key_file`).
- **Never logged** (D-22, D-24).

## 3. Append protocol (writer goroutine, D-05)

Every mutation that should be audited runs in the writer transaction:

1. Read `chain_meta.last_hash` + `last_activity_id` (single row, locked by the txn).
2. Build the canonical-JSON `activity_fields` for the event.
3. Compute `current_hash = HMAC(key, last_hash || canonical_json(activity_fields))`.
4. Insert the `activities` row with `prev_hash = last_hash`, `current_hash`.
5. Update `chain_meta.last_hash = current_hash`, `last_activity_id = new_id`.
6. (Commit; the writer is serialized so the chain head is never read concurrently by
   another writer — D-05.)

Multiple events in one logical mutation (e.g. a state change that triggers rollups) each
get their own chained row, computed sequentially within the same txn (each uses the
previous row's `current_hash` as its `prev_hash`).

## 4. Verification (`beart audit verify` / `audit.verify`)

Walks `activities` in chain order (by `created_at, id` — but the chain is defined by
`prev_hash` linkage, so verify walks by following `prev_hash` pointers / `id` order):

1. Load `chain_meta.install_id`, recompute genesis, verify it matches the first row
   (`prev_hash IS NULL`).
2. For each subsequent row: recompute `HMAC(key, prev_hash || canonical_json(fields))`
   and compare to `current_hash`.
   - Mismatch → record the first broken link + affected issue(s) (if `issue_id` set).
3. Verify `prev_hash` of row N+1 == `current_hash` of row N (linkage integrity).
4. Verify `chain_meta.last_hash` matches the last row's `current_hash`.
5. Report: `{ ok: bool, verified_count: N, first_broken_activity_id: ...|null,
   broken_count: M, affected_issue_ids: [...] }`.

Exit codes for the CLI: 0 = clean, 1 = broken link(s), 2 = error running verify.

## 5. Startup tamper response (D-22)

On daemon startup, **before** accepting connections:

1. Run `audit.verify` (cheap relative to startup; for very large chains, verify a
   configurable tail window at startup + full verify via cron — see below).
2. If clean → start normally (read/write).
3. If a broken link is detected:
   - Default: start in **read-only** mode (recoverable). All write methods return
     `E_AUDIT_TAMPER` with `{first_broken_activity_id}`. Reads still work so the user can
     export/inspect/verify. Log prominently (journald, level=warn/error). `daemon.status`
     reports `chain_status: "broken"`.
   - Config option `[security] fail_closed_on_tamper = true` → refuse to start at all
     (strictest; user must restore from backup).
4. Periodic full verification: a configurable cron (default daily) runs `audit.verify`
   and logs the result; a newly-detected break flips the daemon to read-only.

> Startup window vs full verify: for v1, run a full verify at startup (chains stay small
> for a single-user tracker). If startup latency exceeds the cold-start budget (<200ms,
> D-27), switch to verifying only the tail (last N rows) at startup + full verify on the
> daily cron. Measure first.

## 6. Deletion semantics (D-29)

The original sketch set `ON DELETE CASCADE` on activities, which **breaks the global
chain** on any deletion. v1 resolves this with soft-delete + a unified chain.

### Issues — soft delete

- `issue.delete` sets `deleted_at` + `deleted_by` (actor_id); the row + its activities
  **persist**, so the global HMAC chain stays intact and a `restore` can undelete.
- Queries filter `deleted_at IS NULL` unless the caller passes `filter.deleted = true`
  (user-only capability).
- Physical purge (hard delete) is a separate **admin op on roadmap**, to be run only
  after a verified backup; purge must recompute/relate the chain carefully (see §7).

### Parent soft-delete — re-parent children

- Before marking a parent `deleted_at`, **re-parent** its direct children to the
  grandparent (or top-level if none) in the app layer.
- Each re-parent is recorded as a `reparent` audit event.
- Prevents surprising mass data loss (vs cascade-deleting a whole subtree).
- The `parent_id ON DELETE CASCADE` FK is a last-resort integrity backstop only; it does
  not fire in normal v1 operation (soft-delete).

### Projects — soft delete (archive)

- `project.delete` sets `deleted_at` + `deleted_by`; the project + its issues +
  activities persist (chain intact). `project.restore` undeletes.
- Hard purge is roadmap (admin, post-backup).

### Iterations & labels — hard delete OK

- `iteration.delete` sets `issues.iteration_id = NULL` (ON DELETE SET NULL) — does not
  touch the issue chain — + emits a `delete_iteration` **system** event (scope=system,
  issue_id NULL) into the chain.
- `label.delete` cascades the `issue_labels` junction — does not touch the issue chain
  — + emits a `delete_label` system event.
- These are safe because the chain records the **event** (structural), not dependent on
  the row existing.

### Comments — hard delete OK (but audited)

- `comment.delete` removes the `issue_comments` row but records a `delete_comment`
  event in the issue-scoped chain (issue_id set, carrying the comment_id in
  `field_changed`). The chain row persists, so tamper-evidence is preserved; the body is
  gone (edit-history is roadmap). The `issue_comments ON DELETE CASCADE` is fine here
  because comments are not part of the chain itself.

### Agents — revoke, never delete

- `agent.revoke` sets `actors.enabled = 0` (never deletes the row, preserving
  attribution history) + emits an `agent_revoked` system event.
- Hard-deleting an actor would break `activities.actor_id` RESTRICT FK and lose
  attribution; the row stays, only `enabled` flips.

## 7. Unified activities table (D-29)

`issue_activities` is generalized into a single `activities` table:

```
activities(id, issue_id NULLABLE, actor_id, scope {issue|system}, event_type,
           field_changed, old_value, new_value, created_at, prev_hash, current_hash)
```

- `issue_id` is **nullable**: system events (project/iteration/label/agent create/delete,
  agent token issued/revoked, chain genesis) have `issue_id = NULL` and
  `scope = 'system'`.
- Issue events have `issue_id` set and `scope = 'issue'`.
- **All** rows share the **same global HMAC chain** — a rogue agent revoking another
  agent or deleting a project is exactly what an "audited" product must capture.
- One unified table is simpler to verify than two chains. `audit.verify` walks the
  single table in chain order.

## 8. Physical purge (roadmap, admin only)

When implemented: must (a) run only after a verified backup, (b) require the `user`
actor (capability), (c) for each purged issue remove its activity rows **and** re-link
the chain by recomputing `prev_hash`/`current_hash` for all subsequent rows, (d)
re-verify the chain, (e) record a `purge` system event. This is destructive + complex, so
it is deferred to roadmap; v1 keeps everything (soft-deleted rows are cheap in SQLite).

## 9. Relationship to operational logging (D-24)

Two **distinct** logs:
- **`activities` (HMAC chain)**: authoritative, tamper-evident record of issue + system
  events (who did what to which entity).
- **journald**: operational/health (daemon startup, auth attempts, errors, backups,
  chain integrity results, slow queries). Not tamper-evident, not part of the chain.
