# Security

Security model for Beart in both deployment modes:

- **Personal (local) mode:** one user's `beartd` daemon on a single machine, reached over a
  Unix socket.
- **Connected mode:** one `beart-server` reached over TLS by several devices and agents
  (see [connect-remote.md](connect-remote.md) and [self-host.md](self-host.md)).

Never live-sync `data.db` (Syncthing etc.): [usage.md](usage.md#do-not-sync-the-data-directory).

## 1. Threat model

### 1.1 Personal mode

The local socket file is owned by the user (mode `0600`). Only processes running as that user
can connect. In priority order:

1. **Buggy or rogue AI agent** doing destructive or out-of-scope operations (delete a project,
   rewrite audit history, mass-mutate). Mitigated by per-agent tokens and capabilities
   (D-02/D-03), a destructive deny-set, and rate limiting (D-13).
2. **Data corruption / torn writes.** WAL + `synchronous=NORMAL`, atomic writer transactions
   (D-05), online backups with integrity checks (D-23), chain integrity checks (D-04).
3. **Audit-trail tampering** by someone with database-row access but not full filesystem
   access. A tamper-evident HMAC chain plus `beart audit verify` and read-only-on-tamper (D-22).
   **Limitation:** full-filesystem compromise defeats the HMAC, since the attacker can rewrite
   rows, the key, and the chain. Roadmap: out-of-DB anchor and Ed25519 signatures.

### 1.2 Connected mode

Everything in 1.1 still applies to the server's data and audit chain. Connected mode adds
these threats, which are **in scope**:

| # | Threat | Where it lands | Mitigation today | Residual risk |
|---|--------|----------------|------------------|---------------|
| C1 | Network eavesdropping or tampering on the path between client and server | Client ↔ `beart-server` TCP | Server refuses plaintext and requires **TLS 1.3** (`MinVersion`). The TUI and CLI verify the server certificate against the system trust store. No certificate-verification bypass exists in the client. | A certificate that is trusted by the system store (for example a rogue CA on the client) can be used to intercept. No certificate pinning. |
| C2 | Stolen or replayed bearer token | Any client or log that sees a token | Tokens are 256-bit random values (`bt_<base64url>`). The server stores only **SHA-256 hashes**. Tokens are shown once at mint time. Revocation takes effect immediately (`beart agent revoke`, `beart user revoke`). | **Tokens do not expire.** Anyone who gets a live token can use it until it is revoked. There is no per-request signing and no second factor. Treat tokens like passwords. |
| C3 | Exposed listener reached from the internet or an untrusted network | `beart-server` listen socket | Default listen is `127.0.0.1:8443`. The Pi guide binds to the Tailscale address. Plaintext listening is refused. | Binding a public interface and opening a firewall hole is the operator's decision. Tailscale or a reverse proxy with its own access controls is recommended. |
| C4 | Abusive or runaway client (authenticated, or unauthenticated until the session starts) | Server request path | Max frame size 4 MiB, max 64 concurrent connections, per-request deadline 30 s, idle read timeout 5 m, remote rate limit (default **120 requests/minute**, always on). Every connection authenticates with `session.hello` before any other method. | An authenticated user with rights to write can still create a lot of data within the rate limit. |
| C5 | Bootstrap tokens left on disk | Tenant directory on the server | Bootstrap admin and user tokens are written to `bootstrap-agent.token` and `bootstrap-user.token` in the tenant directory. The server prints the paths. | These files are **plaintext** until an operator copies the tokens and deletes the files. Delete them after first use. |
| C6 | Personal token sent to a server by mistake | Client config fallback | The `beart` CLI and `beart-tui` read a `user_token` from the local `config.toml` when no token env var is set. | In connected mode, that is the **personal daemon's** token. Set `BEART_AGENT_TOKEN` or `BEART_TOKEN` explicitly so the local token is not used on a shared server. |
| C7 | Server-side copy of the HMAC key | `beart server promote` | `promote` writes the HMAC key to the server's tenant directory with mode `0600`. | Anyone who can read the server's data directory can rewrite and re-sign the audit chain, as in 1.1 item 3. |
| C8 | Data at rest on the server | Server disk, backups | `data.db` and config are `0600`/`0700`. The server runs under a dedicated user with systemd hardening. | **No application-level encryption at rest.** Use full-disk encryption and protect backups. |
| C9 | Weak or missing identity | All remote access | Human and agent identities are tokens. Agent identity is self-declared attribution. | **No SSO, OIDC, or MFA yet** (OIDC/IdP is a follow-on, BRT-108). Anyone with a human token is that human. |

Out of scope for connected mode: denial of service by a determined network attacker against a
public listener (use Tailscale or a firewall), compromise of a client machine (tokens in env
vars and MCP host configs are then exposed), and side channels on the server host.

## 2. Authentication (D-03)

- **Every connection authenticates as its first frame** (`session.hello` with a token). No
  other methods are honored until it succeeds. See `protocol.md §2`.
- **User token:** generated at first run into `config.toml` (0600) with unrestricted
  capabilities (`["*"]`). The TUI and CLI read it from config unless an env var is set.
- **Agent tokens:** minted with `beart agent add <name> [--caps ...]` and printed **once**.
  Stored as **SHA-256** hashes in `actors.token_hash`. High-entropy tokens make a fast hash
  acceptable; Argon2 is not needed. Format: `bt_<base64url(32 bytes)>`.
- **Human tokens (connected mode):** minted with `beart user add <name>` against a server
  (see [usage.md](usage.md#users-connected-mode)).
- **Revocation:** `beart agent revoke <id>` and `beart user revoke <id>` set `enabled = 0`.
  Rows are never deleted, which preserves attribution (D-29). Agent revocation also emits an
  `agent_revoked` system event.
- **Rotation:** `beart agent rotate-token <id>` / `beart user rotate-token <id>` replace the
  token of an enabled actor and print the new one **once**. The actor keeps its id, name and
  capabilities; the old token stops working immediately (open sessions fail on their next
  request). Emits an `agent_token_rotated` / `human_token_rotated` system event, which never
  contains the token or its hash. Revoked actors cannot be rotated. If you rotate the token
  your own CLI or TUI uses, update `config.toml` or `BEART_AGENT_TOKEN` yourself.
- **Personal-mode boundary:** UDS `0600` plus the OS user is the only real authentication
  boundary. Agent identity is self-declared and informational, because a local user trusts
  their own processes.

## 3. Capabilities (D-02, D-17)

Per-actor JSON in `actors.capabilities`: a **method-prefix allow-list** plus a **destructive
deny-set**.

```json
{
  "allow": ["issue.*", "dependency.*", "comment.*", "label.*", "search.*",
            "iteration.*", "project.*", "audit.list_activities"],
  "deny":  ["project.restore", "issue.restore", "issue.reparent",
            "agent.*", "daemon.*", "audit.verify"]
}
```

- **Default agent** (minted by `beart agent add`): full MCP tool surface. Create, update, and
  delete issues and projects; comments; labels; iterations; dependencies; search. It **cannot**
  restore soft-deleted rows, reparent issues, manage agents or the daemon, or verify the audit
  chain.
- **User actor:** `["*"]` (unrestricted).
- **Enforcement location:** the **daemon** (or `beart-server`) is the source of truth for each
  token. The MCP server lists every tool in `tools/list`. `tools/call` and the daemon return
  `E_CAPABILITY_DENIED` when the token lacks permission.
- Capabilities match by method **prefix**. `deny` wins over `allow`.

## 4. Limits & DoS guards (D-13)

See `protocol.md §4`. Summary: max frame 4 MiB; title 512 chars; body 64 KiB; max 64
concurrent connections; per-request deadline 30 s; idle read timeout 5 m; remote rate limit
(120/min default). All input is validated before any database write.

## 5. SQLite driver (D-22)

`modernc.org/sqlite` is **pure Go, no cgo**: reproducible static builds, no C toolchain,
smaller attack surface, easier cross-compile. Performance is ample at single-user scale.
(mattn/go-sqlite3 with cgo is faster but needs a C compiler and makes reproducible builds
harder.)

## 6. Startup tamper response (D-22)

See `audit-and-deletion.md §5`. Default: read-only mode on detected chain break (recoverable).
Config `fail_closed_on_tamper` refuses to start instead.

## 7. File permissions & secrets (D-22)

- The daemon sets `umask 0077`. `data.db`, `config.toml`, the socket, and migrations are
  0600/0700 and owned by the user.
- Tokens are stored as SHA-256 hashes. The HMAC key lives in `config.toml` (0600) or in the
  keyring (libsecret, if available).
- **Never log** tokens, the HMAC key, or full issue/comment bodies (truncate to ~64 chars).
  Redact in all log lines (D-24).

## 8. SQL injection (D-22)

- **Parameterized queries and prepared statements only.** No string interpolation into SQL.
  `gosec` and code review enforce this.
- FTS5 `MATCH` queries use parameterized bindings. User search terms are never concatenated
  into SQL.

## 9. Supply chain (D-22, D-26)

- Dependencies are pinned in `go.sum` and `Cargo.lock`. The dependency set is kept minimal.
- `govulncheck`, `gosec`, `clippy -D warnings`, and `cargo fmt --check` run in CI.
- Builds use `-trimpath` and a pinned Go version. Go binaries are static (`CGO_ENABLED=0`).
- **Release artifacts** are built by `.github/workflows/release.yml` and published with a
  `SHA256SUMS` file. **Release signatures (cosign) and SLSA provenance are not implemented.**
  Do not assume either exists. `SHA256SUMS` detects corrupted or partial downloads but does not
  protect against a compromised release.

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

- The binary path is `%h/.local/bin/beartd` (user-local install). `ProtectHome=false` lets
  systemd execute it.
- It drops all Linux capabilities, restricts sockets to the `AF_UNIX` family, writes only the
  data and config directories, denies writable-and-executable memory (W^X), and limits system
  calls to the `@system-service` set.
- The runtime socket lives in `$XDG_RUNTIME_DIR/local-tracker/` via `RuntimeDirectory` (0700),
  created when `beartd` starts.

`deploy/systemd/beart-server.service` runs the server as a dedicated `beart` user with
`NoNewPrivileges`, `PrivateTmp`, `ProtectSystem=strict`, and `ProtectHome=true`. It listens on
loopback by default.

## 11. No file storage in v1 (D-22)

- No attachments in v1, so there is **no path-traversal surface**. When attachments are added
  (roadmap), store them by **content hash** (for example `attachments/sha256/...`), never by
  user filenames. Serve them through a method, and never expose filesystem paths.

## 12. Secrets in config (D-22)

- `config.toml` is 0600 and owned by the user. The HMAC key and the user token live there (or
  in the keyring). Agent tokens are **never** stored in cleartext. Only their SHA-256 hash is in
  the database, and the cleartext is shown once at mint time.
- `beart config show` **redacts** secrets (shows `bt_****`).
- Manual backups of `config.toml` must be protected by the user. The daemon does not back up
  config automatically (only `data.db`, D-23).

## 13. Audit vs operational logging (D-24)

Two distinct logs; see `audit-and-deletion.md §9`:

- `activities` (HMAC chain): authoritative and tamper-evident.
- journald: operational and health data, not tamper-evident.

## 14. Operator checklist for connected mode

- Serve TLS 1.3 with a certificate the clients' system trust store accepts (Let's Encrypt or
  a Tailscale certificate). Keep the private key 0600.
- Bind to loopback or the Tailscale interface unless you have a reason to do otherwise.
- After the first run, copy `bootstrap-*.token` out of the tenant directory and delete the
  files.
- Mint a separate human token for each person and a separate agent token for each agent.
  Revoke any token you stop using.
- Set `BEART_AGENT_TOKEN` or `BEART_TOKEN` on clients so the personal `user_token` in local
  config is not used against a shared server (see C6).
- Keep `data.db` and backups on encrypted storage. Beart does not encrypt data at rest.
