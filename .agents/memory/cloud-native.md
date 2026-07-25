# Agent memory — Cloud-native Beart

This file mirrors `docs/cloud/AGENT_MEMORY.md` for discovery under `.agents/`.

**Canonical copy:** [`docs/cloud/AGENT_MEMORY.md`](../../docs/cloud/AGENT_MEMORY.md)

Read that file before implementing `beart-server`, remote dial, sync, offsite backup, or any “cloud” work.

## Locked decisions (ultra-short)

- **Architecture = Option G:** personal local `beartd` + production **`beart-server`** for multi-device / cloud agents.
- **Not** relay-first / Tailscale-docs throwaway MVP (D-CN-01, D-CN-08).
- **“Home always-on”** meant home daemon must stay online for relay — **rejected** as primary (D-CN-02).
- Multi-device = both clients → same server; effort must not drive choice (D-CN-03).
- Timeline irrelevant; no security shortcuts (D-CN-04).
- Primary epic: **BRT-75**. Planning: **BRT-92**. BRT-73 demoted. Fix **BRT-91** in parallel.
- Offsite durability: **BRT-36** (`[offsite]` restic/rclone). OIDC follow-on: **BRT-108**.

## Full memory + invariants

See `docs/cloud/AGENT_MEMORY.md`.
