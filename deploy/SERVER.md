# Beart-server deploy (connected mode)

> **User guides:** [`docs/self-host.md`](../docs/self-host.md) (VPS/Docker) · [`docs/self-host-raspberry-pi.md`](../docs/self-host-raspberry-pi.md) (Pi + Tailscale) · [`docs/connect-remote.md`](../docs/connect-remote.md) (new machine) · [`docs/migrate.md`](../docs/migrate.md) (promote).

Personal daemon install remains `deploy/install.sh` / `beart-daemon.service`.

## Durable host

Run `beart-server` on a **VPS, NAS, or always-on box** — not a sleeping laptop.
Clients use `BEART_REMOTE=tls://host:port`. Personal `beartd` stays optional for
offline-only work on one machine.

Keep the live SQLite data dir on **local disk** (on a Pi, prefer USB SSD/NVMe over
microSD). Do not Syncthing or NFS-mount `data.db`. See
[docs/self-host.md](../docs/self-host.md) § Performance & limits.

## Prerequisites

- TLS certificate + private key (Let's Encrypt for production; mkcert for lab only)
- Empty data directory **or** a dataset from [`beart server promote`](../docs/migrate.md)
- Docker Compose **or** systemd on Linux

## Docker Compose

```bash
mkdir -p deploy/tls
# Place cert.pem and key.pem in deploy/tls/ (0600 key)
cd deploy
docker compose up -d --build
```

Compose publishes **127.0.0.1:8443** only. For a public VPS, put **TCP stream
passthrough** (not HTTP) in front — examples in [`examples/`](examples/).
`beart-server` still terminates TLS (plaintext listen is refused).

Environment: `BEART_LISTEN`, `BEART_DATA_DIR`, `BEART_TENANT`, `BEART_TLS_CERT`,
`BEART_TLS_KEY`; flags override env. See [`.env.example`](.env.example).

Hardening: distroless non-root, `read_only`, `cap_drop: ALL`, `no-new-privileges`.

## systemd

1. Create system user `beart` and `/var/lib/beart-server` (0700), `/etc/beart-server/tls`.
2. Install binary to `/usr/local/bin/beart-server`.
3. Copy `deploy/systemd/beart-server.service` to `/etc/systemd/system/`.
4. Adjust listen (default `127.0.0.1:8443`) and TLS paths. On Tailscale-only hosts, bind the Tailscale IP via a drop-in — see the Pi guide.
5. `systemctl enable --now beart-server`.

## Second machine / agent

```bash
export BEART_REMOTE=tls://beart.example.com:443
export BEART_AGENT_TOKEN=YOUR_TOKEN   # human on laptops; agent for MCP
unset BEART_SOCKET_PATH
beart doctor
beart project list
```

MCP: `BEART_REMOTE` + **agent** token only — never a human or bootstrap-user token.
Full steps: [docs/connect-remote.md](../docs/connect-remote.md).

## See also

- [docs/self-host.md](../docs/self-host.md)
- [docs/self-host-raspberry-pi.md](../docs/self-host-raspberry-pi.md)
- Personal install: [README.md](README.md)
