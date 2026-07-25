# Beart-server deploy (connected mode)

> **User guide (start here):** [`docs/self-host.md`](../docs/self-host.md) — secure VPS/Docker path for humans + cloud agents on one server (Option G).
>
> Issue: **BRT-104** / follow-on **BRT-110**. Personal daemon install remains `deploy/install.sh` /
> `beart-daemon.service`.

## Durable host recommendation

Run `beart-server` on a **VPS, NAS, or always-on box** — not a sleeping laptop.
Clients use `BEART_REMOTE=tls://host:port`. Personal `beartd` stays optional for
offline-only work on one machine.

Humans and cloud agents share the **same** `beart-server` projects (Option G).

## Prerequisites

- TLS certificate + private key (ACME / Let's Encrypt for production; mkcert for lab only)
- Empty data directory **or** a dataset from [`beart server promote`](../docs/cloud/08-migration.md)
- Docker Compose **or** systemd on Linux

## Docker Compose (secure defaults)

```bash
mkdir -p deploy/tls
# Place cert.pem and key.pem in deploy/tls/ (0600 key)
cd deploy
docker compose up -d --build
```

Compose publishes **127.0.0.1:8443** only. For a public VPS, put **TCP stream
passthrough** (not HTTP) in front — examples in [`examples/`](examples/).
`beart-server` still terminates TLS (plaintext listen is refused).

Environment variables are read by the binary (`BEART_LISTEN`, `BEART_DATA_DIR`,
`BEART_TENANT`, `BEART_TLS_CERT`, `BEART_TLS_KEY`); flags override env. See
[`.env.example`](.env.example).

Data lives in the `beart_data` volume under `/var/lib/beart-server`.

Hardening: distroless non-root, `read_only`, `cap_drop: ALL`, `no-new-privileges`.

## systemd (least privilege)

1. Create system user `beart` and `/var/lib/beart-server` (0700), `/etc/beart-server/tls`.
2. Install binary to `/usr/local/bin/beart-server`.
3. Copy `deploy/systemd/beart-server.service` to `/etc/systemd/system/`.
4. Adjust listen (default `127.0.0.1:8443`) and TLS paths.
5. `systemctl enable --now beart-server`.

The unit uses `NoNewPrivileges`, dropped capabilities, and
`ReadWritePaths=/var/lib/beart-server` only.

## Happy path (second machine / cloud agent)

```bash
# On server host: bring up beart-server (Compose or systemd), mint tokens
# On client:
export BEART_REMOTE=tls://beart.example:443
export BEART_AGENT_TOKEN=bt_…          # human token on laptops; agent token for MCP
beart doctor
beart project list
```

MCP: put `BEART_REMOTE` + **agent** token in host secrets — never the personal /
bootstrap user token ([09-cloud-agents.md](../docs/cloud/09-cloud-agents.md)).

## See also

- [docs/self-host.md](../docs/self-host.md) — full secure self-host guide
- [docs/cloud/05-ux-local-cloud.md](../docs/cloud/05-ux-local-cloud.md)
- [docs/cloud/08-migration.md](../docs/cloud/08-migration.md)
- Personal install: [README.md](README.md)
