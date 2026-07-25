# 03 — Security model (cloud / connected mode)

> Parent: **BRT-92**. Extends `docs/security.md` (local) for remote access and `beart-server`.
> Does **not** weaken D-22 sandbox without explicit design.
> **Revision 2:** primary threat surface is **TLS server + cloud agent hosts**, not home-PC relay MVP.

## 1. Threat model expansion

### Still in scope (local / personal)

1. Rogue/buggy agent (capability abuse).
2. Corruption / torn writes.
3. DB-row tampering without FS compromise (HMAC).

### New threats (connected / `beart-server`)

| Threat | Severity | Mitigation direction |
|--------|----------|----------------------|
| Network eavesdropping | High | TLS 1.3 only for remote; never cleartext tokens |
| Token theft from cloud MCP host env | High | Dedicated low-cap agent; revoke; expiry; never put user token in cloud |
| WAN-exposed unauthenticated listen | Critical | Forbidden; no anonymous methods; fail closed |
| Confused deputy (proxy/relay) | High | Any forwarder must not elevate; auth still at writer (`session.hello`) |
| Multi-tenant data leak (hosted / multi-tenant self-host) | Critical | Tenant isolation at storage + every query; separate DB files initially |
| Privilege escalation via capability forgery | Critical | Caps enforced server-side only; clients cannot self-assert caps |
| Audit key / HMAC key exfiltration | High | Key stays on writer host; encrypt backups; restrict admin RPCs |
| Server host compromise | Critical | Disk encryption recommended; minimal OS; secrets in files 0600 / secret store |
| TLS misconfig (expired cert, weak ciphers) | High | Modern defaults; ACME or pinned certs; doctor checks |
| DoS via remote writers | Medium | Rate limits + connection caps; stricter remote defaults |
| Supply-chain / malicious MCP binary on cloud host | Medium | Scoped tokens limit blast radius; revoke UX |
| Backup restore to wrong tenant | High | Tenant-bound backup metadata; restore authorization |
| Version-skew exploit | Medium | Protocol negotiation; reject unsupported |
| Admin token sprawl | High | Separate human admin vs agent tokens; audit all admin actions |

### Explicitly out of scope (honesty limits)

- Nation-state with full control of the writer host + HMAC key.
- Protecting against the OS user who owns personal UDS (same as today).
- Guaranteeing availability if the operator shuts down their only server (document; backups).

## 2. Authentication

| Actor | Personal mode | Connected mode (`beart-server`) |
|-------|---------------|----------------------------------|
| User (TUI/CLI on personal machine) | User token in `config.toml` | Local personal unchanged; remote CLI uses server-issued human or agent credential |
| Agent (local) | `bt_` token | Same |
| Agent (cloud host) | N/A | Dedicated `bt_` agent token over TLS; **never** personal user token |
| Server admin | N/A | Bootstrap admin secret → mint humans/agents; later OIDC |

**Hard rules:**

1. Cloud MCP configs get **agent** tokens only, with deny-set excluding restore / agent admin / audit key export.
2. Transport authentication (TLS client cert / mTLS) is **additive**, never a replacement for `session.hello`.
3. Default install must not listen on `0.0.0.0` without TLS and auth configured.

### Cloud agent without full user credentials

1. On server (or via admin CLI): `beart agent add cursor-cloud --caps …` (server-scoped).
2. Token printed once → cloud host secret store.
3. Later: short-lived tokens / refresh via approval channel (build after long-lived path is secure).
4. Revoke immediately cuts access.

## 3. Authorization

- Writer process remains source of truth (D-17) — `beart-server` in connected mode.
- Capability prefix allow + deny wins — unchanged semantics.
- No client-supplied actor spoofing after hello.
- Multi-human RBAC lives on server (BRT-75 children) — **not** in local `beartd`.

## 4. Encryption

| Layer | Requirement |
|-------|-------------|
| Local UDS | OS credentials + 0600 (unchanged) |
| Client ↔ server | TLS 1.3; verify server identity (CA or pin) |
| At rest (personal DB) | File perms 0600; optional OS disk encryption |
| At rest (server DB) | 0600 + recommend full-disk encryption on host |
| At rest (offsite backup) | restic/age encryption; creds as sensitive as HMAC key |
| In transit (object storage) | Provider TLS + encrypted payload |

