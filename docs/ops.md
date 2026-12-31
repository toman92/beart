# Operations

> Decisions: D-08 (migrations), D-22 (hardening/secret redaction), D-23 (backups),
> D-24 (logging/observability), D-25 (config/CLI/first-run), D-26 (versioning/distro).

## 1. Config schema (D-25)

`~/.config/local-tracker/config.toml` (0600). Documented + **validated on load,
fail-fast** on any invalid field. Built-in defaults; this file overrides. CLI flags
override config per-invocation for management commands.

```toml
[daemon]
socket_path = ""          # default: $XDG_RUNTIME_DIR/local-tracker/core.sock
data_dir = ""              # default: $XDG_DATA_HOME/local-tracker
idle_timeout = "5m"
max_connections = 64
request_timeout = "30s"

[limits]
frame_max = "4MiB"
body_max = "64KiB"
title_max = 512            # chars
max_nesting_depth = 10

[rate_limit]
enabled = false
per_actor_writes_per_min = 0   # 0 = unset; set when enabled

[backup]
enabled = true
schedule = "0 3 * * 0"      # weekly Sunday 03:00 (cron)
keep = 8

[logging]
level = "info"             # debug | info | warn | error
format = "json"             # json | logfmt

[policy]
default_auto_complete_parent = "review"   # review | done | off
default_auto_reopen_parent = true
forbid_done_to_backlog = true

[security]
hmac_key_file = ""         # default: in config (0600) or keyring
fail_closed_on_tamper = false
audit_verify_schedule = "0 4 * * *"        # daily 04:00 cron full verify
```

Validation rules (enforced at load):
- enums match allowed sets; durations parse (`5m`, `30s`, `4MiB` etc.);
- numeric ranges (max_connections 1..1024, keep 1..1000, max_nesting_depth 1..100);
- cron expressions parse.
On any invalid field: abort startup with a clear error naming the field + reason.

## 2. CLI (`beart`) (D-25)

```
beart init [--systemd]            # first-run bootstrap (token+key+install_id+db+migration+unit)
beart daemon                      # run daemon in foreground (non-systemd)
beart status                      # daemon health/status (also: JSON-RPC daemon.status)
beart backup                      # manual online backup trigger
beart restore <snapshot>          # stop daemon, replace data.db, restart
beart agent add <name> [--caps <json>|-]   # mint agent token (printed ONCE)
beart agent list                  # list actors (redacted tokens)
beart agent revoke <id>           # disable an agent
beart audit verify                 # verify the HMAC chain (exit 0/1/2)
beart migrate                     # run pending migrations (also auto at startup)
beart config show                 # print effective config (secrets redacted)
beart config validate             # validate config.toml, exit 1 on error
beart doctor                      # health check: config, db, socket, daemon, binaries
beart upgrade --bin-dir <path>    # install/replace binaries (safe while beart-mcp runs)
beart upgrade check               # check GitHub for newer release (off-by-default opt-in)

# thin CRUD subcommands (use user token; for scripting)
beart issue create|list|deleted|get|update|state|delete|restore ...
beart project create|list|get|update|delete|restore ...
beart label create|list|assign|unassign|dedupe ...
beart iteration create|list|delete ...
beart search "<query>"
beart activity list [--issue <key>] [--limit N] [--cursor <activity-id>]
```

- Management commands read the user token from config; CRUD subcommands use it for
  `session.hello`.
- `beart config show` redacts secrets (`bt_****`).
- Exit codes: 0 success; 1 generic error; 2 usage error; for `audit verify`: 0 clean,
  1 broken, 2 error.

## 3. First-run (`beart init`) (D-25)

A single command bootstraps everything:

1. Resolve + create XDG dirs (`~/.config/local-tracker`, `~/.local/share/local-tracker`)
   with 0700; set `umask 0077`.
2. Generate `install_id` (UUID v7) + HMAC `key` (32 bytes) + user token (`bt_<base64url>`).
3. Write `config.toml` (0600) with the HMAC key + user token + defaults.
4. Create `data.db` (0600), apply pragmas (D-05), run migration 001, seed the `actors`
   user row (token_hash = SHA-256(user token), capabilities `["*"]`), write chain
   genesis + `chain_meta`.
