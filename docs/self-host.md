# Self-host: one server for humans and agents

Run one **`beart-server`**. Laptops and AI agents connect with encryption (TLS) and share the **same projects**. Personal `beartd` stays available for offline-only work on a single machine — it must not write the same data as the server.

| Role | Talks to | Token |
|------|----------|--------|
| Human (laptop CLI / terminal UI) | `beart-server` via `BEART_REMOTE` | **Human** token (`beart user add`) |
| IDE / cloud agent (MCP) | same `beart-server` | **Agent** token only (`beart agent add`) |
| Personal offline mode | local `beartd` | local user token — **separate** dataset |

Do **not** sync `data.db` with Syncthing, Dropbox, or similar. One writer only.

> Short deploy notes: [`deploy/SERVER.md`](../deploy/SERVER.md) · Compose: [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) · **Home Pi:** [`self-host-raspberry-pi.md`](self-host-raspberry-pi.md) · New machine: [`connect-remote.md`](connect-remote.md) · Move personal data: [`migrate.md`](migrate.md)

---

## 1. Prerequisites

- A durable host: VPS, cloud VM, NAS, or always-on box
- Docker + Docker Compose **or** Linux + systemd for the binary
- Inbound **443** or **8443** for clients (plus SSH for admin)
- DNS name recommended for Let's Encrypt (`beart.example.com`)
- Firewall: allow SSH + Beart port only

**Ports**

| Port | Use |
|------|-----|
| `8443` (localhost) | `beart-server` TLS (Compose default) |
| `443` (public) | Stream proxy (nginx/HAProxy) → localhost:8443 |

Beart is **not a website protocol**. A normal HTTP reverse proxy will not work. Pass the encrypted TCP connection straight through (examples below), or expose `beart-server` TLS directly.

---

## 2. TLS certificates

`beart-server` requires **TLS 1.3** and refuses plaintext listen.

### Production (Let's Encrypt)

```bash
# Example: certbot certonly --standalone -d beart.example.com
sudo mkdir -p /path/to/beart/deploy/tls
sudo install -m 644 /etc/letsencrypt/live/beart.example.com/fullchain.pem deploy/tls/cert.pem
sudo install -m 600 /etc/letsencrypt/live/beart.example.com/privkey.pem deploy/tls/key.pem
```

Renew: re-copy certs and `docker compose restart beart-server`.

### Lab only (mkcert)

```bash
mkcert -install
mkcert -cert-file deploy/tls/cert.pem -key-file deploy/tls/key.pem localhost 127.0.0.1
chmod 600 deploy/tls/key.pem
```

Do not use mkcert on a public VPS.

---

## 3. Run with Docker Compose

```bash
git clone https://github.com/toman92/beart.git
cd beart/deploy
mkdir -p tls   # cert.pem + key.pem (key 0600)
docker compose up -d --build
docker compose logs -f beart-server
```

Secure defaults: distroless non-root, read-only rootfs, `cap_drop: ALL`, publishes **`127.0.0.1:8443` only**.

Data volume: `beart_data` → `/var/lib/beart-server`.

### Expose publicly (pass TLS through)

Keep Compose on localhost. Put a stream proxy in front (not HTTP):

- [`deploy/examples/nginx-stream.conf`](../deploy/examples/nginx-stream.conf)
- [`deploy/examples/haproxy.cfg`](../deploy/examples/haproxy.cfg)
- [`deploy/examples/Caddyfile.layer4`](../deploy/examples/Caddyfile.layer4) (needs layer4 plugin; stock Caddy HTTP will not work)

Clients: `BEART_REMOTE=tls://beart.example.com:443`.

**Home Raspberry Pi:** prefer binary + systemd + Tailscale — [`self-host-raspberry-pi.md`](self-host-raspberry-pi.md).

### systemd (non-Docker)

See [`deploy/SERVER.md`](../deploy/SERVER.md) and [`deploy/systemd/beart-server.service`](../deploy/systemd/beart-server.service).

---

## 4. First-boot tokens

On first start the server writes (mode **0600**):

