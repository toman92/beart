# Secure self-host: humans + cloud agents on one `beart-server`

**This is Option G.** One self-hosted **`beart-server`** is the sole writer. Your laptop CLI/TUI and Cursor cloud agents dial the **same** host over TLS and share the **same projects**. Personal `beartd` remains available for offline-only work on a single machine — it is not a second writer for this dataset.

| Role | Talks to | Token |
|------|----------|--------|
| Human (operator laptop) | `beart-server` via `BEART_REMOTE` | **Human** token (`beart user add`) |
| Cloud agent (Cursor MCP) | same `beart-server` | **Agent** token only (`beart agent add`) |
| Personal offline mode | local `beartd` (UDS) | local user token — separate dataset |

Do **not** Syncthing / live-sync `data.db`. One writer only.

> Deploy files: [`deploy/SERVER.md`](../deploy/SERVER.md) · Compose: [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) · Cloud agents detail: [`cloud/09-cloud-agents.md`](cloud/09-cloud-agents.md) · Promote personal data: [`cloud/08-migration.md`](cloud/08-migration.md)

---

## 1. Prerequisites

- A durable host: VPS, cloud VM, NAS, or always-on box (any provider)
- Docker + Docker Compose **or** a Linux host for the binary + systemd
- Outbound HTTPS for package/cert tooling; inbound **443** (or 8443) for clients
- DNS A/AAAA record optional but recommended for Let's Encrypt (`beart.example.com`)
- Firewall: allow SSH + your Beart port only; deny the rest

**Ports**

| Port | Use |
|------|-----|
| `8443` (localhost) | `beart-server` TLS (Compose default) |
| `443` (public) | TCP passthrough from nginx/HAProxy → localhost:8443 |

Beart is **not HTTP**. HTTP reverse proxies (Caddy/`proxy_pass http`, Traefik HTTP) cannot speak the protocol. Use **TCP TLS passthrough** (or publish `beart-server` TLS directly).

---

## 2. TLS certificates

Production requires real certificates. `beart-server` enforces **TLS 1.3 only** and **refuses plaintext listen**.

### Production (Let's Encrypt)

On the host (certbot example; DNS or standalone challenge):

```bash
# Example: certbot certonly --standalone -d beart.example.com
# Then copy/link into the Compose tls dir:
sudo mkdir -p /path/to/beart/deploy/tls
sudo install -m 644 /etc/letsencrypt/live/beart.example.com/fullchain.pem deploy/tls/cert.pem
sudo install -m 600 /etc/letsencrypt/live/beart.example.com/privkey.pem deploy/tls/key.pem
# Ensure the Compose user can read the key (or run a renew-hook that re-copies).
```

