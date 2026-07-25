# 09 — Cloud agents & multi-device connected mode

> Parent: **BRT-97** / epic **BRT-75**.
> **User guide:** [../self-host.md](../self-host.md) · Deploy notes: [../../deploy/SERVER.md](../../deploy/SERVER.md) · Migrate: [08-migration.md](08-migration.md).

## Goal

Cursor cloud agents and a second laptop talk to the **same** `beart-server` over TLS using **dedicated agent tokens** (Option G — shared projects). Personal user tokens never leave the operator machine / never go into cloud MCP env.

## 1. Mint a cloud agent (against the server)

Bootstrap writes two secrets under the tenant dir (mode `0600`):

| File | Kind | Use |
|------|------|-----|
| `bootstrap-agent.token` | agent | Smoke / temporary MCP; prefer minting a named agent |
| `bootstrap-user.token` | user (`*` caps) | Operator CLI only — mint/revoke agents; **never** cloud MCP |

```bash
export BEART_REMOTE=tls://beart.example:8443
# Operator session — user token (full caps) to mint agents:
export BEART_AGENT_TOKEN="$(sudo tr -d '\n' < /var/lib/beart-server/tenants/default/bootstrap-user.token)"

beart agent add cursor-cloud
# prints bt_… once — store in cloud MCP secrets only

beart agent list
beart agent revoke <agent-id>   # immediately cuts access (live sessions dropped)
```

Default agent capabilities (deny `daemon.*`, `agent.*`, restore/reparent) are appropriate for cloud agents. Override only with `--caps` when you understand the risk.

## 2. MCP config for Cursor cloud / second laptop

```bash
# Use the *agent* token from `beart agent add`, not bootstrap-user.token
beart mcp config --token bt_AGENT… --remote tls://beart.example:8443
```

Emits `BEART_REMOTE` + `BEART_AGENT_TOKEN` (no `BEART_SOCKET_PATH`). Example:

```json
{
  "mcpServers": {
    "beart": {
      "command": "/home/you/.local/bin/beart-mcp",
      "env": {
        "BEART_AGENT_TOKEN": "bt_…",
        "BEART_REMOTE": "tls://beart.example:8443"
      }
    }
  }
}
```

If `BEART_REMOTE` is already in your shell, omit `--remote` — `beart mcp config` picks it up.

## 3. Second laptop

Same story: client of `beart-server`, not a second personal writer.

```bash
export BEART_REMOTE=tls://beart.example:8443
export BEART_AGENT_TOKEN=bt_…   # laptop-specific agent recommended
beart doctor
beart project list
```

Do **not** run personal `beartd` against a promoted dataset as a second writer. After promote, use connected mode (see [08-migration.md](08-migration.md)).

## 4. Security copy (non-negotiable)

- Personal / bootstrap **user** tokens: operator machine only.
- Cloud MCP / CI: **dedicated agent** tokens only.
- Revoke compromised agents immediately: `beart agent revoke <id>` with operator user token + `BEART_REMOTE`.
- TLS required; see [03-security-model.md](03-security-model.md).

## 5. Verify

```bash
BEART_REMOTE=tls://… BEART_AGENT_TOKEN=bt_agent… beart doctor
# [ok] remote TLS …  [ok] daemon: remote reachable as agent …
```
