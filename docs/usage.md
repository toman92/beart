# Beart Usage Guide

This guide covers everything you need to use Beart: the CLI, the TUI, AI agent integration, and common workflows.

## Table of contents

- [Installation](#installation)
- [The CLI](#the-cli)
  - [Projects](#projects)
  - [Issues](#issues)
  - [Labels](#labels)
  - [Iterations](#iterations)
  - [Dependencies](#dependencies)
  - [Comments](#comments)
  - [Search](#search)
  - [Activity & audit](#activity--audit)
- [The TUI](#the-tui)
  - [Layout](#layout)
  - [Navigation](#navigation)
  - [Views](#views)
  - [Actions](#actions)
  - [Command palette](#command-palette)
  - [Filters](#filters)
  - [Live updates](#live-updates)
- [AI agents via MCP](#ai-agents-via-mcp)
  - [Creating agent tokens](#creating-agent-tokens)
  - [Connecting an agent](#connecting-an-agent)
  - [Agent capabilities](#agent-capabilities)
  - [What agents can do](#what-agents-can-do)
- [Workflows](#workflows)
  - [Sprint planning](#sprint-planning)
  - [Daily triage](#daily-triage)
  - [Managing blocked work](#managing-blocked-work)
  - [Agent-assisted development](#agent-assisted-development)
- [Backups & restore](#backups--restore)
- [Do not sync the data directory](#do-not-sync-the-data-directory)
- [Configuration](#configuration)
- [Diagnostics & logging](#diagnostics--logging)
- [Troubleshooting](#troubleshooting)
- [Connected mode (cloud)](#connected-mode-cloud)

---

## Installation

### Quick install

```bash
curl -sL https://raw.githubusercontent.com/toman92/beart/main/deploy/install.sh | bash
```

This downloads the binaries, installs the systemd unit, and runs `beart init --systemd`.

### Build from source

```bash
git clone https://github.com/toman92/beart.git
cd beart

# Build, install to ~/.local/bin, restart daemon (safe while beart-mcp runs)
./deploy/upgrade.sh --tui --restart-mcp

# First-time only
beart init --systemd
systemctl --user enable --now beart-daemon
```

Do **not** `cp` over `~/.local/bin/beart-mcp` while MCP hosts are running — Linux returns
`Text file busy`. The upgrade script uses unlink-and-replace instead.

### Upgrade

From a git checkout after pulling new changes:

```bash
./deploy/upgrade.sh --tui --restart-mcp
```

Or, once `beart upgrade` is installed:

```bash
go build -o bin/ ./cmd/beart ./cmd/beartd ./cmd/beart-mcp
cargo build --release && cp target/release/beart-tui bin/
beart upgrade --bin-dir ./bin --tui --restart-mcp
```

Release installs: re-run `deploy/install.sh` or use the same upgrade script with `--skip-build`
after placing binaries in `bin/`.

### Verify

```bash
beart status
# version: 0.1.0
# uptime_seconds: 12
# conn_count: 0
# db_size_bytes: 32768
# chain_status: ok
# schema_version: 3
```

The daemon runs as a **systemd user service** (`beart-daemon.service`). It listens on a
Unix socket at `/run/user/$UID/local-tracker/core.sock` (created by `beartd` on startup).

### Quick health check

After install or upgrade, run:

```bash
beart doctor
beart doctor --token bt_xxxxxxxxxx   # also verify an agent token
```

`beart doctor` checks config, database, socket, daemon reachability, `beart-mcp` binary, and (optionally) agent authentication. Fix any `[FAIL]` items before connecting an MCP host.

### Where files live

| Path | Purpose |
|------|---------|
| `~/.config/local-tracker/config.toml` | Configuration (0600) |
| `~/.local/share/local-tracker/data.db` | SQLite database (0600) |
| `~/.local/share/local-tracker/backups/` | Automatic backups (0600) |
| `/run/user/$UID/local-tracker/core.sock` | UDS socket (0600, volatile) |

---

## The CLI

The `beart` CLI is the primary interface for scripting, automation, and quick operations. Every command accepts `--json` for machine-readable output.

**Issue and project IDs**: most commands accept either a UUID or a human-readable key/identifier (e.g. `ENG-104`, `BRT-47`, project identifier `ENG`). Prefer keys in daily use; UUIDs are required only when the key is ambiguous.

### Global flags

```
--json    Output JSON instead of human-readable text
--version Print version
--help, -h Print help and usage information
```

### Projects

```bash
# Create a project (identifier must be 2-5 chars, shown in issue keys like ENG-104)
beart project create --name "Engineering" --identifier ENG
beart project create --name "Infrastructure" --identifier INFRA --description "Ops work"
beart project create --name "Minimal" --identifier MIN --no-seed-labels

# List projects
beart project list

# Get a project by ID or identifier
beart project get ENG

# Update a project
beart project update <project-id> --name "Eng Team" --description "Updated"

# Delete (soft — archived, audit chain preserved)
beart project delete <project-id>

# Restore a deleted project
beart project restore <project-id>
```

The project identifier (e.g. `ENG`) is used in issue keys: `ENG-1`, `ENG-2`, `ENG-104`.

### Issues

```bash
# Create an issue
beart issue create \
  --project <project-id> \
  --title "Fix the login bug" \
  --description "## Problem\nThe session expires immediately" \
  --priority high \
  --state todo

# Create a sub-task (parent links it to a parent issue)
beart issue create --project <project-id> --title "Write migration" --parent <parent-issue-id>

# Create with assignee, due date, and labels
beart issue create \
  --project <project-id> \
  --title "Ship v1" \
  --assignee <actor-id> \
  --due 2026-07-01 \
  --labels <label-id-1>,<label-id-2>

# List issues (with filters)
beart issue list
beart issue list --project <id> --state in_progress
beart issue list --assignee <id>
beart issue list --json

# Get a single issue (shows full detail + refs)
beart issue get <issue-id>
beart issue get ENG-104

# Update fields
beart issue update <issue-id> --title "New title" --priority urgent

# Change state (triggers blocker check + rollups)
beart issue state <issue-id> in_progress
beart issue state <issue-id> done

# Delete (soft — re-parents children to grandparent, audit chain preserved)
beart issue delete <issue-id>

# Restore
beart issue restore <issue-id>

# Reparent (move an issue under a different parent, or null for top-level)
beart issue update <issue-id> --parent <new-parent-id>
```

**States**: `backlog` → `todo` → `in_progress` → `review` → `done`

Transitions are free (any state to any state, including reopen). The blocker check only fires when entering `in_progress`, `review`, or `done` — you can triage a blocked issue into `todo` without it being actionable.

**Priorities**: `urgent` > `high` > `medium` (default) > `low` > `none`

### Labels

Label names are **canonical lowercase** (e.g. `bug`, not `Bug`). New projects seed a
default set (`bug`, `feature`, `docs`, `ci`, `ops`, `cli`, `core`, `daemon`, `ipc`, `mcp`,
`tui`) unless you pass `--no-seed-labels` on project create.

```bash
# Create a label (idempotent — returns existing if name_key matches)
beart label create --project <project-id> --name "bug" --color "#ff5733"

# List labels (global list dedupes by name across projects)
beart label list
beart label list --project <project-id>

# Merge case-duplicate labels in a project
beart label dedupe --project <project-id> --dry-run
beart label dedupe --project ENG

# Assign by label UUID on issue create (CLI)
beart issue create --project <project-id> --title "Fix bug" --labels <label-id>
```

MCP agents should use `label_names` on `create_issue` / `manage_labels` instead of
pre-creating UUIDs. `list_issues` accepts `label_key` to filter across projects.

### Iterations

Iterations are time-bounded work cycles (sprints, cycles, milestones).

```bash
# Create an iteration
beart iteration create \
  --project <project-id> \
  --name "Sprint 14" \
  --start 2026-07-01 \
  --end 2026-07-14

# List iterations
beart iteration list --project <project-id>

# Delete an iteration (issues keep their state, iteration_id is cleared)
beart iteration delete <iteration-id>
```

Iteration status is derived from dates:
- **active**: today is within [start, end]
- **upcoming**: today is before start
- **completed**: today is after end

### Dependencies

Dependencies form a directed acyclic graph (DAG). "A blocks B" means B can't proceed until A is done.

```bash
# Add: issue A blocks issue B (B is blocked by A)
beart dependency add --blocking <issue-a-id> --blocked <issue-b-id>

# Remove a dependency
beart dependency remove --blocking <issue-a-id> --blocked <issue-b-id>

# List dependencies for an issue
beart dependency list <issue-id>
```

Cross-project dependencies are allowed (`ENG-104` can block `INFRA-7`). The daemon automatically detects cycles (if C already blocks A, you can't add A blocks B blocks C — it would create a loop).

**Blocker enforcement**: when you try to move an issue to `in_progress`, `review`, or `done`, the daemon checks all its blockers. If any blocker isn't `done`, the transition is rejected with `E_BLOCKER_PENDING` listing the blocking issue keys.

### Comments

```bash
# Add a comment
beart comment add <issue-id> "I've reproduced this — see the stack trace below"

# List comments
beart comment list <issue-id>
```

Comments are markdown. Adding, updating, and deleting comments are all recorded in the audit trail.

### Search

Full-text search uses SQLite FTS5 with porter stemming across issue titles, descriptions, and keys.

```bash
# Search issues
beart search "login bug"
beart search "database migration"
beart search --json "performance"
```

Results include a snippet showing where the query matched, with the matched terms highlighted.

### Activity & audit

Every mutation — by you or an AI agent — is recorded in the global HMAC audit chain.

```bash
# View activity for an issue (paginated, default 50 per page)
beart activity list --issue ENG-104

# View all activity (global audit feed)
beart activity list

# Paginate (cursor is the last activity ID from the previous page's next_cursor)
beart activity list --limit 50 --json | jq .next_cursor
beart activity list --cursor <activity-id> --limit 50

# Verify the audit chain integrity
beart audit verify
# ok: true, verified_count: 1523, broken_count: 0
# (exit 0 = clean, 1 = broken, 2 = error)
```

List methods use **cursor-based pagination** (`next_cursor` in JSON output). The global feed includes system events (e.g. `chain_genesis`) at the end of history; `prev_hash` is NULL only for genesis — the daemon handles this when scanning rows.

The audit chain is tamper-evident: if someone edits an activity row in the database, `beart audit verify` will detect the broken HMAC link and report which activity was tampered. If tampering is detected at daemon startup, the daemon switches to read-only mode (writes rejected with `E_AUDIT_TAMPER`) so you can investigate + restore from backup.

---

## The TUI

Launch the TUI by running `beart-tui` in your terminal. The TUI connects to the daemon, authenticates, subscribes to live updates, and renders a 3-pane interface.

### Layout

```
┌───────────────┬─────────────────────────────────────┬──────────────────────┐
│ Sidebar       │ Issue List                           │ Detail               │
│               │                                      │                      │
│ ▾ Projects    │ ENG-104  ▶ high  Fix login bug   @db │ Fix login bug        │
│   • ENG (12)  │ ENG-105  ○ med   Add search      —  │ ───────────────────  │
│   • INFRA (3) │ ENG-107  ⏸ low   Refactor X     @me │ state: in_progress   │
│ ▾ Iterations  │ ENG-110  ✓ done  Doc deploy        │ priority: high       │
│   • Sprint 14 │                                      │ assignee: @db        │
│ ▾ Labels      │                                      │ due: 2026-07-01      │
│   • bug       │                                      │ labels: bug, auth    │
│   • auth      │                                      │ ── description ──    │
│               │                                      │ # Fix login bug      │
│               │                                      │ The session expires… │
│               │                                      │ ── sub-tasks (3) ──  │
│               │                                      │  • ENG-105 todo      │
│               │                                      │ ── deps ──           │
│               │                                      │  blocked by: ENG-103 │
│               │                                      │ ── activity ──       │
│               │                                      │  devbot → in_progress│
├───────────────┴─────────────────────────────────────┴──────────────────────┤
│ All 15 · ENG · backlog+todo+in_progress  [n]ew [s]tate [/]search [:]palette  │
└────────────────────────────────────────────────────────────────────────────┘
```

- **Left sidebar**: project / iteration / label filter tree — labels are deduped by name when no project is selected
- **Center**: issue list with compact rows (key, state glyph, priority, title, assignee, labels, due, children count)
- **Right**: detail pane for the selected issue (markdown description, sub-tasks, dependencies, recent activity, comments)
- **Bottom**: status bar with current filter summary + quick-key hints

State glyphs: `○` backlog · `·` todo · `▶` in_progress · `✎` review · `✓` done

### Navigation

Both vim keys and arrow keys work:

| Key | Action |
|-----|--------|
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `h` / `←` | Move left (pane) |
| `l` / `→` | Move right (pane) |
| `Tab` | Cycle focus through panes |
| `Enter` | Open selected issue in detail pane |
| `q` | Quit |
| `?` | Show help/keymap |

### Views

Switch views with `g` followed by a letter:

| Keys | View | Description |
|------|------|-------------|
| `g a` | All Issues | Every non-deleted issue across all projects |
| `g p` | Project | Current project's issues |
| `g i` | Iteration | Current iteration's issues |
| `g b` | Board | Horizontal kanban: backlog · todo · in_progress · review · done |
| `g B` | Backlog | Only `backlog` state issues |
| `g m` | Mine | Issues assigned to you |
| `g k` | Blocked | Issues with pending blockers |
| `g A` | Activity | Global audit feed (all mutations) |

In **Activity** view the detail pane shows the global audit feed (50 events per page). Use `j`/`k` to scroll; at the bottom of loaded rows, `j` or `]` loads the next page and places the first new row at the top of the viewport. The title shows `N loaded+` while more pages exist. `r` reloads from the newest events.

### Actions

Single-key actions on the selected issue:

| Key | Action |
|-----|--------|
| `s` | Cycle / set state |
| `a` | Assign to an actor |
| `l` | Manage labels |
| `d` | Set due date |
| `p` | Set priority |
| `c` | Add / edit comment |
| `x` | Delete (soft) |
| `n` | New issue |
| `r` | Refresh (refetch from daemon) |
| `/` | Search (FTS5) |

### Command palette

The command palette (Ctrl-K or `:`) is the fastest way to navigate and act:

- **Fuzzy jump**: type an issue key (`ENG-104`) or title fragment to jump to it
- **Action launch**: type "new issue", "assign to devbot", "move to review", "add label bug"
- **View switch**: type "board", "mine", "blocked"
- **Filter**: type "due this week", "overdue"

Press Enter to execute, Esc to cancel.

### Filters

Quick filters with `f` followed by a key:

| Keys | Filter |
|------|--------|
| `f b` | Blocked only |
| `f d` | Due soon |
| `f D` | Overdue |
| `f l` | Cycle label filter |
| `f s` | By state (then b/t/i/r/d for each state) |
| `f x` | Clear all filters |
| `g a` | All issues (clears filters) |

**Default list order:** issues are sorted by workflow importance (`review` → `in_progress` → `todo` → `backlog` → `done`). Use `o w` to restore workflow sort; `o u`/`o c`/etc. for other fields; `O` toggles direction. Press `u` or `Ctrl-z` to undo the last state change.

**Filter hierarchy** (sidebar clicks):

1. **Label first** (no project) → shows that label across all projects
2. **Project or iteration next** → clears the label filter and scopes to that project; pick the label again from the scoped sidebar to filter within the project
3. **Iteration** → also sets the project from the iteration's project

Empty filter results show a hint in the issue list and status bar (`f x` to clear).

### Live updates

The TUI subscribes to notifications on connect. When an AI agent (or another client) creates, updates, or deletes an issue, the TUI re-renders the affected row in real-time and shows an "agent X updated ENG-104" indicator. If the notification queue overflows (slow terminal), it drops oldest events and shows a "refresh" notice to re-fetch full state.

---

## AI agents via MCP

Beart is designed for heavy AI agent use. Agents connect via the MCP (Model Context Protocol) server, which dials the daemon over the same UDS as the CLI and TUI — but with the agent's own token and capability set.

### Creating agent tokens

```bash
# Create an agent with default capabilities (full MCP tool surface)
beart agent add my-devbot
# Output:
# Agent created: my-devbot (ID: 01916d52-...)
# Token: bt_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
# SAVE THIS TOKEN — it will not be shown again
```

```bash
# Create with custom capabilities
beart agent add read-only-bot --caps '{"allow":["issue.get","issue.list","search.*","project.get","project.list"],"deny":[]}'

# List agents (tokens redacted)
beart agent list

# Revoke an agent (disables, preserves audit history)
beart agent revoke <agent-id>
```

### Connecting an agent

**Prerequisites** (same for every MCP host — Cursor, Claude Desktop, Cline, Kilo, VS Code, etc.):

1. **Daemon running** — `systemctl --user start beart-daemon` or `beartd daemon`
2. **`beart-mcp` on PATH** — a compiled binary, not a shell wrapper (see Troubleshooting)
3. **Agent token** — minted with `beart agent add <name>`

Verify everything before configuring an agent:

```bash
beart doctor                              # daemon + socket + beart-mcp binary
beart doctor --token bt_xxxxxxxxxx        # also verify agent token auth
beart mcp config --token bt_xxxxxxxxxx    # print ready-to-paste host config (Cursor/Claude)
beart mcp config --token bt_... --format kilo   # Kilo Code kilo.jsonc format
```

Add the MCP server to your host's configuration. For Claude Desktop (`~/.config/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "beart": {
      "command": "/home/user/.local/bin/beart-mcp",
      "env": {
        "BEART_AGENT_TOKEN": "bt_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
        "BEART_SOCKET_PATH": "/run/user/1000/local-tracker/core.sock"
      }
    }
  }
}
```

For **Cursor** (`~/.cursor/mcp.json`), use the same structure. For other MCP hosts, use the same `command` + `env` keys per their docs.

For **Kilo Code** ([MCP docs](https://kilo.ai/docs/automate/mcp/using-in-kilo-code)), use `beart mcp config --format kilo` and merge into `~/.config/kilo/kilo.jsonc` or `.kilo/kilo.jsonc`. Kilo requires:

- `"type": "local"`
- `"command": ["/path/to/beart-mcp"]` — an **array**, not a string
- `"environment": { ... }` — not `"env"`

If Kilo shows the server but you cannot toggle it on or edit command/env in the UI, the config format is usually wrong (string command or `env` instead of `environment`).

The socket path defaults to `$XDG_RUNTIME_DIR/local-tracker/core.sock`. Set `BEART_SOCKET_PATH` explicitly if your runtime dir differs.

Optional MCP debug logging — add to the host `env` (Cursor/Claude) or `environment` (Kilo) block:

```json
"BEART_MCP_LOG": "/tmp/beart-mcp.log"
```

Logs go to **stderr and the file** (0600). Every tool call, reconnect, and daemon RPC failure is recorded with duration. Useful when an agent host shows "connected" but tools fail silently.

**After upgrading `beart-mcp`**, restart the MCP server in your host (Cursor: MCP settings → Restart; Claude: restart app). Hosts often keep the old subprocess alive across IDE reloads.

### MCP reliability (built-in)

`beart-mcp` is designed to survive long idle periods and daemon restarts without manual intervention:

| Mechanism | What it does |
|-----------|----------------|
| **Keepalive** | Sends `session.ping` to the daemon every 90s (daemon idle timeout is 5 min) |
| **Auto-reconnect** | On `broken pipe` / EOF / connection reset, reconnects and retries the request once |
| **Initialize probe** | Verifies daemon connectivity on every MCP `initialize` handshake |
| **MCP `ping`** | Responds to host health checks (Cursor, etc.) without error spam |

These are agent-agnostic — any stdio MCP host gets the same behavior.

### Troubleshooting MCP

See [Diagnostics & logging](#diagnostics--logging) for log locations. Quick fixes:

| Symptom | Cause | Fix |
|---------|-------|-----|
| `broken pipe` / `System Error: write frame` | Stale daemon connection or old `beart-mcp` process | Restart MCP server in host; run `beart doctor` |
| Tools fail but host shows "connected" | Host cached pre-fix binary | Restart MCP server (not just window reload) |
| `beart-mcp` is a shell script | Third-party wrapper hack | Run `./deploy/upgrade.sh --restart-mcp` or install compiled binary |
| `BEART_AGENT_TOKEN not set` | Missing env in host config | Add token to `env` block; run `beart mcp config --token ...` |
| `failed to connect to daemon` | Daemon not running | `systemctl --user start beart-daemon` |
| `Tool not found (but listed elsewhere)` | Capability deny | Token lacks permission; use `beart agent add` with appropriate `--caps` |
| Kilo: can't toggle server on / no command visible | Wrong config schema | Use `beart mcp config --format kilo` — needs `type`, `command` array, `environment` |
| `-32000 internal error` on state/delete with issue key | Old daemon | Upgrade and restart `beartd`; keys must resolve to UUIDs internally |

Run `beart doctor` after any install or upgrade. It checks config, database, socket, daemon, binary, and optionally your agent token.

### Agent capabilities

Each agent has an allow-list (method prefixes) and a deny-list (overrides allow). The default agent capabilities:

| Allowed | Denied |
|---------|--------|
| `issue.*` (create, update, state, get, list, delete, search) | `issue.restore`, `issue.reparent` |
| `dependency.*` (add, remove, list) | `project.restore` |
| `comment.*` (add, update, list, delete) | `agent.*` (can't manage other agents) |
| `label.*`, `iteration.*` | `daemon.*` (can't access daemon internals) |
| `project.*` (create, get, list, update, delete) | `audit.verify` |
| `audit.list_activities` | |

The user actor has `["*"]` (unrestricted). Customize per agent with `--caps` on `beart agent add`, or reset existing agents to the latest defaults:

```bash
beart agent upgrade-caps --all   # requires user token; then restart MCP in host
```

### What agents can do

The MCP server registers **31 tools**. `tools/list` returns all of them; `tools/call` and the daemon enforce capabilities. Verify any agent token:

```bash
beart mcp tools --token bt_xxxxxxxxxx
```

Default agents can call all 31 tools. Custom `--caps` on `beart agent add` may deny specific methods; those tools still appear in `tools/list` but return `E_CAPABILITY_DENIED` on call.

**Hosts cache `tools/list`** (Cursor, Claude Code, etc.). After upgrading, run
`./deploy/upgrade.sh --restart-mcp` or toggle the Beart MCP server off/on in your IDE
settings — do not rename the server entry in `mcp.json`.

| Category | Tools |
|----------|-------|
| **Projects** | `create_project`, `list_projects`, `get_project`, `update_project`, `delete_project` |
| **Issues** | `create_issue`, `update_issue`, `update_issue_state`, `get_issue`, `get_issue_tree`, `list_issues`, `delete_issue` |
| **Dependencies** | `add_dependency`, `remove_dependency`, `list_dependencies` |
| **Comments** | `add_comment`, `update_comment`, `list_comments`, `delete_comment` |
| **Labels** | `create_label`, `list_labels`, `update_label`, `delete_label`, `manage_labels` |
| **Iterations** | `create_iteration`, `list_iterations`, `get_iteration`, `update_iteration`, `delete_iteration` |
| **Search & audit** | `search_issues`, `list_activities` |

Issue-scoped tools accept **UUID or issue key** (e.g. `BRT-47`) for `issue_id` and dependency fields.

Plus MCP resources for read-only context: `beart://issue/{key}`, `beart://project/{id}`, `beart://iteration/{id}`, `beart://issue/{key}/log`, `beart://issue/{key}/comments`.

**CLI-only (not exposed via MCP)**: `beart init`, `beart doctor`, `beart mcp config`, `beart agent add/list/revoke`, `beart audit verify`, `beart backup/restore`, and daemon management. These are admin/operator commands — agents use MCP tools instead.

**Error handling**: business errors (blocked, validation, cycle detected, not found) return as MCP tool results with `isError=true` and structured JSON embedded in the text block — so agents can branch on error codes like `E_BLOCKER_PENDING`. Transport and internal failures return MCP JSON-RPC errors.

**Multi-agent safety**: agents can use `expected_version` for optimistic concurrency (prevents lost updates when two agents edit the same issue) and `idempotency_key` for retry-safe operations (a retried create returns the original result, no duplicates).

---

## Workflows

### Sprint planning

```bash
# 1. Create an iteration
beart iteration create --project <id> --name "Sprint 14" --start 2026-07-01 --end 2026-07-14

# 2. Create issues and assign to the iteration
beart issue create --project <id> --title "Implement OAuth" --priority high
# (note the issue ID from output)
beart issue update <issue-id> --iteration <iteration-id>

# 3. Break down into sub-tasks
beart issue create --project <id> --title "OAuth: provider config" --parent <issue-id>
beart issue create --project <id> --title "OAuth: token refresh" --parent <issue-id>

# 4. Set up dependencies
beart dependency add --blocking <config-issue> --blocked <refresh-issue>

# 5. View the board
beart-tui          # opens TUI, then g b for board view
```

### Daily triage

```bash
# Check what's in_progress
beart issue list --state in_progress

# Check what's blocked
beart issue list --state todo    # then look at deps, or use TUI: g k for blocked view

# Move things forward
beart issue state <id> in_progress
beart issue state <id> review

# When all sub-tasks are done, the parent auto-completes to 'review' (default)
```

### Managing blocked work

```bash
# See what's blocked
# In the TUI: g k (blocked view)
# In the CLI:
beart dependency list <issue-id>

# When a blocker is done, the blocked issue can proceed
beart issue state <blocker-id> done
beart issue state <blocked-id> in_progress    # now succeeds
```

### Agent-assisted development

1. Create an agent token: `beart agent add devbot`
2. Connect it to your MCP host (Claude Desktop, Kilo, etc.)
3. Tell the agent: "Create an issue in the ENG project for refactoring the auth module, priority high, and add it as a blocker of ENG-105"
4. The agent calls `create_issue` + `add_dependency` — both audited with the agent's actor_id
5. In the TUI, you see the new issue appear live (via notifications) with "devbot created ENG-108"
6. Review the agent's work in the activity feed: `beart activity list --issue ENG-108`
7. If the agent made a mistake, revoke it: `beart agent revoke <agent-id>` and review all its actions via `beart activity list` (filter by actor in the TUI's activity view)

---

## Backups & restore

Beart backs up automatically:

- **On startup** (cheap, consistent online backup)
- **On schedule** (default: weekly Sunday 03:00, configurable in `config.toml`)
- **Retention**: last 8 backups, older pruned (configurable)
- Each backup is integrity-checked (SQLite `PRAGMA integrity_check` + audit chain verify) before being kept

### Manual backup

```bash
beart backup
# Backup created: ~/.local/share/local-tracker/backups/data-2026-06-21T0300Z.db
```

### Offsite (optional)

Add `[offsite]` to `config.toml` (default off). After a verified local backup, Beart
shells out to `restic` or `rclone` (external binaries — not vendored). See `docs/ops.md`.

```toml
[offsite]
enabled = true
backend = "restic"
repository = "s3:my-bucket/beart-backups"
password_file = "~/.config/local-tracker/restic.pw"
include_config = true   # D-CN-09: include HMAC/token material (encrypted by restic)
```

### Restore

```bash
# Stop the daemon first
systemctl --user stop beart-daemon

# Restore
beart restore ~/.local/share/local-tracker/backups/data-2026-06-21T0300Z.db

# Restart
systemctl --user start beart-daemon
```

Backups are stored in `~/.local/share/local-tracker/backups/` with 0600 permissions.

---

## Do not sync the data directory

**Never** put `~/.local/share/local-tracker/` (or any live `data.db`) under Syncthing,
Dropbox, iCloud, Nextcloud, shared NFS/SMB with multiple writers, or similar live file sync.

SQLite and the audit HMAC chain assume **one writer process**. Concurrent sync of the
data directory corrupts the database and can break the audit chain. This is a
**permanent non-goal** — see [roadmap](roadmap.md) and [cloud planning](cloud/README.md).

Safe alternatives:

| Goal | Do this instead |
|------|-----------------|
| Offsite durability | `beart backup` + opt-in `[offsite]` restic/rclone (BRT-36; includes config per D-CN-09) |
| Second laptop / cloud agents | Connected mode: thin clients → **`beart-server`** ([Option G](cloud/README.md)) |
| Read-only reporting later | One-way replica epic (BRT-74) — not live multi-writer sync |

`beart doctor` warns best-effort if it finds sync markers (e.g. `.stfolder`) under the data dir.

---

## Configuration

Config file: `~/.config/local-tracker/config.toml` (0600)

```bash
# View effective config (secrets redacted)
beart config show

# Validate config
beart config validate
```

Key settings:

```toml
[daemon]
socket_path = ""              # default: $XDG_RUNTIME_DIR/local-tracker/core.sock
max_connections = 64
idle_timeout = "5m"
request_timeout = "30s"

[limits]
frame_max = "4MiB"
body_max = "64KiB"
title_max = 512
max_nesting_depth = 10

[backup]
enabled = true
schedule = "0 3 * * 0"          # cron: weekly Sunday 03:00
keep = 8

[logging]
level = "info"                  # debug | info | warn | error
format = "json"                 # json | logfmt

[policy]
default_auto_complete_parent = "review"   # review | done | off
default_auto_reopen_parent = true
forbid_done_to_backlog = true

[rate_limit]
enabled = false
per_actor_writes_per_min = 0   # 0 = unset

[security]
fail_closed_on_tamper = false  # true = refuse to start on tamper; false = read-only mode
```

See `deploy/config.toml.example` for the full annotated template.

---

## Diagnostics & logging

Beart has two separate logging surfaces: the **daemon** (systemd journal) and the **MCP server** (stderr + optional file). Use both when debugging.

### `beart doctor`

Run after install, upgrade, or when MCP/agents misbehave:

```bash
beart doctor
beart doctor --token bt_xxxxxxxxxx
beart doctor --json
```

Checks: config file, database, UDS socket (skipped when `BEART_REMOTE` is set), daemon /
`beart-server` status, `beart-mcp` binary (warns if it's a shell script), optional agent
token auth, systemd unit state (personal mode), secret file permissions, unsafe data-dir
sync markers, and — in connected mode — remote TLS handshake/cert health plus a listen-safety hint.

Connected-mode example:

```bash
BEART_REMOTE=tls://beart.example:8443 beart doctor
# expect [ok]/[warn] remote TLS: … handshake ok (TLS 1.3); leaf … expires …
# expect [ok] server listen safety: beart-server requires TLS cert+key …
```

Operators verify the server bind address on the host (`ss -tlnp`, unit/Compose listen config).
`beart-server` refuses plaintext listen (no cert/key). Prefer a specific host or reverse-proxy
TLS termination — see [cloud/03-security-model.md](cloud/03-security-model.md).

### `beart mcp config`

Print a ready-to-paste MCP host snippet:

```bash
beart mcp config --token bt_xxxxxxxxxx              # Cursor / Claude (mcpServers)
beart mcp config --token bt_xxxxxxxxxx --format kilo  # Kilo Code (kilo.jsonc)
# Connected mode (cloud agents / second laptop):
beart mcp config --token bt_AGENT… --remote tls://beart.example:8443
```

Personal mode sets `BEART_SOCKET_PATH`. Connected mode sets `BEART_REMOTE` and omits the
socket. Use a dedicated agent token only — never bootstrap-user / personal user tokens in
cloud MCP. Full guide: [cloud/09-cloud-agents.md](cloud/09-cloud-agents.md).

### Daemon logs (journald)

The daemon logs structured JSON (or logfmt) to stderr, captured by systemd:

```bash
# Follow live
journalctl --user -u beart-daemon -f

# Recent errors only
journalctl --user -u beart-daemon --since "1h ago" -p err

# Filter by field (JSON format)
journalctl --user -u beart-daemon -o json | jq 'select(.MESSAGE | contains("auth_failure"))'
```

Useful log events: `daemon_started`, `daemon_stopped`, `request` (method + actor_id + duration + error_code), `auth_success` / `auth_failure`, `chain_tamper_detected`, `backup`.

Increase verbosity in `~/.config/local-tracker/config.toml`:

```toml
[logging]
level = "debug"    # info (default) | debug | warn | error
format = "json"    # json (default) | logfmt
```

Restart the daemon after changing log level: `systemctl --user restart beart-daemon`.

### MCP server logs

When `BEART_MCP_LOG` is set, `beart-mcp` writes to stderr **and** the log file:

| Event | Example |
|-------|---------|
| Startup | `starting beart-mcp server`, `connected to daemon at ...` |
| Tool call | `tool create_issue ok duration=12ms` or `tool update_issue_state business_error duration=8ms` |
| Connection | `daemon connection lost, reconnecting...`, `reconnected to daemon at ...` |
| Keepalive | `keepalive reconnect failed: ...` |
| Stdio | `invalid JSON-RPC request: ...`, `skipped oversized stdin line: ...` |
| Shutdown | `stdin closed, shutting down` (host respawn; normal) |
| Stale binary | `unknown method: ping` — rebuild `beart-mcp` and restart MCP in the host |
| Daemon RPC | `daemon call issue.update_state failed: ...` |

```bash
# Tail MCP log while reproducing an issue in your agent host
tail -f /tmp/beart-mcp.log
```

MCP stdout is reserved for the JSON-RPC protocol — never redirect stdout. Log to stderr or `BEART_MCP_LOG` only.

### TUI logs

When `BEART_TUI_LOG` is set, `beart-tui` appends structured lines to the log file (mode
`0600`). Startup also prints the log path to stderr once.

| Event | Example |
|-------|---------|
| Startup | `starting beart-tui`, `connecting to …`, `connected actor=…` |
| RPC | `rpc issue.list ok duration=12ms` or `rpc issue.create business_error …` |
| Notifications | `notification issue.updated` |
| Create issue | `open create issue modal`, `created BRT-49` |
| Reconnect | `reconnecting to daemon`, `reconnected to daemon` |
| Errors | `create issue failed: …`, `load issues failed: …` |

```bash
mkdir -p ~/.local/share/local-tracker/logs
export BEART_TUI_LOG=~/.local/share/local-tracker/logs/beart-tui.log
export BEART_MCP_LOG=~/.local/share/local-tracker/logs/beart-mcp.log
beart-tui
```

### Dogfood diagnostics checklist

Before a fresh install or heavy dogfooding session, enable verbose logging:

```toml
# ~/.config/local-tracker/config.toml
[logging]
level = "debug"
```

```bash
mkdir -p ~/.local/share/local-tracker/logs
export BEART_TUI_LOG=~/.local/share/local-tracker/logs/beart-tui.log
export BEART_MCP_LOG=~/.local/share/local-tracker/logs/beart-mcp.log

# Terminal 1 — daemon
journalctl --user -u beart-daemon -f

# Terminal 2 — TUI/MCP tails
tail -f ~/.local/share/local-tracker/logs/beart-tui.log \
        ~/.local/share/local-tracker/logs/beart-mcp.log
```

Restart the daemon after changing log level: `systemctl --user restart beart-daemon`.

### Audit trail vs operational logs

- **Operational logs** (journald, MCP file): daemon health, auth, RPC timing, MCP tool calls. Ephemeral, for debugging.
- **Audit trail** (`beart activity list`, HMAC chain): every mutation by user or agent. Permanent, tamper-evident. Use audit for "who changed what"; use operational logs for "why did the connection fail."

---

## Troubleshooting

### Daemon won't start

```bash
# Check logs
journalctl --user -u beart-daemon --no-pager -n 50

# Common causes:
# - Invalid config → beart config validate
# - Failed migration → restore from backup
# - Audit chain broken → beart audit verify
```

### Audit chain broken

```bash
beart audit verify
# If broken: the daemon is in read-only mode (writes rejected with E_AUDIT_TAMPER)
# To recover: restore from the last good backup
beart restore ~/.local/share/local-tracker/backups/data-<latest>.db
```

### Can't connect to daemon

```bash
beart doctor

# Restart daemon (creates socket at /run/user/$UID/local-tracker/core.sock)
systemctl --user restart beart-daemon
sleep 2
beart doctor
```

If doctor shows socket missing but systemd is active, re-run `./deploy/upgrade.sh`
(older installs used socket activation which broke path-based dial).

### Agent can't authenticate

```bash
# Verify the token is valid (check the agent is enabled)
beart agent list

# If the agent was revoked, re-create it:
beart agent add my-agent
# (you get a new token — update your MCP host config)
```

### View all daemon activity

```bash
# Live logs (see Diagnostics & logging above)
journalctl --user -u beart-daemon -f

# MCP tool-call log (when BEART_MCP_LOG is set)
tail -f /tmp/beart-mcp.log
```

### MCP shows "Connection closed" or "Not connected"

Two layers: **Cursor ↔ beart-mcp** (stdio) and **beart-mcp ↔ daemon** (UDS).

```bash
# 1. Confirm daemon is healthy
beart doctor

# 2. Tail MCP log (set BEART_MCP_LOG in ~/.cursor/mcp.json env)
tail -f /tmp/beart-mcp.log

# 3. Upgrade and restart MCP after code changes
./deploy/upgrade.sh --restart-mcp
# Or toggle Beart MCP off/on in Cursor settings

# 4. Verify CLI still works (isolates host vs daemon)
beart issue list
```

| Log pattern | Action |
|-------------|--------|
| `stdin closed, shutting down` | Normal host respawn; wait for reconnect or toggle MCP |
| `invalid JSON-RPC request` | Session continues; ignore unless repeated |
| `unknown method: ping` | Stale `beart-mcp` binary — rebuild + restart MCP |
| `daemon connection lost, reconnecting...` | Auto-recovering; if persistent, restart `beart-daemon` |

See `docs/mcp.md` § Connection resilience for full details.

### MCP tools return internal error on issue keys

Fixed in current builds: issue-scoped writes now resolve keys like `BRT-47` to UUIDs before DB/audit operations. If you still see `-32000 internal error` on `beart issue state ENG-104`, upgrade `beartd` and restart the daemon.

---

## Connected mode (cloud)

Personal `beartd` stays local and offline-complete. For multi-device and Cursor cloud
agents, use production **`beart-server`** over TLS (Option G) — not Syncthing of
`data.db`. **Humans and agents share the same server projects.**

**Start here:** [self-host.md](self-host.md) (secure Docker/VPS step-by-step).
Security model: [cloud/03-security-model.md](cloud/03-security-model.md). Planning: [cloud/README.md](cloud/README.md).

```bash
export BEART_REMOTE=tls://beart.example:443
export BEART_AGENT_TOKEN=bt_…   # human token on laptops; agent token for cloud MCP
beart doctor   # TLS handshake + cert expiry; listen-safety reminder
```

**Listen address:** `beart-server` will not start without TLS cert and key (plaintext remote
listen is forbidden). Prefer `127.0.0.1` + **TCP passthrough** (not HTTP) on a public VPS;
confirm with `ss -tlnp` on the server host.

**Promote personal data:** see [cloud/08-migration.md](cloud/08-migration.md) —

```bash
systemctl --user stop beart-daemon
beart server promote --server-data-dir /var/lib/beart-server --tenant default
```
