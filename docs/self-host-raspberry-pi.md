# Raspberry Pi: shared Beart (binary + systemd + Tailscale)

One `beart-server` on the Pi. Laptops reach it over **Tailscale only** (a private mesh VPN). Leave other Pi services alone (DNS, Docker stacks, etc.).

Already have data to move? [migrate.md](migrate.md). New laptop only? [connect-remote.md](connect-remote.md). VPS/Docker instead? [self-host.md](self-host.md).

## Before you start

| Topic | Guidance |
|-------|----------|
| **Where data lives** | Prefer a **USB SSD** (or other durable disk) for `/var/lib/beart-server`. The microSD card works for light use but wears faster and can feel slow with several agents. |
| **One writer** | Many clients → one `beart-server`. Never sync `data.db` with Syncthing, Dropbox, or shared network folders. |
| **Speed** | Expect more lag than a local-only install (network + encryption). Numbers in [testing.md](testing.md) are for a local daemon — not Pi + Tailscale. |
| **Scale** | Fine for a household and a handful of AI agents. Not a big multi-tenant SaaS database. |
| **Logging** | Keep log level at **info** normally. Use **debug** only while diagnosing — verbose logs wear the SD card. |

**Replace placeholders with your values**

| What | Placeholder |
|------|-------------|
| SSH target | `USER@PI_HOST` |
| Tailscale IP | `100.x.y.z` |
| Tailscale hostname | `beart.example.ts.net` |

You do not need the Beart git repo on the Pi. Build the binary on a laptop, copy it over, install under `/usr/local/bin`.

---

## 1. Put `beart-server` on the Pi

### On the laptop (this repo)

```bash
cd /path/to/beart

GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o beart-server ./cmd/beart-server/

scp beart-server USER@PI_HOST:/tmp/beart-server
```

### On the Pi

```bash
sudo useradd --system --home /var/lib/beart-server --shell /usr/sbin/nologin beart
sudo mkdir -p /var/lib/beart-server /etc/beart-server/tls
sudo chown beart:beart /var/lib/beart-server
sudo chmod 0700 /var/lib/beart-server

sudo install -m 755 /tmp/beart-server /usr/local/bin/beart-server
beart-server -h
```

---

## 2. Certificates with Tailscale

Tailscale can issue a certificate for your device’s full hostname (often called MagicDNS — automatic names like `beart.example.ts.net` on your private Tailscale network). Short names are often **invalid** for `tailscale cert`; use the full name.

**Once for your Tailscale network:** [Tailscale admin → DNS](https://login.tailscale.com/admin/dns) → enable **MagicDNS** and **HTTPS Certificates**.

On the Pi:

```bash
sudo tailscale cert beart.example.ts.net

sudo install -m 644 beart.example.ts.net.crt /etc/beart-server/tls/cert.pem
sudo install -m 600 beart.example.ts.net.key /etc/beart-server/tls/key.pem
sudo chown -R beart:beart /etc/beart-server
```

Clients will use: `BEART_REMOTE=tls://beart.example.ts.net:8443`

Renew later: same `tailscale cert`, re-install the files, `sudo systemctl restart beart-server`.

---

## 3. systemd (listen on Tailscale IP only)

### On the laptop

```bash
scp deploy/systemd/beart-server.service USER@PI_HOST:/tmp/
```

### On the Pi

```bash
sudo cp /tmp/beart-server.service /etc/systemd/system/
sudo systemctl edit beart-server
```

Override (listen on your Tailscale IP only — not the whole internet, and not LAN-only unless you intend that):

```ini
[Service]
ExecStart=
ExecStart=/usr/local/bin/beart-server -listen 100.x.y.z:8443 \
  -data-dir /var/lib/beart-server -tenant default \
  -tls-cert /etc/beart-server/tls/cert.pem -tls-key /etc/beart-server/tls/key.pem
```

```bash
sudo systemctl daemon-reload
```

Do **not** start the service yet if you are migrating next.

---

## 4. Migrate personal Beart → Pi

On the laptop that has your personal data:

```bash
systemctl --user stop beart-daemon

mkdir -p /tmp/beart-server-data
beart server promote --server-data-dir /tmp/beart-server-data --tenant default

scp -r /tmp/beart-server-data/. USER@PI_HOST:/tmp/beart-promote/
```

On the Pi:

```bash
sudo systemctl stop beart-server 2>/dev/null || true
sudo rm -rf /var/lib/beart-server/tenants
sudo cp -a /tmp/beart-promote/. /var/lib/beart-server/
sudo chown -R beart:beart /var/lib/beart-server
sudo chmod 0700 /var/lib/beart-server
sudo systemctl enable --now beart-server
```

**One writer only after this.** Disable the personal daemon on the old machine if it held this dataset:

```bash
systemctl --user disable --now beart-daemon
```

Existing tokens from the personal DB still work. Full notes: [migrate.md](migrate.md).

---

## 5. Each laptop / agent

Remote URL for this setup: `tls://beart.example.ts.net:8443`.

After you move data, the human token is often still in `~/.config/local-tracker/config.toml` (`user_token`). Create more humans/agents while connected:

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_AGENT_TOKEN=YOUR_TOKEN
beart user add alice
beart agent add cursor-home
```

Full client setup (env, stop personal daemon, Cursor MCP): **[connect-remote.md](connect-remote.md)**.

```bash
BEART_REMOTE=tls://beart.example.ts.net:8443 BEART_AGENT_TOKEN=YOUR_TOKEN beart doctor
```

Rollback: `sudo systemctl stop beart-server` on the Pi.

## Why not Docker on the Pi?

Docker Compose is fine for VPS installs ([self-host.md](self-host.md)). On a busy home Pi, a static **arm64 binary + systemd** is simpler and avoids fighting other stacks.
