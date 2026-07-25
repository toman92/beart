# 08 — Personal → server migration (promote)

> Parent: **BRT-103** / epic **BRT-75**. Option G connected mode.

## Goal

Move an existing personal `beartd` dataset onto **`beart-server`** so multi-device and
cloud agents share one sole writer — without Syncthing `data.db` and without forking the
audit chain.

## Audit-chain semantics (locked)

| Decision | Behavior |
|----------|----------|
| What moves | The personal **SQLite file** (`data.db`) plus the **HMAC key** |
| Chain | **Preserved** — same key, same `activities` rows, `beart audit verify` continues to pass |
| Not done | Logical re-import that rewrites activities under a new genesis (that would be a new chain) |
| Two writers | **Forbidden** — promote refuses a non-empty destination tenant; personal side gets a `PROMOTED_TO_SERVER` marker |

After promote, the **server** is the only live writer for that dataset. Keep the personal
daemon stopped (or point clients at `BEART_REMOTE` only). Do not open the old personal DB
and the server tenant as two writers.

## Prerequisites

1. Personal install healthy (`beart doctor`, backups optional but recommended).
2. **`beartd` stopped** (promote refuses if the personal socket still accepts connections).
3. **`beart-server` stopped** (or not yet started) for the target tenant.
4. Target tenant has **no** existing `data.db` with activities. A leftover bootstrap stub must
   be removed (or `--force` only to replace an empty stub — never a populated tenant).

## CLI

```bash
# Stop personal daemon
systemctl --user stop beart-daemon

# Promote into server data dir (reads HMAC key from personal config.toml)
beart server promote --server-data-dir /var/lib/beart-server --tenant default

# Start server
beart-server -data-dir /var/lib/beart-server -tls-cert … -tls-key … -listen 127.0.0.1:8443

# Clients
export BEART_REMOTE=tls://beart.example:8443
export BEART_AGENT_TOKEN=bt_…   # existing agent from promoted DB, or mint a new one later
beart doctor
```

Optional flags:

- `--source-db PATH` — override personal `data.db`
- `--force` — replace an empty bootstrap stub only (still refuses tenants with activities)

## Failure modes

| Situation | Result |
|-----------|--------|
| Personal daemon still up | Refuse |
| Destination has activities | Refuse (two-writer / fork hazard) |
| Destination bootstrap stub exists | Refuse unless `--force` |
| Source fails `PRAGMA integrity_check` | Refuse |
| Second promote into same tenant | Refuse |

## Server backups

After promote, use the same integrity-gated backup approach as personal mode on the
**server host** (copy/verify tenant `data.db` while the sole writer coordinates). Encrypted
offsite remains **BRT-36**. Do not live-sync the tenant directory.

## See also

- [03-security-model.md](03-security-model.md) §10 (migration acceptance)
- [05-ux-local-cloud.md](05-ux-local-cloud.md)
- [usage.md](../usage.md#connected-mode-cloud)