**HMAC key** stays on the sole writer host. Proxies never need it.

## 5. Audit integrity

| Scenario | Audit behavior |
|----------|----------------|
| Cloud agent → server | Events append to **server** chain with agent `actor_id` |
| Second laptop → same server | Same chain; sole writer process |
| Two personal `beartd` writers on one restored DB | **Unsupported** |
| Promote personal → server | Migration produces **one** server chain; document whether personal chain is archived vs imported |
| Future hosted multi-tenant | Per-tenant chain (or per-tenant DB) |

**Invariant:** One logical dataset → one chain → one writer process.

## 6. Tenant isolation

- Self-host single-user: one tenant trivial.
- Self-host multi-human / hosted: **SQLite-per-tenant** default (D-CN-06); every RPC bound to tenant from authenticated session.
- Forbidden: cross-tenant queries, shared mutable caches keyed only by issue id, backup restore without tenant check.

## 7. Secret handling

| Secret | Storage | Cloud MCP host? |
|--------|---------|-----------------|
| Personal user token | `config.toml` 0600 | **No** |
| Server admin bootstrap | Server secret file / env once | **No** |
| Agent token | Shown once; hash in DB | Yes — only dedicated agent token |
| HMAC key | Writer host only | **No** (except encrypted backup decision) |
| TLS private key | Server 0600 | **No** |
| Offsite creds | `[offsite]` / env / keyring | Separate from agent tokens |

Never log tokens/keys (D-24). Redact server and client logs.

## 8. Sandbox / deployment

| Component | Network posture |
|-----------|-----------------|
| `beartd` (personal) | Keep `AF_UNIX`-only |
| `beart-server` | Dedicated unit/container; TLS listen; minimal capabilities; no shared socket with untrusted processes |
| Optional demoted relay | Separate process if ever built; never open `beartd` to WAN |

## 9. GDPR / data residency

- Personal mode: data on user disk (strong privacy).
- Self-host server: operator’s responsibility (document).
- Official hosted (BRT-78): retention, export, deletion, region — design hooks now; product later.

## 10. Security acceptance criteria (connected mode — must all pass)

### Transport & expose

- [x] No cleartext agent token on the wire. (TLS 1.3-only listen + dial)
- [x] Default config refuses plaintext remote listen.
- [x] Server identity verification required for clients (`BEART_REMOTE` / config).
- [x] `beartd` personal install still does not listen on WAN. (`RestrictAddressFamilies=AF_UNIX`)

### Authn / authz

- [x] User/personal token never required in cloud MCP config. (docs + UX: **BRT-97** — `beart mcp config` / cloud-agent guides)
- [x] Compromised cloud token → revoke disables actor; no HMAC key exposure. (session re-check on each RPC)
- [x] Caps enforced only on server; deny-set tested for destructive methods.
- [x] Admin actions audited with distinct actor. (**BRT-105** — `human_token_issued` / human mutations)

### Isolation & integrity

- [x] Tenant isolation tests (multi-tenant fixture) — no cross-read/write.
- [x] Audit events from cloud agents attributed correctly on server chain.
- [x] Migration/import does not fork or silently merge two live writers. (**BRT-103** — `beart server promote`)

### Ops & secrets

- [x] Backups encrypted when offsite; restore requires authorization. (**BRT-36** — `[offsite]` restic/rclone; key material via `include_config`)
- [x] Docs state Syncthing/`data.db` sync is unsupported and unsafe. (**BRT-94**)
- [x] Doctor checks: TLS cert validity / handshake when `BEART_REMOTE` set + listen-safety hint (**BRT-106**); token/config file perms + sync markers (**BRT-94**/102)
- [x] Rate limits apply to remote connections.

### Failure

- [x] Auth failure is closed (no data leak in errors).
- [x] Token revoke is effective within defined bound (existing session drop or short TTL).

Automated suite: `go test ./internal/server/ -run TestSec10 -count=1`. Tracked as **BRT-102**.
