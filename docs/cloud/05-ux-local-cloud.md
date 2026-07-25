# 05 — Seamless local ↔ connected UX

> Parent: **BRT-92**. Goal: one mental model for CLI/MCP/TUI in personal or connected mode.
> **Revision 2:** connected mode = `beart-server`, not home-PC relay.

## 1. UX principles

1. **Same tools** — MCP tool names, CLI subcommands, and TUI views unchanged.
2. **Same auth shape** — `session.hello` + `bt_` tokens; no parallel “cloud login” for agent path.
3. **Personal default** — zero config change for users who never enable a server.
4. **Explicit connected** — enabling multi-device/cloud access is intentional with security copy.
5. **Honest limitations** — one writer per dataset; no fake peer merge; no “just Syncthing it.”
6. **Easy setup without insecure defaults** — one documented path (Docker or systemd) that is secure out of the box.

## 2. Connection modes

| Mode | How client finds writer | Who |
|------|-------------------------|-----|
| **Personal** (default) | `BEART_SOCKET_PATH` / XDG UDS → `beartd` | TUI, CLI, local MCP |
| **Connected** | `BEART_REMOTE=tls://host:port` → `beart-server` | Cloud MCP, second laptop, remote CLI |
| **(Niche) Local expose** | Optional demoted relay — **not** primary UX | Travel edge cases only, if ever shipped |

### Proposed env / config (lock names in implementation)

```bash
# Personal (today)
BEART_AGENT_TOKEN=bt_…
BEART_SOCKET_PATH=/run/user/1000/local-tracker/core.sock

# Connected — cloud agent or second laptop
BEART_AGENT_TOKEN=bt_…          # server-scoped dedicated agent
BEART_REMOTE=tls://beart.example:8443
# BEART_SOCKET_PATH unset when BEART_REMOTE set
```

CLI/TUI status: `connection: personal|connected`, latency, actor name, server identity.

## 3. Cloud agent onboarding (target UX)

1. Deploy `beart-server` (Docker/systemd guide) with TLS.
2. Create human(s) if needed: `beart user add alice` against the server ([10-multi-human.md](10-multi-human.md)).
3. Create agent: `beart agent add cursor-cloud` **against the server**.
4. Put agent token + `BEART_REMOTE` in Cursor cloud MCP secrets.
5. `beart doctor` (against server) shows healthy; cloud agent `list_projects` works.
6. Revoke: `beart agent revoke <id>` on server immediately cuts access.

**Not the story:** “keep your laptop awake and Tailscale into it” as the product path.

## 4. Multi-machine (second laptop)

**Supported story (locked):** both laptops are **clients of the same `beart-server`**.

**Disaster recovery:** restore encrypted backup to server (or personal) — single active writer after restore.

**Not supported:** editing offline on two personal daemons then merging.

**Promote:** `beart server promote --server-data-dir DIR` copies personal `data.db` + HMAC key
into an empty server tenant (audit chain preserved). See [08-migration.md](08-migration.md).

## 5. Failure modes (must degrade honestly)

| Failure | Personal UX | Connected UX |
|---------|-------------|--------------|
| Server down | Unchanged local personal dataset | MCP/CLI clean dial/RPC errors within client timeouts; no hang; no silent Linear redirect (**BRT-100**) |
| Personal daemon down | Existing doctor/errors | N/A for connected-only clients |
| Token revoked | N/A | Hello / capability denied; live sessions dropped on revoke |
| Protocol skew | Unsupported version error | Same (**BRT-99**) |
| Rate limited | `E_RATE_LIMITED` | Same |

Personal machines with `BEART_REMOTE` **unset** keep using UDS even if a remote server exists elsewhere.

## 6. Compatibility guarantees

- Existing MCP tool schemas remain stable (additive fields only).
- Protocol version negotiation (D-26) applies to remote clients.
- Capability denial mapping unchanged (D-18).
- Pagination cursors remain opaque and stable.

## 7. What we will not do for “seamlessness”

- Auto-upload whole DB to a vendor when user opens TUI.
- Require account creation for personal use.
- Pretend a lid-closed laptop is a production control plane.
- Hide that connected mode needs a **durable server host**.
- Emulate Linear’s realtime multiplayer editing.
- Ship a throwaway Tailscale-docs “MVP” as the architecture.
