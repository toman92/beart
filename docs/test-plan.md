# Beart verification test plan

Pre-TUI gate checklist. Run after MCP hardening, label sync, and issue-key read-path fixes.

## Prerequisites

- `beart-daemon` active (`systemctl --user is-active beart-daemon`)
- Binaries installed to `~/.local/bin/` (or PATH)
- Valid `BEART_TOKEN` for agent/MCP tests

## Automated tests

| Check | Command | Expected | Result |
|-------|---------|----------|--------|
| Go unit/integration | `go test ./... -count=1 -timeout 120s` | all packages pass | PASS |
| TUI proto tests | `cargo test` (in `tui/`) | 11 tests pass | PASS |
| Audit chain | `beart audit verify` | `Chain OK` | PASS |
| Doctor | `beart doctor` | all checks `[ok]` | PASS |

## Issue key resolution (read paths)

Verify `issue.get` returns refs when called with issue keys (not just UUIDs):

```bash
beart --json issue get BRT-47 | jq '.refs.labels | map(.name)'
# → ["core", "mcp", "bug"]
```

Also covered: `issue.get_tree`, `dependency.list`, `comment.list`, `audit.list_activities` (with `issue_id`).

## Label consistency

Canonical labels applied via `scripts/sync_tracker/` for BRT-1 through BRT-54.

Spot-check:

```bash
beart --json issue get BRT-49 | jq '{key: .issue.issue_key, labels: [.refs.labels[]?.name]}'
# → {"key":"BRT-49","labels":["tui","feature"]}
```

Re-run sync (requires `BEART_TOKEN`):

```bash
BEART_TOKEN=bt_... go run ./scripts/sync_tracker/
# → done: N ok, 0 fail
```

## Assignee routing

Issues assigned to user and agents for dogfooding:

| Actor | ID | Assigned issues (open) |
|-------|----|------------------------|
| tomanator | `019ee780-23b1-7a2c-85f7-2646221c2836` | BRT-27, 28, 30, 31, 35, 36 |
| cursor | `019ee9f4-525a-79ab-88e3-f9d2d206faa8` | BRT-29, 33, 37, 49–56 (TUI batch) |
| kilocode | `019ee9f4-e978-71eb-a179-cabc4cb50aeb` | BRT-32 |

Verify filter:

```bash
beart --json issue list --assignee <actor-id> | jq '[.items[] | .issue_key]'
```

## MCP smoke test

Via MCP host (Cursor / Kilo) or `beart-mcp`:

- `get_issue` with key `BRT-47` → labels in `refs`
- `list_issues` with assignee filter → correct subset
- `update_issue_state` with key (not UUID) → success

## Open backlog (post-gate)

- **v2 Roadmap iteration:** BRT-27–37 (ops → integrity → agent ergonomics). See
  `docs/superpowers/specs/2026-06-22-long-term-product-vision.md`.
- **Long-term Vision iteration:** BRT-73–78 (federation, platform epics).
- **TUI epic:** BRT-49–54 (largely complete).

## Notes

- CLI `beart issue get` plain text omits labels; use `--json` or MCP for refs.
- No `beart issue assign` CLI yet; use sync script or MCP `update_issue` with `assignee_id`.
- Rotate agent tokens if exposed in config or chat logs.
