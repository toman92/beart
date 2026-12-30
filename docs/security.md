# Security

Developer / operator security model for the local daemon.

> Shared-server operators: [self-host.md](self-host.md), [connect-remote.md](connect-remote.md).
> Never live-sync `data.db` (Syncthing etc.): [usage.md](usage.md#do-not-sync-the-data-directory).

## 1. Threat model

**Single-user local machine.** The local socket file is owned by the user (mode `0600`); **network attackers are out of
scope.** Real threats, in priority:

1. **Buggy/rogue AI agent** doing destructive or out-of-scope operations (delete a
   project, rewrite audit history, mass-mutate). → Mitigated by per-agent tokens +
   capabilities (D-02/D-03), destructive deny-set, rate limiting (D-13).
2. **Data corruption / torn writes.** → WAL + `synchronous=NORMAL`, atomic writer-txn
   (D-05), online backups + integrity check (D-23), chain integrity check (D-04).
3. **Audit-trail tampering** by someone with DB-row access (but not full FS). →
   Tamper-evident HMAC chain + `beart audit verify` + read-only-on-tamper (D-22). **Honest
   limitation:** full-filesystem compromise defeats the HMAC (attacker can rewrite rows
   + key + recompute). Documented; roadmap: out-of-DB anchor + Ed25519 signatures.

## 2. Authentication (D-03)

- **Every connection authenticates as its first frame** (`session.hello` with a token).
  No other methods honored until it succeeds. See `protocol.md §2`.
- **User token**: generated at first-run into `config.toml` (0600); unrestricted
  capabilities (`["*"]`). The TUI/CLI read it from config.
- **Agent tokens**: minted via `beart agent add <name> [--caps ...]`, printed **once** to
  stdout, stored as **SHA-256** hash in `actors.token_hash` (high-entropy tokens → fast
  hash is fine; no Argon2 needed). Format: `bt_<base64url(32 bytes)>`.
- **Revocation**: `agent revoke <id>` sets `actors.enabled = 0` (never deletes the row,
  preserving attribution — D-29) + emits an `agent_revoked` system event.
- **Rotation**: `agent rotate-token <id>` / `user rotate-token <id>` replaces the token of
  an enabled actor and prints the new one **once**. The actor keeps its id, name and
  capabilities; the old token stops working immediately (open sessions fail on their next
  request). Emits an `agent_token_rotated` / `human_token_rotated` system event, which
  never contains the token or its hash. Revoked actors cannot be rotated. If you rotate
  the token your own CLI/TUI uses, update `config.toml` or `BEART_AGENT_TOKEN` yourself.
- **Boundary**: UDS 0600 + OS user is the only real authentication boundary; agent
  identity is self-declared/informational (a local user trusts their own processes).
  Roadmap: stronger per-agent real auth.

## 3. Capabilities (D-02, D-17)

Per-actor JSON in `actors.capabilities`: a **method-prefix allow-list** + a
**destructive deny-set**.

```json
{
  "allow": ["issue.*", "dependency.*", "comment.*", "label.*", "search.*",
            "iteration.*", "project.*", "audit.list_activities"],
  "deny":  ["project.restore", "issue.restore", "issue.reparent",
            "agent.*", "daemon.*", "audit.verify"]
}
```

- **Default agent** (minted by `beart agent add`): full MCP tool surface — create/update/
  delete issues and projects, comments, labels, iterations, dependencies, and search.
  **Cannot** restore soft-deleted rows, reparent issues, manage agents/daemon, or verify
  the audit chain.
- **User** actor: `["*"]` (unrestricted).
- **Enforcement location**: the **daemon** is the source of truth (per token). The MCP
  server lists all tools in `tools/list`; `tools/call` and the daemon return
  `E_CAPABILITY_DENIED` when the token lacks permission.
- Caps are matched by method **prefix**; `deny` wins over `allow`.

## 4. Limits & DoS guards (D-13)

See `protocol.md §4`. Summary: max frame 4 MiB; title 512 chars; body 64 KiB; max 64
concurrent connections; per-request deadline 30 s; idle read timeout 5 m; per-actor
write rate token-bucket (default generous/off). All input validated before any DB write.

## 5. SQLite driver (D-22)

`modernc.org/sqlite` — **pure Go, no cgo**: reproducible static builds, no C toolchain,
smaller attack surface, easier cross-compile. Performance is ample at single-user
scale. (mattn/go-sqlite3 cgo is faster but needs a C compiler + harder reproducible
builds.)

## 6. Startup tamper response (D-22)

See `audit-and-deletion.md §5`. Default: read-only mode on detected chain break
(recoverable); config `fail_closed_on_tamper` for strict refuse-to-start.

## 7. File permissions & secrets (D-22)

- Daemon sets `umask 0077`; `data.db`, `config.toml`, socket, migrations all 0600/0700,
  owned by the user.
- Tokens stored SHA-256-hashed; HMAC key in `config.toml` 0600 or keyring (libsecret if
  available).
- **Never log** tokens, the HMAC key, or full issue/comment bodies (truncate to ~64
  chars). Redact in all log lines (D-24).

## 8. SQL injection (D-22)

- **Parameterized queries / prepared statements only.** No string interpolation into
  SQL. `gosec` + code review enforce.
- FTS5 `MATCH` queries use parameterized bindings; user search terms are never
  concatenated into SQL.

## 9. Supply chain (D-22)

- Pinned deps via `go.sum`; minimal dependency set.
- `govulncheck` + `gosec` in CI (D-27).
- Reproducible builds: `-trimpath`, pinned Go version in CI, static binaries.
- Release artifacts: checksums + cosign signatures + SLSA provenance (D-26).

## 10. systemd sandboxing (D-22)

`deploy/systemd/beart-daemon.service` hardening directives:

```ini
[Service]
Type=simple
ExecStart=%h/.local/bin/beartd daemon

# Sandbox
NoNewPrivileges=true
RestrictAddressFamilies=AF_UNIX
PrivateTmp=true
ProtectSystem=strict
ProtectHome=false
ReadWritePaths=%h/.local/share/local-tracker
ReadWritePaths=%h/.config/local-tracker
RuntimeDirectory=local-tracker
RuntimeDirectoryMode=0700
CapabilityBoundingSet=
AmbientCapabilities=
RestrictNamespaces=true
MemoryDenyWriteExecute=true
LockPersonality=true
ProtectKernelTunables=true
ProtectControlGroups=true
ProtectKernelModules=true
ProtectClock=true
RestrictRealtime=true
RestrictSUIDSGID=true
SystemCallFilter=@system-service
SystemCallFilter=~@privileged @resources @mount
```

- Binary path is `%h/.local/bin/beartd` (user-local install); `ProtectHome=false` so
  systemd can execute it.
- Drops all Linux capabilities; restricts to the UDS family; writes only the data/config
  dirs; denies write+execute memory (W^X); limits syscalls to the `@system-service`
  set.
- The runtime socket lives in `$XDG_RUNTIME_DIR/local-tracker/` via `RuntimeDirectory`
  (0700), created when `beartd` starts.

## 11. No file storage in v1 (D-22)

- No attachments in v1 → **no path-traversal surface**. When attachments are added
  (roadmap), store by **content hash** (e.g. `attachments/sha256/...`), never user
  filenames; serve via a method, never expose filesystem paths.

## 12. Secrets in config (D-22)

- `config.toml` is 0600, owned by the user. The HMAC key + user token live there (or in
  the keyring). Per-agent tokens are **never** stored in cleartext — only their
  SHA-256 hash in the DB; the cleartext is shown once at mint time.
- `beart config show` **redacts** secrets (shows `bt_****`).
- Backups of `config.toml` (manual) must be user-protected; the daemon does not back up
  config automatically (only data.db — D-23). Document this.

## 13. Audit vs operational logging (D-24)

Two distinct logs, see `audit-and-deletion.md §9`:
- `activities` (HMAC chain) — authoritative, tamper-evident.
- journald — operational/health, not tamper-evident.
