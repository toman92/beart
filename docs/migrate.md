# Migrate: personal machine → shared server

Move an existing personal database onto **`beart-server`** so several devices share one copy of the data. Do **not** sync `data.db` with Syncthing, Dropbox, or similar.

## Rules

1. Stop the personal daemon before you move data.
2. The server’s target data area must be empty (or only an empty first-boot stub with `--force`).
3. After the move, the **server** is the only live writer for that data.
4. Audit history moves with the database — `beart audit verify` still works.

## Steps

On the machine that holds your personal data:

```bash
systemctl --user stop beart-daemon

# Example: copy into a staging folder, then upload to the server host
mkdir -p /tmp/beart-server-data
beart server promote --server-data-dir /tmp/beart-server-data --tenant default
```

Copy `/tmp/beart-server-data/` to the server’s data directory (e.g. `/var/lib/beart-server`), ownership `beart:beart`, mode `0700`. Then start `beart-server`.

If the command runs **on** the server host against the real data dir:

```bash
sudo systemctl stop beart-server   # if already installed
beart server promote --server-data-dir /var/lib/beart-server --tenant default
sudo systemctl enable --now beart-server
```

Optional flags:

- `--source-db PATH` — override personal `data.db`
- `--force` — replace an empty first-boot stub only (never a tenant with real activity)

## After the move

1. Do not start personal `beartd` as a writer for this dataset again:

```bash
systemctl --user disable --now beart-daemon
```

2. Point every client at the server ([connect-remote.md](connect-remote.md)):

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_AGENT_TOKEN=YOUR_TOKEN   # existing human/agent from the moved DB, or create new ones
unset BEART_SOCKET_PATH
beart doctor
```

3. Existing tokens from the personal DB still work. Create new agents with `beart agent add` if you need Cursor MCP secrets.

## If it refuses

| Situation | Result |
|-----------|--------|
| Personal daemon still up | Refuse |
| Destination already has activity | Refuse |
| Empty first-boot stub | Refuse unless `--force` |
| Source fails integrity check | Refuse |

## See also

- Raspberry Pi cutover: [self-host-raspberry-pi.md](self-host-raspberry-pi.md)
- VPS / Docker: [self-host.md](self-host.md)
- New laptop only: [connect-remote.md](connect-remote.md)
