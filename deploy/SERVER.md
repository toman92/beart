# Beart-server deploy (connected mode)

> Issue: **BRT-104**. Personal daemon install remains `deploy/install.sh` /
> `beart-daemon.service`. This guide is for **multi-device / cloud agents**.

## Durable host recommendation

Run `beart-server` on a **VPS, NAS, or always-on box** — not a sleeping laptop.
Clients use `BEART_REMOTE=tls://host:port`. Personal `beartd` stays optional for
offline-only work on one machine.

## Prerequisites

- TLS certificate + private key (ACME, internal CA, or self-signed for lab)
- Empty data directory **or** a dataset from [`beart server promote`](../docs/cloud/08-migration.md)

## Docker Compose (secure defaults)

```bash
mkdir -p deploy/tls
# Place cert.pem and key.pem in deploy/tls/ (0600 key)
cd deploy
docker compose up -d --build
```

Compose publishes **127.0.0.1:8443** only. To expose beyond the host, put a reverse
proxy in front or change the port mapping deliberately — `beart-server` still
requires TLS cert/key (plaintext listen is refused by the binary).

Data lives in the `beart_data` volume under `/var/lib/beart-server`.

## systemd (least privilege)

1. Create system user `beart` and `/var/lib/beart-server` (0700), `/etc/beart-server/tls`.
2. Install binary to `/usr/local/bin/beart-server`.
3. Copy `deploy/systemd/beart-server.service` to `/etc/systemd/system/`.
4. Adjust `BEART_LISTEN` (default `127.0.0.1:8443`) and TLS paths.
5. `systemctl enable --now beart-server`.

The unit uses `NoNewPrivileges`, dropped capabilities, and
`ReadWritePaths=/var/lib/beart-server` only.

## Happy path (second machine / cloud agent)

```bash
# On server host: bring up beart-server (Compose or systemd), mint/copy agent token
# On client:
export BEART_REMOTE=tls://beart.example:8443
export BEART_AGENT_TOKEN=bt_…
beart doctor
beart project list
```

MCP: put `BEART_REMOTE` + agent token in host secrets — never the personal user token
in cloud MCP configs ([03-security-model.md](../docs/cloud/03-security-model.md)).

## See also

- [docs/cloud/05-ux-local-cloud.md](../docs/cloud/05-ux-local-cloud.md)
- [docs/cloud/08-migration.md](../docs/cloud/08-migration.md)
- Personal install: [README.md](README.md)
