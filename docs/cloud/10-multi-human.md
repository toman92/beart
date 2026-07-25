# 10 — Multi-human auth on beart-server

> Parent: **BRT-105** / epic **BRT-75**.
> **User guide:** [../self-host.md](../self-host.md) · Agents: [09-cloud-agents.md](09-cloud-agents.md).
> **Personal `beartd`:** unchanged — still one local user from `beart init`. No OAuth on personal.

## Model

| Actor | How minted | Use |
|-------|------------|-----|
| Bootstrap admin | `bootstrap-user.token` at tenant create | Operator: mint humans + agents |
| Human user | `beart user add <name>` (admin token) | CLI/TUI against `BEART_REMOTE` |
| Agent | `beart agent add <name>` | Cloud MCP / automation only |

Humans default to `allow: ["*"]` (full caps) until finer RBAC/OIDC. Agents keep the deny-set (`user.*`, `agent.*`, `daemon.*`, …).

## Operator flow

```bash
export BEART_REMOTE=tls://beart.example:8443
export BEART_AGENT_TOKEN="$(sudo tr -d '\n' < …/tenants/default/bootstrap-user.token)"

beart user add alice          # prints bt_… once
beart user list
beart agent add cursor-cloud  # dedicated cloud agent for Alice's team

# Alice's laptop:
export BEART_REMOTE=tls://beart.example:8443
export BEART_AGENT_TOKEN=bt_alice…
beart doctor
beart project list
```

Revoke:

```bash
beart user revoke <user-id>    # drops live sessions
beart agent revoke <agent-id>
```

## Security

- Never put human/bootstrap-user tokens in cloud MCP env — mint agents ([09](09-cloud-agents.md)).
- Admin mint/revoke events are audited (`human_token_issued`, `human_revoked`) with the **admin** actor_id; human mutations use the **human** actor_id.
- Agents are denied `user.add` / `user.revoke`.

## OIDC (follow-on)

Password/token humans ship first (**BRT-105** done). IdP/OIDC is tracked as **BRT-108** — not required for multi-laptop or cloud agents.