Renew: re-copy certs (or bind-mount the live Let's Encrypt paths read-only) and `docker compose restart beart-server`.

### Lab only (mkcert)

```bash
mkcert -install
mkcert -cert-file deploy/tls/cert.pem -key-file deploy/tls/key.pem localhost 127.0.0.1
chmod 600 deploy/tls/key.pem
```

Clients need the mkcert CA trusted. Do not use mkcert on a public VPS.

---

## 3. Run with Docker Compose (recommended)

```bash
git clone https://github.com/toman92/beart.git
cd beart/deploy
mkdir -p tls   # cert.pem + key.pem as above (key 0600)
docker compose up -d --build
docker compose logs -f beart-server
```

Secure defaults in Compose:

- Distroless **non-root** image (`65532`)
- `read_only: true` + `tmpfs /tmp`
- `cap_drop: ALL`, `no-new-privileges`
- Publishes **`127.0.0.1:8443` only** (not the public interface)
- Env → binary: `BEART_LISTEN`, `BEART_DATA_DIR`, `BEART_TENANT`, `BEART_TLS_CERT`, `BEART_TLS_KEY`

Data volume: `beart_data` → `/var/lib/beart-server` (tenants, SQLite, bootstrap tokens).

### Expose publicly (TCP passthrough)

Keep Compose on localhost. Front with nginx stream or HAProxy:

- [`deploy/examples/nginx-stream.conf`](../deploy/examples/nginx-stream.conf)
- [`deploy/examples/haproxy.cfg`](../deploy/examples/haproxy.cfg)
- Caddy needs the **layer4** plugin — see [`deploy/examples/Caddyfile.layer4`](../deploy/examples/Caddyfile.layer4); stock Caddy HTTP will not work

Then clients use `BEART_REMOTE=tls://beart.example.com:443`.

Alternative: change the port mapping to `"8443:8443"` and point DNS at the VPS — still require real TLS certs on `beart-server`; tighten firewall accordingly.

### systemd (non-Docker)

See [`deploy/SERVER.md`](../deploy/SERVER.md) and [`deploy/systemd/beart-server.service`](../deploy/systemd/beart-server.service) — least-privilege unit, default listen `127.0.0.1:8443`.

---

## 4. Bootstrap tokens (first start)

On first boot the server creates the tenant and writes (mode **0600**):

| File | Kind | Use |
|------|------|-----|
| `…/tenants/default/bootstrap-user.token` | user (`*` caps) | Operator only — mint humans/agents |
| `…/tenants/default/bootstrap-agent.token` | agent | Smoke tests; prefer a named agent |

**Never** put `bootstrap-user.token` in cloud MCP configs or CI.

Find tokens in the data volume (image is distroless — no shell):

```bash
cd deploy
VOL=$(docker volume ls -q | grep beart_data | head -1)
docker run --rm -v "$VOL":/data:ro busybox cat /data/tenants/default/bootstrap-user.token
# Also note bootstrap-agent.token in the same directory
```

Save the user token into a **0600** file on your operator machine, then delete or shred the bootstrap copies on the server when you no longer need them.

Optional: bind-mount a host directory for data instead of the named volume (easier ops):

```yaml
# in docker-compose.yml — replace beart_data volume with:
#   - ./data:/var/lib/beart-server
# then: sudo cat deploy/data/tenants/default/bootstrap-user.token
```

---

## 5. Mint a human and a cloud agent

On your **operator machine** (CLI installed), point at the server:

```bash
export BEART_REMOTE=tls://beart.example.com:443   # or :8443 if published directly
export BEART_AGENT_TOKEN="$(tr -d '\n' < ~/.config/beart/bootstrap-user.token)"  # admin

beart user add alice            # prints bt_… once — Alice's laptop
beart agent add cursor-cloud    # prints bt_… once — cloud MCP only
beart user list
beart agent list
```

Details: [`cloud/10-multi-human.md`](cloud/10-multi-human.md), [`cloud/09-cloud-agents.md`](cloud/09-cloud-agents.md).

---

## 6. Human laptop (CLI / TUI)

```bash
export BEART_REMOTE=tls://beart.example.com:443
export BEART_AGENT_TOKEN=bt_alice…    # human token from `beart user add`
beart doctor
beart project list
beart-tui
```

Unset `BEART_SOCKET_PATH` when using connected mode so the client does not prefer a local daemon.

---

## 7. Cloud agent (MCP)

Use the **agent** token only — never a human or bootstrap-user token.

```bash
beart mcp config --token bt_cursor_cloud… --remote tls://beart.example.com:443
```

Example MCP env:

```json
{
  "mcpServers": {
    "beart": {
      "command": "/home/you/.local/bin/beart-mcp",
      "env": {
        "BEART_AGENT_TOKEN": "bt_…",
        "BEART_REMOTE": "tls://beart.example.com:443"
      }
    }
  }
}
```

Humans and this agent now see the **same projects** on that server.

---

## 8. Firewall and host hardening

- Allow `22` (or your SSH port), `443` (passthrough), deny other inbound by default
- Keep `beart-server` on `127.0.0.1` when using a passthrough proxy
- Optional: fail2ban / sshguard on SSH; rate limits already apply inside Beart for remote writes
- Secrets and token files: mode **0600**, directories **0700**
- Do not commit `deploy/tls/key.pem` or bootstrap tokens

---

## 9. Backup and offsite

Local online backups and optional encrypted offsite push (restic/rclone) are documented in [`ops.md`](ops.md) (BRT-36). Point `[offsite]` at object storage; treat restic passwords like production secrets. Backups are durability — **not** a substitute for `beart-server` for live multi-device access.

---

## 10. Verify

```bash
BEART_REMOTE=tls://beart.example.com:443 BEART_AGENT_TOKEN=bt_alice… beart doctor
# expect [ok] remote TLS … TLS 1.3 …
# expect [ok] daemon: remote reachable …

beart project create --name "Shared" --identifier SHR
# From cloud MCP: list_projects should show the same project
```

---

## 11. Revoke compromised tokens

```bash
export BEART_REMOTE=tls://beart.example.com:443
export BEART_AGENT_TOKEN=bt_admin…   # human/admin with agent.* / user.* caps

beart agent revoke <agent-id>   # drops live sessions
beart user revoke <user-id>
```

Mint replacements; update MCP secrets and laptop env.

---

## 12. Security checklist

- [ ] TLS 1.3 end-to-end to `beart-server` (no plaintext remote)
- [ ] Production certs (Let's Encrypt), not mkcert, on public hosts
- [ ] Prefer `127.0.0.1` bind + TCP passthrough on public VPS
- [ ] Dedicated **agent** tokens for cloud MCP; **human** tokens only on operator machines
- [ ] Never put `bootstrap-user.token` in cloud/CI
- [ ] Token/key files mode `0600`
- [ ] Firewall: only SSH + Beart port
- [ ] Offsite backups configured ([`ops.md`](ops.md))
- [ ] Know revoke path (`beart agent revoke` / `beart user revoke`)
- [ ] One writer — no Syncthing of `data.db`; after promote use connected mode only ([`08-migration.md`](cloud/08-migration.md))

---

## 13. What is / isn't supported

| Supported | Not supported |
|-----------|----------------|
| Many thin clients → one `beart-server` | Two live writers on one dataset |
| Humans + agents sharing projects | Syncthing / Dropbox of `data.db` |
| Self-host on any VPS/Docker | Mandatory SaaS (optional hosted later: BRT-78) |
| Promote personal → server | HTTP reverse proxy in front of Beart RPC |
| Token humans (OIDC later: BRT-108) | Personal `beartd` opened to the WAN |

**Moving from personal mode:** stop local daemon, run `beart server promote`, then connect with `BEART_REMOTE` — see [`cloud/08-migration.md`](cloud/08-migration.md).