| File | Kind | Use |
|------|------|-----|
| `…/tenants/default/bootstrap-user.token` | user (full access) | Operator only — create humans/agents |
| `…/tenants/default/bootstrap-agent.token` | agent | Quick tests; prefer a named agent |

**Never** put `bootstrap-user.token` in cloud MCP or CI.

```bash
cd deploy
VOL=$(docker volume ls -q | grep beart_data | head -1)
docker run --rm -v "$VOL":/data:ro busybox cat /data/tenants/default/bootstrap-user.token
```

Save the user token in a **0600** file on your operator machine, then remove bootstrap copies on the server when you no longer need them.

---

## 5. Create a human and an agent

```bash
export BEART_REMOTE=tls://beart.example.com:443
export BEART_AGENT_TOKEN="$(tr -d '\n' < ~/.config/beart/bootstrap-user.token)"  # admin

beart user add alice            # prints YOUR_TOKEN once — Alice's laptop
beart agent add cursor-cloud    # prints YOUR_TOKEN once — MCP only
beart user list
beart agent list
```

---

## 6. Clients (laptops and MCP)

Point every machine at the server with `BEART_REMOTE` + the right token. Full steps (env, disable personal daemon, Cursor MCP): **[connect-remote.md](connect-remote.md)**.

---

## 7. Firewall and hardening

- Allow SSH + Beart port; deny other inbound by default
- Keep `beart-server` on `127.0.0.1` when a stream proxy sits in front
- Token/key files: `0600`; directories: `0700`
- Do not commit `deploy/tls/key.pem` or bootstrap tokens

---

## 8. Backup

Local backups and optional encrypted offsite: [ops.md](ops.md). Backups are durability — not a substitute for `beart-server` for live multi-device access.

---

## 9. Performance & limits

Honest expectations for operators (not marketing numbers):

| Topic | What to expect |
|-------|----------------|
| **Storage** | SQLite-per-tenant on **local disk** under the server data dir. Do **not** put the live data directory on NFS/SMB, cloud sync folders, or Syncthing. |
| **Writers** | One `beart-server` process is the sole writer. Many humans/agents may connect; mutations queue through a single writer goroutine. |
| **Latency** | Personal mode uses a local Unix socket. Connected mode adds **TLS handshake + network RTT**. LAN/Tailscale is usually fine; distant WAN MCP hosts feel slower. |
| **Budgets** | Numbers in [testing.md](testing.md) gate **personal `beartd` core microbenchmarks** in CI — not TLS / Pi / busy VPS p99. |
| **Logging** | Default **info**. Sustained **debug** increases disk I/O; use briefly for diagnosis. |

Pi / Tailscale notes: [self-host-raspberry-pi.md](self-host-raspberry-pi.md).

---

## 10. Verify, revoke, checklist

```bash
BEART_REMOTE=tls://beart.example.com:443 BEART_AGENT_TOKEN=YOUR_TOKEN beart doctor
beart project create --name "Shared" --identifier SHR

# Revoke (admin human token); mint replacements and update MCP/laptop env
beart agent revoke <agent-id>
beart user revoke <user-id>
```

- [ ] TLS 1.3 end-to-end; production certs on public hosts (not mkcert)
- [ ] Prefer localhost bind + TCP stream passthrough on a public VPS
- [ ] Agent tokens for MCP; human tokens only on operator machines
- [ ] Never put bootstrap-user in cloud/CI; token/key files `0600`
- [ ] Firewall locked down; know revoke path
- [ ] Live data dir on local disk (prefer SSD on Pi; never Syncthing/NFS)
- [ ] Logging left at info unless diagnosing
- [ ] One writer after promote ([migrate.md](migrate.md))
- [ ] Clients follow [connect-remote.md](connect-remote.md)

| Supported | Not supported |
|-----------|----------------|
| Many clients → one `beart-server` | Two live writers on one dataset |
| Humans + agents sharing projects | Syncthing / Dropbox / NFS of `data.db` |
| Self-host on VPS / Docker / Pi | Mandatory SaaS |
| Move personal data → server | HTTP reverse proxy in front of Beart |
| Human + agent tokens | Exposing personal `beartd` to the public internet |

Moving from personal mode: [migrate.md](migrate.md).
