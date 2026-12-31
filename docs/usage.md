# Beart Usage Guide

Day-to-day CLI, terminal UI, AI agents, and common workflows.

**Not sure which setup you need?** [install.md](install.md) (one PC) · [self-host.md](self-host.md) / [self-host-raspberry-pi.md](self-host-raspberry-pi.md) (shared server) · [connect-remote.md](connect-remote.md) (new laptop) · [migrate.md](migrate.md) (move personal data).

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
  - [Connected mode (TUI)](#connected-mode-tui)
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
- [Environment variables](#environment-variables)
- [Configuration](#configuration)
- [Diagnostics & logging](#diagnostics--logging)
- [Troubleshooting](#troubleshooting)
- [Shared server mode](#connected-mode-shared-server)
  - [Users (connected mode)](#users-connected-mode)
  - [Promoting personal data to the server](#promoting-personal-data-to-the-server)

---

## Installation

Install and upgrade steps live in **[install.md](install.md)** (one machine) and operator notes in **[deploy/README.md](../deploy/README.md)**. After install:

```bash
beart doctor
beart status
```

Defaults (historical dirname `local-tracker`; product name is Beart): config `~/.config/local-tracker/config.toml`, data under `~/.local/share/local-tracker/`, socket `$XDG_RUNTIME_DIR/local-tracker/core.sock`. See [install.md](install.md#config-and-data-defaults).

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

# Paginate and sort. `--json` keeps the existing object shape `{items, next_cursor}`.
# `next_cursor` is a string while more pages exist and JSON null on the last page.
# Harbour should read `items` and pass `next_cursor` back as `--cursor`.
beart issue list --json --limit 50
beart issue list --json --limit 50 --cursor <next_cursor>
beart issue list --sort sequence_number --order asc
beart issue list --sort state_importance --order desc

# Quick filters match the TUI (`f l` / `f p` / `f i` / `f d` / `f D` / `f b` / `f a`).
# They combine with each other and with --state/--assignee/--project, and they
# apply in the daemon query before pagination.
beart issue list --label bug --priority high --iteration <iteration-id>
beart issue list --due-soon
beart issue list --overdue
beart issue list --blocked
beart issue list --mine
beart issue list --mine --state todo --sort updated_at --order desc --json

# Get a single issue (shows the assignee's name or "Unassigned"; --json adds refs)
beart issue get <issue-id>
beart issue get ENG-104

# Update fields
beart issue update <issue-id> --title "New title" --priority urgent

# Edit the description (use the = form: values may start with dashes)
beart issue update <issue-id> --description="--- new text"
beart issue update <issue-id> --description-stdin < description.md   # strips one trailing newline
beart issue update <issue-id> --clear-description                    # same as --description=

# Due date, iteration, and labels (add/remove are repeatable; names or IDs)
beart issue update <issue-id> --due 2026-07-01
beart issue update <issue-id> --clear-due
beart issue update <issue-id> --iteration "Sprint 14"
beart issue update <issue-id> --iteration <iteration-id>
beart issue update <issue-id> --clear-iteration
beart issue update <issue-id> --add-label bug --add-label cli
beart issue update <issue-id> --remove-label docs
beart issue update <issue-id> --due 2026-07-01 --iteration "Sprint 14" --add-label bug --expected-version=3

# Only update if the issue is still at version 3 (otherwise E_CONFLICT, exit 1)
beart issue update <issue-id> --title="New title" --expected-version=3

# Assign to one actor, by actor ID or handle (the actor's name, case-insensitive)
beart issue update <issue-id> --assignee=claude
beart issue update <issue-id> --assignee=<actor-id> --expected-version=3
beart issue update <issue-id> --unassign

# Change state (triggers blocker check + rollups)
beart issue state <issue-id> in_progress
beart issue state <issue-id> done

# Delete (soft — re-parents children to grandparent, audit chain preserved)
beart issue delete <issue-id>

# List soft-deleted issues (optionally scoped to a project). Restore picker.
beart issue deleted --project <project-id>
beart issue deleted --project ENG --json

# Comments and dependencies
beart comment list <issue-id> --json
beart comment add <issue-id> --body "Looks good"
beart issue dep list <issue-id> --json
beart issue dep add <issue-id> --blocked-by <other-id>

# Restore
beart issue restore <issue-id>
beart issue restore <issue-id> --json

# Reparent (move an issue under a different parent, or null for top-level)
beart issue update <issue-id> --parent <new-parent-id>
```

**Assignee**: each issue has at most one; `--assignee` replaces the current one. `--assignee` and `--unassign` are mutually exclusive, and neither combines with `--state`. The daemon resolves handles, so agent tokens can assign by handle without being able to list actors. An unknown, ambiguous (several actors share the name, including revoked ones: use the actor ID), or disabled/revoked assignee is an error (exit 1). When combined with other fields, the assignee is changed first, as a separate write: if the field update then fails, the assignee change stays and the CLI says so.

`issue get` and `issue list` show the assignee's name, or `Unassigned`. With `--json` that is `assignee_name`, next to `assignee_id`, which is omitted when nobody is assigned.

`issue list --json` returns `{ "items": [ ... ], "next_cursor": "<id>" }` (the same object the CLI already printed). On the last page `next_cursor` is `null`. This is not a bare array: existing consumers that read `items` keep working, and Harbour can page with `--cursor`. `--sort` accepts the same six fields as the TUI: `state_importance`, `updated_at`, `created_at`, `priority`, `due_date`, `sequence_number`. `--order` is `asc` or `desc`. Omitting `--sort` and `--order` keeps the previous default (`updated_at` descending, `sequence_number` as the tiebreaker). Unknown `--sort` or `--order` values exit 2.

`--label` filters by canonical label name (cross-project when `--project` is omitted), matching the TUI. `--priority` is `urgent|high|medium|low|none`. `--iteration` takes an iteration ID. `--due-soon` is due after yesterday and before today+8 (UTC), i.e. today through the next 7 days. `--overdue` is a due date before today UTC. `--blocked` is the TUI blocked-only filter (`blocked_by`). `--mine` sets the assignee to the current actor. `--due-soon` and `--overdue` cannot be combined; `--mine` cannot be combined with a different `--assignee`. Unknown `--priority` exits 2.
**Due, labels, iteration**: `issue get --json` returns `issue.due_date`, `issue.iteration_id`, `issue.labels`, and `refs.labels`. `issue list --json` returns the same fields on each item (`due_date`, `iteration_id`, `labels`). `issue update --json` returns the updated issue with those fields after the write.

**`--due` / `--iteration` / labels on update**: `--due` requires `YYYY-MM-DD`. `--iteration` accepts an iteration UUID or the iteration name in the issue's project. `--add-label` and `--remove-label` accept a label name or UUID already in the project; unknown names are errors (they are not created). These fields go in one `issue.update` write. Combining them with `--assignee` or `--unassign` still does the assignee change first as a separate write, same as other fields.

**Deleted issues**: `issue list` hides soft-deleted issues. Use `beart issue deleted [--project <id>] --json` to list them for restore. Daemon `issue.list` with `filter.deleted=true` includes deleted issues among live ones; the CLI command keeps only rows with `deleted_at` set.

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
beart label list --project ENG --json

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
beart iteration list --project ENG --json

# Delete an iteration (issues keep their state, iteration_id is cleared)
beart iteration delete <iteration-id>
```

Iteration status is derived from dates:
- **active**: today is within [start, end]
- **upcoming**: today is before start
- **completed**: today is after end

### Dependencies

Dependencies form a directed acyclic graph (DAG). "A blocks B" means B can't proceed until A is done. The CLI flag is `--blocked-by`: `beart issue dep add B --blocked-by A` stores A as a blocker of B.

```bash
# B is blocked by A (A blocks B)
beart issue dep add <issue-b-id> --blocked-by <issue-a-id>
beart issue dep add ENG-105 --blocked-by ENG-104 --json

# Remove that edge
beart issue dep remove ENG-105 --blocked-by ENG-104

# List both directions for an issue
beart issue dep list ENG-105 --json
```

`issue dep list --json` returns `{ "issue_id", "issue_key", "blocked_by": [...], "blocking": [...] }`. Each entry has `id`, `issue_key`, `title`, and `state`. `blocked_by` is the issues that block this one; `blocking` is the issues this one blocks.

`issue dep add|remove --json` returns `{ "issue_id", "issue_key", "blocked_by_id", "blocked_by_key", "blocking_issue_id", "blocking_issue_key", "blocked_issue_id", "blocked_issue_key" }`. For `issue dep add B --blocked-by A`, `blocked_issue_*` is B and `blocking_issue_*` / `blocked_by_*` is A.

Unknown issues, a self-dependency, and a duplicate edge exit 1. A missing issue or `--blocked-by` exits 2.

Cross-project dependencies are allowed (`ENG-104` can block `INFRA-7`). The daemon automatically detects cycles (if C already blocks A, you can't add A blocks B blocks C — it would create a loop).

**Blocker enforcement**: when you try to move an issue to `in_progress`, `review`, or `done`, the daemon checks all its blockers. If any blocker isn't `done`, the transition is rejected with `E_BLOCKER_PENDING` listing the blocking issue keys.

### Comments

```bash
# Add a comment
beart comment add <issue-id> --body "I've reproduced this — see the stack trace below"
beart comment add ENG-104 --body-file note.md --json

# List comments
beart comment list <issue-id>
beart comment list ENG-104 --limit 20 --cursor <next_cursor> --json
```

`comment list --json` returns `{ "items": [ { "id", "author", "body", "created_at" } ], "next_cursor": "<id>" }`. On the last page `next_cursor` is `null`. `comment add --json` returns one item with the same fields. `--body` and `--body-file` cannot be combined. An unknown issue exits 1; missing arguments exit 2.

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

Every change — by you or an AI agent — is recorded in a checkable audit history.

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

The audit history is tamper-evident: if someone edits an activity row in the database, `beart audit verify` will detect the break and report which activity was tampered. If tampering is detected at daemon startup, the daemon switches to read-only mode (writes rejected with `E_AUDIT_TAMPER`) so you can investigate and restore from backup.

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
| `g D` | Deleted | Soft-deleted issues, for restore |

In **Activity** view the detail pane shows the global audit feed (50 events per page). Use `j`/`k` to scroll; at the bottom of loaded rows, `j` or `]` loads the next page and places the first new row at the top of the viewport. The title shows `N loaded+` while more pages exist. `r` reloads from the newest events.

### Actions

Single-key actions on the selected issue:

| Key | Action |
|-----|--------|
| `s` | Cycle / set state |
| `a` | Cycle assignee (unassigned → me) |
| `A` | Assign to an actor handle or ID; empty input unassigns |
| `b` | Add a blocked-by dependency |
| `B` | Remove a blocked-by dependency |
| `i` | Set iteration by ID or name; empty input clears |
| `R` | Restore a deleted issue by key or ID |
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

### Connected mode (TUI)

Point the TUI at a shared `beart-server` instead of the local daemon:

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_TOKEN=YOUR_HUMAN_TOKEN   # a human token, not an agent token
beart-tui
```

- The server certificate must be trusted by the system store. The TUI does not skip
  certificate checks.
- Token lookup order differs by mode. Full rules: [tui.md §14](tui.md#14-connected-mode-shared-server).
- Unset `BEART_REMOTE` to return to the local daemon.

---

## AI agents via MCP

Beart is designed for heavy AI agent use. Agents connect via the MCP (Model Context Protocol) server, which talks to the same local daemon (or shared server) as the CLI and terminal UI — but with the agent's own token and permissions.

### Creating agent tokens

```bash
# Create an agent with default capabilities (full MCP tool surface)
beart agent add my-devbot
# Output:
# Agent created: my-devbot (ID: 01916d52-...)
# Token: REDACTED
# SAVE THIS TOKEN — it will not be shown again
```

```bash
# Create with custom capabilities
beart agent add read-only-bot --caps '{"allow":["issue.get","issue.list","search.*","project.get","project.list"],"deny":[]}'

# List agents (tokens redacted)
beart agent list

# Revoke an agent (disables, preserves audit history)
beart agent revoke <agent-id>

# Replace an agent's token (same agent, old token stops working immediately)
beart agent rotate-token <agent-id>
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
        "BEART_AGENT_TOKEN": "REDACTED",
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
| **Keepalive** | Sends `session.ping` to the daemon every 90s (daemon idle timeout is 5 min). A failed ping drops the client and redials. |
| **Deadlines** | Read/write deadlines follow the call context. A timeout or deadline is treated as a dead connection. |
| **Auto-reconnect** | On timeout, `broken pipe`, EOF, or connection reset, close the client and redial with backoff and jitter. |
| **Safe retry** | After reconnect, retry once for read-only methods. Writes that support `idempotency_key` get a minted key before the first attempt so a retry cannot duplicate the mutation. Other writes are not replayed. |
| **E_UNAVAILABLE** | While the writer is down, tool calls return structured `E_UNAVAILABLE` within the ping + connect budget (about 7s by default), not a 30s hang. |
| **SIGTERM / SIGINT** | Cancel the process, stop keepalive, close the writer client, and exit promptly, including mid-call and while blocked on stdin. |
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

**Error handling**: validation and business errors (blocked, cycle detected, not found, …) come back as MCP tool results with `isError=true` so agents can react. Transport failures surface as MCP protocol errors.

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
beart issue update <issue-id> --iteration "Sprint 14"

# 3. Break down into sub-tasks
beart issue create --project <id> --title "OAuth: provider config" --parent <issue-id>
beart issue create --project <id> --title "OAuth: token refresh" --parent <issue-id>

# 4. Set up dependencies
beart issue dep add <refresh-issue> --blocked-by <config-issue>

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
beart issue dep list <issue-id>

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
include_config = true   # include config/key material (encrypted by restic)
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
Dropbox, iCloud, Nextcloud, NFS/SMB, or similar live file sync / network filesystems.

SQLite and the audit history assume **one writer process on local disk**. Live sync
or a network filesystem under the data directory risks corruption and can break the
audit chain — even if you intend “only one writer.” This is a **permanent non-goal**.

Safe alternatives:

| Goal | Do this instead |
|------|-----------------|
| Offsite durability | `beart backup` + opt-in `[offsite]` restic/rclone ([ops.md](ops.md)) |
| Second laptop / cloud agents | Shared server: thin clients → **`beart-server`** ([self-host.md](self-host.md), [connect-remote.md](connect-remote.md)) |
| Read-only reporting later | Future one-way replica work — not live multi-writer sync |

`beart doctor` warns best-effort if it finds sync markers (e.g. `.stfolder`) under the data dir.

---

## Environment variables

Set these in your shell or in an MCP host's `env` block. Config values in `config.toml` are
used when a variable is unset. Never paste real token values into tickets or chat.

| Variable | Read by | Purpose | Default |
|----------|---------|---------|---------|
| `BEART_REMOTE` | `beart`, `beart-mcp`, `beart-tui` | Connect to a `beart-server` at `tls://host:port` instead of the local socket. | unset (local daemon) |
| `BEART_AGENT_TOKEN` | `beart`, `beart-mcp`, `beart-tui` | Token for MCP, connected CLI, or TUI use. An agent token for MCP; a human token for interactive use. | unset (falls back to `user_token` in config) |
| `BEART_TOKEN` | `beart-tui` | Token for the TUI. Order differs by mode; see [tui.md §14](tui.md#14-connected-mode-shared-server). | unset |
| `BEART_SOCKET_PATH` | `beart`, `beart-mcp`, `beart-tui` | Override the local daemon socket path. | `$XDG_RUNTIME_DIR/local-tracker/core.sock` |
| `BEART_CONFIG` | `beartd` | Path to `config.toml`. | `~/.config/local-tracker/config.toml` |
| `BEART_TUI_LOG` | `beart-tui` | Write the TUI log to this file path. | unset (no file log) |
| `BEART_MCP_LOG` | `beart-mcp` | Write the MCP transport log to this file path. | unset |
| `BEART_MCP_REQUEST_TIMEOUT` | `beart-mcp` | Per-request timeout (Go duration, e.g. `30s`). | `30s` |
| `BEART_MCP_PING_TIMEOUT` | `beart-mcp` | Ping timeout for connection health checks. | `2s` |
| `BEART_MCP_KEEPALIVE_INTERVAL` | `beart-mcp` | Interval between keepalive pings. | `90s` |
| `BEART_MCP_CONNECT_TIMEOUT` | `beart-mcp` | Timeout for one connect attempt. | `5s` |
| `BEART_MCP_CONNECT_BUDGET` | `beart-mcp` | Total time budget for reconnecting. | `5s` |
| `BEART_MCP_CONNECT_BACKOFF` | `beart-mcp` | Initial backoff between connect attempts. | `100ms` |
| `BEART_LISTEN` | `beart-server` | TLS listen address (`host:port`). Plaintext is refused. | `127.0.0.1:8443` |
| `BEART_DATA_DIR` | `beart-server` | Data directory (required). | none |
| `BEART_TENANT` | `beart-server` | Tenant ID (one SQLite database per tenant). | `default` |
| `BEART_TLS_CERT` | `beart-server` | TLS certificate PEM (required). | none |
| `BEART_TLS_KEY` | `beart-server` | TLS private key PEM (required, mode 0600). | none |
| `XDG_CONFIG_HOME` | all | Base for the config directory. | `~/.config` |
| `XDG_DATA_HOME` | all | Base for the data directory. | `~/.local/share` |
| `XDG_RUNTIME_DIR` | all | Base for the socket directory. | `/run/user/<uid>` |

`beart-server` flags (`-listen`, `-data-dir`, `-tenant`, `-tls-cert`, `-tls-key`) override the
matching variables.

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

Checks: config file, database, local socket (skipped when `BEART_REMOTE` is set), daemon /
`beart-server` status, `beart-mcp` binary (warns if it's a shell script), optional agent
token auth, systemd unit state (personal mode), secret file permissions, unsafe data-dir
sync markers, and — in shared-server mode — remote TLS handshake/cert health plus a listen-safety hint.

Connected-mode example:

```bash
BEART_REMOTE=tls://beart.example:8443 beart doctor
# expect [ok]/[warn] remote TLS: … handshake ok (TLS 1.3); leaf … expires …
# expect [ok] server listen safety: beart-server requires TLS cert+key …
```

Operators verify the server bind address on the host (`ss -tlnp`, unit/Compose listen config).
`beart-server` refuses plaintext listen (no cert/key). Prefer a specific host or reverse-proxy
TLS termination — see [self-host.md](self-host.md).

### `beart mcp config`

Print a ready-to-paste MCP host snippet:

```bash
beart mcp config --token YOUR_TOKEN              # Cursor / Claude (mcpServers)
beart mcp config --token YOUR_TOKEN --format kilo  # Kilo Code (kilo.jsonc)
# Shared server (agents / second laptop):
beart mcp config --token YOUR_TOKEN --remote tls://beart.example.com:8443
```

Personal mode sets `BEART_SOCKET_PATH`. Shared-server mode sets `BEART_REMOTE` and omits the
socket. Use a dedicated agent token only — never bootstrap-user / personal user tokens in
cloud MCP. Full guide: [connect-remote.md](connect-remote.md).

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

MCP stdout is reserved for the MCP protocol — never redirect stdout. Log to stderr or `BEART_MCP_LOG` only.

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

### Verbose diagnostics checklist

Before a fresh install or a heavy debugging session, enable verbose logging:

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
- **Audit trail** (`beart activity list`): every change by user or agent. Permanent and checkable. Use audit for "who changed what"; use operational logs for "why did the connection fail."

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

Two layers: **Cursor ↔ beart-mcp** (stdio) and **beart-mcp ↔ daemon** (local socket or shared server).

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
| `invalid JSON-RPC request` | Session continues; ignore unless it keeps repeating |
| `unknown method: ping` | Stale `beart-mcp` binary — rebuild + restart MCP |
| `daemon connection lost, reconnecting...` | Auto-recovering; if persistent, restart `beart-daemon` |

See `docs/mcp.md` § Connection resilience for full details.

### MCP tools return internal error on issue keys

Fixed in current builds: issue-scoped writes now resolve keys like `BRT-47` to UUIDs before DB/audit operations. If you still see `-32000 internal error` on `beart issue state ENG-104`, upgrade `beartd` and restart the daemon.

---

## Connected mode (shared server)

Use one **`beart-server`** with encryption — not file-sync of `data.db`. Expect a bit more
lag than a local-only install (network + encryption); see [self-host.md](self-host.md)
§ Performance & limits.

| Goal | Doc |
|------|-----|
| VPS / Docker | [self-host.md](self-host.md) |
| Raspberry Pi | [self-host-raspberry-pi.md](self-host-raspberry-pi.md) |
| New laptop / MCP | [connect-remote.md](connect-remote.md) |
| Move personal DB | [migrate.md](migrate.md) |

### Users (connected mode)

Human users are tokens minted on the server, one per person, so actions are attributed and
each person can be revoked separately. Run these with `BEART_REMOTE` pointing at the server,
authenticated with a bootstrap user or admin token:

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_AGENT_TOKEN=YOUR_BOOTSTRAP_USER_TOKEN   # placeholder

beart user add alice                  # prints the new token once; store it securely
beart user add bob --caps '{"allow":["issue.*","comment.*","project.*"],"deny":[]}'
beart user list                       # ID, name, kind, enabled
beart user revoke <user-id>           # disables the user; the row is kept for audit
beart user rotate-token <user-id>     # replaces the token; prints the new one once
```

- Without `--caps`, `user add` grants the default human capabilities.
- `--caps` takes the same JSON shape as actor capabilities (`allow` / `deny` prefix lists);
  see [security.md §3](security.md#3-capabilities-d-02-d-17).
- Without `BEART_REMOTE`, these commands target your **local** daemon, not the shared server.

### Promoting personal data to the server

`beart server promote` copies your personal `data.db` into a server tenant. Run it on the
server host, and stop the personal daemon first:

```bash
systemctl --user stop beart-daemon
beart server promote --server-data-dir /var/lib/beart-server --tenant default
```

- `--server-data-dir` is required and must match the server's `-data-dir`.
- `--tenant` defaults to `default`.
- `--source-db` overrides the personal database path (default: from config).
- `--force` allows replacing an empty bootstrap stub database only. It never overwrites a
  tenant that already has data.
- It refuses while the personal daemon socket is still accepting connections, to avoid two
  writers.

The full procedure, including what to do after the move, is in [migrate.md](migrate.md).
