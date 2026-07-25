# 06 — Gap analysis & grill checklist

> Parent: **BRT-92**. Challenge every assumption before coding.
> **Revision 2:** user decisions locked; re-grilled for Option G + security completeness.

## 1. Grill checklist (required coverage)

| Topic | Status | Finding |
|-------|--------|---------|
| Offline | **OK** | Personal mode remains complete; connected opt-in |
| Conflict resolution / multi-writer | **OK (rejected peers)** | Sole writer on server; peer merge deferred (BRT-76) |
| Cloud agent auth without user credentials | **OK** | Dedicated agent token on server; user token stays local |
| Migration from existing local DB | **Gap → planned** | Need logical export/import / promote (new issues under BRT-75) |
| Backup / export / import | **Partial → planned** | Local backup exists; offsite BRT-36; server backup + promote required |
| GDPR / data residency | **OK for self-host** | Hosted TBD (BRT-78); design export/delete hooks |
| Ops cost / self-host vs managed | **Decided** | Self-host `beart-server` first; hosted = same binary later |
| MCP/CLI compatibility | **OK** | Same protocol; dial seam + TLS |
| Cloud unreachable degrade | **OK** | Personal local works; connected errors cleanly |
| Version skew | **Partial** | Negotiation exists; need server/client matrix tests |
| Audit chain across devices | **OK under Option G** | One server chain; no multi-writer merge in v1 |
| Sync perf on large projects | **OK if paginated** | Forbid full dumps; use list cursors |
| Meaning of “cloud native” | **Locked** | Personal local + production server; not mandatory SaaS; not relay MVP |
| Home always-on as product assumption | **Rejected** | See §3 decisions answered |
| Throwaway MVP architecture | **Forbidden** | Build order ≠ temporary architecture (D-CN-01) |
| Security checklist completeness | **Expanded** | See [03](03-security-model.md) §10 — all items must be issue-backed |
| Easy setup vs secure defaults | **OK (tension managed)** | One install path; refuse insecure listen-by-default |
| Multi-device UX | **Locked** | Both devices → same server |
| Effort-driven shortcuts | **Forbidden** | D-CN-03 |

## 2. Risks register

| Risk | Impact | Mitigation |
|------|--------|------------|
| Users Syncthing `data.db` anyway | Corruption / broken chain | Loud docs + doctor warning |
| Shipping relay-first “temporary” product | Rewrite tax; weak security story | **Cancelled** as primary (D-CN-01) |
| Opening personal `beartd` to WAN | Attack surface | Keep AF_UNIX; server is separate binary |
| Long-lived cloud tokens | Leak → data abuse | Scoped agents; revoke; later expiry |
| Operator puts server on sleeping laptop | Same fragility as relay | Docs: recommend VPS/NAS/always-on box |
| Scope creep into mandatory SaaS | Lose local-first | D-31 + personal mode forever |
| Incomplete tenant isolation | Data leak | Security acceptance criteria + CI tests before multi-tenant |
| Migration forks audit chains | Integrity confusion | Explicit promote semantics in design issue |
| README “no cloud” confusion | Wrong expectations | Update README after user confirms this plan |
| BRT-91 search broken | Agent UX | Fix in parallel (CRITICAL); do not block planning |

## 3. Decisions answered (was “open questions”)

### What “home always-on” meant

The earlier planning question **“Is the home always-on assumption acceptable?”** meant:

> If cloud agents (and a second laptop) reach Beart only by **tunneling to `beartd` on your home PC**, that home machine must stay **powered on, awake, networked, and running the daemon** whenever remote access is needed.

That is a **fragile availability model**, not a production control plane. It confused stakeholders because the phrase sounded like a product feature (“home always-on mode”) rather than an operational dependency of the **relay architecture**.

**What we chose instead:** multi-device and cloud agents use **`beart-server` on a durable host** (VPS, NAS, or always-on mini PC). Personal laptop sleep does not take down the system. Optional niche “expose personal daemon” (demoted BRT-73) is **not** the architecture we build first.

### Full decision log

| # | Question | Locked answer | ID |
|---|----------|---------------|-----|
| 1 | Do it right / no throwaway MVP? | **Yes.** Ultimate architecture is what we plan and build. Build order stages *that* system. | D-CN-01 |
| 2 | Home always-on OK? | **No as primary.** Clarified + rejected; prefer durable `beart-server`. | D-CN-02 |
| 3 | Second laptop / multi-device? | **Best UX:** clients → same server. Effort must not drive choice. | D-CN-03 |
| 4 | Timeline? | **Irrelevant.** Security/quality first; no corners cut. | D-CN-04 |
| 5 | Offsite backup vs remote access priority? | Offsite (BRT-36) is **durability**, complementary; parallel after reliability gates. Does not replace server. | D-CN-05 |
| 6 | `beart-server` storage? | **SQLite-per-tenant** default until proven otherwise. | D-CN-06 |
| 7 | Official hosted? | Design for it (same binary + isolation); **ship self-host first**; BRT-78 remains product/ops later. | D-CN-07 |
| 8 | Relay docs-only Tailscale MVP? | **Cancelled** as product path. | D-CN-08 |
| 9 | Include HMAC/config in offsite backups? | **Default yes, encrypted** — restore completeness; document sensitivity. | D-CN-09 |

## 4. Residual open questions (minimized — defaults proposed)

| Item | Proposed default | Needs user only if they disagree |
|------|------------------|----------------------------------|
| Preferred first deploy target docs | Docker Compose **and** systemd both documented; Docker first in guide | Optional preference |
| Human auth on server before OIDC | Bootstrap admin + password/token humans; OIDC in a later build-order milestone | Optional |
| Short-lived agent tokens | After long-lived secure path ships | Optional |
| Postgres | Not until SQLite-per-tenant proven insufficient | Optional |

No blocking product-architecture questions remain for Option G.

## 5. Non-goals (reaffirmed)

- Mandatory cloud account for personal mode.
- Filesystem live sync of data dir.
- Real-time collaborative editing / CRDT.
- OAuth/SSO on local `beartd`.
- Mobile clients.
- Replacing Linear feature-for-feature.
- Multi-writer SQLite / peer merge as v1.
- **Throwaway relay-first architecture.**
- Shipping insecure “listen on 0.0.0.0 without TLS” for easy demo.

## 6. Speculative items (do not treat as decided)

- mTLS in addition to agent tokens.
- Activity-log shipping as read-replica wire format (BRT-74).
- Web dashboard for server admin.
- Automatic personal↔server sync while offline editing (would need BRT-76).

## 7. Prerequisites before connected-mode feature code

| Item | Why |
|------|-----|
| User approves revised Option G docs | Architecture gate |
| Fix **BRT-91** (parallel OK) | Core MCP reliability |
| Implement or remove broken `daemon.backup` RPC | Ops integrity (BRT-93) |
| Security acceptance criteria issue-backed | No security gaps |

## 8. Definition of “plan grilled enough”

- [x] Options compared with recommendation (Option G)
- [x] Security threat model expanded + acceptance checklist
- [x] Perf/offline constraints written
- [x] UX failure modes specified
- [x] Gaps explicit; former open questions answered
- [x] Build order vs throwaway MVP distinguished
- [ ] User confirms revised plan (moves BRT-92 → done after confirm)
