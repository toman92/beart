# Connect a new machine to an existing server

Use this when a house laptop or second PC should use a Beart server that already runs (Pi, VPS, or NAS). You install the **client** tools here; you do **not** run a second copy of the data on this machine.

If the server does not exist yet, set it up first: [self-host.md](self-host.md) or [self-host-raspberry-pi.md](self-host-raspberry-pi.md).

## What you need from the server operator

1. **Server address** — for example:
   - `tls://beart.example.ts.net:8443` — Tailscale name (MagicDNS is Tailscale’s automatic hostname for devices on your private network)
   - `tls://beart.example.com:443` — public DNS name
2. **A token** for this machine:
   - **Human token** — for you on the CLI / terminal UI (created with `beart user add …` on an admin machine, or your existing user token after [migrate](migrate.md))
   - **Agent token** — for Cursor / Claude MCP only (`beart agent add …`). Never put a human or first-boot admin token into cloud MCP secrets.

## 1. Install client binaries

You need `beart`, `beart-mcp`, and usually `beart-tui`. You do **not** need a running personal `beartd` for the shared data.

Install like any other machine — **[install.md](install.md)** is canonical — or copy binaries from another machine.

```bash
curl -sL https://raw.githubusercontent.com/toman92/beart/master/deploy/install.sh | bash
```

## 2. Point the CLI at the server

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_AGENT_TOKEN=YOUR_TOKEN   # human token for interactive use
unset BEART_SOCKET_PATH               # do not prefer a local daemon

beart doctor
beart project list
```

Put the exports in your shell profile (`~/.bashrc`, `~/.zshrc`, etc.) if this machine always uses the remote.

### Personal daemon on this laptop

- If this machine **never** held the shared dataset: leave local `beartd` off, or use it only for a separate personal project.
- If you **moved** this machine’s data to the server: keep personal `beartd` **stopped** for that dataset so two programs do not write the same data:

```bash
systemctl --user disable --now beart-daemon
```

## 3. Human vs agent tokens

| Use | Token kind | How you get it |
|-----|------------|----------------|
| You on CLI / terminal UI | Human (`beart user add`) | Operator creates it; printed **once** |
| Cursor / Claude MCP | Agent (`beart agent add`) | Create while connected with a human/admin token; printed **once** |

```bash
# Already connected with a human token that can manage agents:
beart agent add cursor-home   # save the printed YOUR_TOKEN
```

## 4. Cursor MCP (remote, not local socket)

Generate a ready-to-paste config:

```bash
beart mcp config --token YOUR_AGENT_TOKEN --remote tls://beart.example.ts.net:8443
```

Example shape (paths and values will differ):

```json
{
  "mcpServers": {
    "beart": {
      "command": "/home/YOU/.local/bin/beart-mcp",
      "env": {
        "BEART_AGENT_TOKEN": "YOUR_TOKEN",
        "BEART_REMOTE": "tls://beart.example.ts.net:8443"
      }
    }
  }
}
```

Important:

- Use **`BEART_REMOTE`**, not `BEART_SOCKET_PATH`, for a shared server
- Use an **agent** token in MCP, not your human token
- Restart or toggle the MCP server in the host after editing config

## 5. Check

```bash
BEART_REMOTE=tls://beart.example.ts.net:8443 BEART_AGENT_TOKEN=YOUR_TOKEN beart doctor
beart project list
```

You should see the same projects as on the other machines.

## Troubleshooting

| Symptom | Try |
|---------|-----|
| Connection / TLS errors | Same Tailscale or VPN network? Correct hostname? Certificate still valid? |
| Auth failures | Token revoked or wrong kind? Create a new agent/human token |
| Still seeing local-only data | `unset BEART_SOCKET_PATH`; confirm `BEART_REMOTE` is set in the shell **and** in MCP env |
| MCP “Not connected” | MCP must set `BEART_REMOTE` + agent token; `beart doctor` with the same env should work first |

## See also

- [migrate.md](migrate.md) — move an old personal database onto the server once
- [self-host.md](self-host.md) — VPS / Docker
- [usage.md](usage.md) — everyday commands