5. Optionally (`--systemd`) install `deploy/systemd/beart-daemon.service` to
   `~/.config/systemd/user/` + `systemctl --user daemon-reload`.
6. Print next steps: `systemctl --user enable --now beart-daemon` and the agent-minting
   command.

Idempotent: if already initialized, `init` reports so and refuses to overwrite secrets
unless `--force` (with a confirmation).

## 4. Backups & durability (D-23, BRT-36)

- **Online backup** via SQLite `VACUUM INTO`: on startup (cheap, consistent) +
  on the configured cron schedule (default weekly Sunday 03:00) + on `beart backup`.
- **Retention**: keep last `keep` (default 8); older pruned; backups 0600 in
  `~/.local/share/local-tracker/backups/data-<ISO8601>.db`.
- **Integrity**: each backup verified immediately — `PRAGMA integrity_check` +
  HMAC audit chain verify — before considered good; corrupt backups logged + removed
  (not counted toward retention).
- **Restore**: `beart restore <snapshot>` — stops the daemon (via systemd or by being
  the only writer), replaces `data.db` (renames old to `.bak`), restarts; warns if the
  target DB is newer than the snapshot (prompts for `--force`).
- Config: `backup.enabled`, `backup.schedule`, `backup.keep`.
- **Offsite (opt-in, default off)** — `[offsite]` after local verify succeeds:
  - `backend = "restic"` (preferred; native encryption) or `"rclone"`
  - Push runs **after** the backup lock is released (never holds the writer path)
  - `include_config = true` by default — stages `config.toml` (HMAC key /
    user token) into the encrypted restic snapshot. Treat restic password / rclone
    credentials with the same care as the HMAC key.
  - For **rclone**, set `assume_encrypted = true` and use an encrypted remote
    (e.g. rclone crypt) when shipping key material.
  - Local backup succeeds even if offsite fails; `beart backup` exits non-zero on
    offsite failure so schedulers notice. `daemon.status` exposes `last_offsite`.
- **Never live-sync the data directory** (Syncthing / Dropbox / NFS/SMB / shared
  folders under `data.db`). Unsupported and unsafe — SQLite wants local disk and one
  writer process. Use online backups for durability and [`beart-server`](self-host.md)
  for multi-device / cloud agents. `beart doctor` warns if sync markers appear under
  the data dir.

### Offsite example (restic → S3)

```toml
[offsite]
enabled = true
backend = "restic"
repository = "s3:my-bucket/beart-backups"
password_file = "/home/you/.config/local-tracker/restic.pw"
include_config = true
timeout = "30m"
```

Ensure `restic` is on `PATH` (or set `binary`). Init the repo once (`restic init`)
outside Beart. Restores: `restic restore` the snapshot, then `beart restore` the
`data.db` file; restore `config.toml` beside it if included.

## 5. Logging & observability (D-24)

- **Sink**: daemon → **journald** (systemd user unit → rotation + `journalctl` querying
  for free); CLI → stderr.
- **Format**: structured (Go `slog`, JSON or logfmt per config); queryable fields
  (`actor_id`, `method`, `duration`, `error_code`).
- **Levels**: from config (default info).
- **Content logged**: startup/shutdown; migration version+result; auth attempts
  (success/fail **without** the token, with `actor_id`); capability denials; rate-limit
  hits; errors; chain integrity (startup + periodic); backup results; slow-query
  warnings (> configurable ms).
- **Redact**: never log tokens, the HMAC key, or full bodies (truncate to ~64 chars).
- **Health/status**: `daemon.status` JSON-RPC method + `beart status` CLI returning
  `{ version, uptime, conn_count, db_size_bytes, last_backup: {at, ok},
  schema_version, chain_status: "ok"|"broken", protocol_version_range }`.
- **Metrics** (Prometheus) — roadmap, not v1.
- The HMAC audit chain is the **authoritative** activity log; journald is
  operational/health — two distinct logs.

## 6. Versioning, distribution & updates (D-26)

### Product versioning

A **single semver** for the coupled daemon+MCP+CLI+TUI (shared protocol contract, one
release tag, e.g. 0.1.0 → 1.0.0). Daemon reports it in `daemon.status` + MCP server
capabilities.

### Protocol versioning

A `protocol_version` integer **negotiated** in `session.hello`. Daemon supports a
contiguous range `[min, max]`; rejects mismatches with `E_PROTOCOL_VERSION` +
`{supported:[min,max]}` and closes the connection. Bump on breaking JSON-RPC changes;
keep method additions **additive** (new optional fields) so older clients keep working.

### Distribution

- **Release binaries**: `.github/workflows/release.yml` runs on every `v*` tag and builds
  Linux amd64 + arm64 assets `beart-linux-<arch>`, `beartd-linux-<arch>`,
  `beart-mcp-linux-<arch>`, and `beart-tui-linux-<arch>`. Go binaries are static
  (`CGO_ENABLED=0`, `-trimpath`; modernc SQLite is pure Go). The workflow publishes them
  with a `SHA256SUMS` file to a GitHub Release.
- **Not yet provided:** release signatures (cosign) and SLSA provenance. Do not rely on
  either. `SHA256SUMS` is served from the same release as the binaries, so it detects
  corrupted or partial downloads, not a compromised release.
- `deploy/install.sh` downloads those assets for the chosen tag, verifies them against
  `SHA256SUMS`, and installs them with the systemd unit (or runs `beart init --systemd`).
- **Distro packaging** (Arch AUR, Fedora COPR, Debian) — roadmap.
- **Flatpak avoided** (awkward for a UDS user daemon needing socket/filesystem access).

### Updates

- **Development / git checkout**: `./deploy/upgrade.sh [--tui] [--restart-mcp]` — builds,
  unlink-and-replaces binaries in `~/.local/bin`, disables legacy socket activation,
  restarts the daemon, optionally kills stale `beart-mcp`, runs `beart doctor`.
- **Installed CLI**: `beart upgrade --bin-dir ./bin [--tui] [--restart-mcp]` after building
  into a directory.
- **Release install**: re-run `deploy/install.sh <new-tag>` (same safe install path).
- Manual fallback: stop daemon, replace binaries, `systemctl --user start beart-daemon`.
- Migrations auto-run forward-only on restart (D-08) and **compose across any version
  jump** (all pending migrations run in order) — so v0.1 → v0.5 just works.
- Downgrade unsupported (restore from backup).
- Optional `beart upgrade check` checks GitHub releases; **off by default** (no
  telemetry, no automatic network calls in v1).

## 7. systemd unit (D-22)

`deploy/systemd/beart-daemon.service` — user unit with sandboxing directives in
`security.md §10`. The daemon binds the UDS at
`$XDG_RUNTIME_DIR/local-tracker/core.sock` on startup (`RuntimeDirectory=local-tracker`).
Start with `systemctl --user enable --now beart-daemon` (not socket activation — legacy
`beart-daemon.socket` is disabled on upgrade). `Type=simple`; auto-restart on crash
(`Restart=on-failure`).

## 8. Migrations (D-08)

- See `schema.md` for the application mechanics. Migrations are forward-only, run in one
  transaction each at startup before the listener accepts connections, tracked via
  `PRAGMA user_version` + the `schema_migrations` table.
- On failure: abort startup, log clearly, instruct to restore from backup.
- `beart migrate` runs them manually (same path as startup).

## 9. Operational runbooks (v1 essentials)

- **Daemon won't start**: check `journalctl --user -u beart-daemon`; most likely a
  failed migration (restore from backup) or invalid config (`beart config validate`).
- **Audit tamper detected**: daemon is read-only; run `beart audit verify` to find the
  first broken link; if legitimate corruption, restore from the last good backup
  (integrity-verified) + re-apply any missing state from journald/notes.
- **Agent gone rogue**: `beart agent revoke <id>` immediately; review its actions via
  `beart activity list --actor <id>` (filter by actor_id) + the audit chain.
- **Restore**: `beart restore <backup>`; if newer data exists, `--force` after
  confirming the backup is what you want.
