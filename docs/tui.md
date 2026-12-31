# TUI (Rust / ratatui)

> Decisions: D-19 (form factor), D-20 (usability/info architecture), D-21 (Linux/GTK4
> roadmap), D-30 (shared client crate).

## 1. Form factor (D-19)

**TUI v1** using [`ratatui`](https://ratatui.rs) + [`crossterm`](https://github.com/crossterm-rs/crossterm).
- Lowest footprint: pure terminal, no GPU/window-system/webview dependency, tiny binary,
  instant start. SSH/tmux-friendly — runs alongside your editor and agents.
- Live updates via the subscribe/notifications path (D-11): subscribes on connect +
  re-renders affected rows.
- **Rust + GTK4 GUI** is the **roadmap** for GNOME-50-native boards/timelines, reusing
  the shared Rust UDS-client crate (`tui/client`) so both UIs hit the daemon identically.

**Hard acceptance bar (D-20):** the TUI must be genuinely easy to use and information-dense
for looking + managing quickly. It is **not** a stripped-down afterthought.

## 2. Layout — dense 3-pane + command/status bar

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
│   • docs      │                                      │ # Fix login bug      │
│               │                                      │ The session expires… │
│               │                                      │ ── sub-tasks (3) ──  │
│               │                                      │  • ENG-105 todo      │
│               │                                      │ ── deps ──           │
│               │                                      │  blocked by: ENG-103 │
│               │                                      │ ── activity ──       │
│               │                                      │  devbot → in_progress│
├───────────────┴─────────────────────────────────────┴──────────────────────┤
│ All 15 · ENG · backlog+todo+in_progress · 1/1  [n]ew [s]tate [a]ssign [/]search │
└────────────────────────────────────────────────────────────────────────────────┘
```

- **Left sidebar**: project / iteration / label filter tree (collapsible). Selecting a
  node filters the list.
- **Center list**: compact rows — `key | state glyph | priority | title | assignee |
  labels | due | #children`. Configurable compact/comfortable density.
- **Right detail**: selected issue — markdown-rendered description, sub-tasks (first
  page + count), blocking/blocked-by deps, recent activity/audit tail, comments.
- **Bottom command/status bar**: current filter summary, counts, quick-key hints, and
  the last "agent X updated" indicator (D-20).

### State glyphs (compact)

`○` backlog · `·` todo · `▶` in_progress · `✎` review · `✓` done

## 3. Global command palette (the biggest "easy + fast" affordance)

`Ctrl-K` or `:` opens a fuzzy palette (Linear cmd-K style):
- Jump to issue by key/title (`ENG-104`, "login")
- Launch any action ("new issue", "assign to devbot", "move to review", "add label bug")
- Switch view ("board", "mine", "blocked")
- Run a quick filter ("due this week", "overdue")

Fuzzy matching over issue keys + titles + actions; Enter executes; Esc cancels.

## 4. Keybindings — dual (D-20)

Both **vim (hjkl)** and **arrow keys** work for navigation. Single-key actions for speed:

| Key | Action |
|-----|--------|
| `s` | Cycle / set state |
| `a` | Cycle assignee (unassigned → me) |
| `A` | Assign to an actor handle or ID; empty input unassigns |
| `b` | Add a blocked-by dependency (prompt for the blocking issue) |
| `B` | Remove a blocked-by dependency (prompt for the blocking issue) |
| `i` | Set iteration by ID or name; empty input clears |
| `R` | Restore a deleted issue by key or ID |
| `g D` | List deleted issues |
| `l` | Manage labels |
| `d` | Set due date |
| `p` | Set priority |
| `c` | Add / edit comment |
| `x` | Delete (soft) |
| `/` | Search (FTS5) |
| `n` | New issue |
| `r` | Refresh (refetch) |
| `Enter` | Open issue in detail pane |
| `g` then key | Go to view (see below) |
| `f` | Quick filter |
| `?` | Help / keymap |
| `q` | Quit |
| `Ctrl-K` / `:` | Command palette |
| `Tab` | Cycle focus between panes |

Multi-key sequences use a leader (e.g. `g` then a letter) to keep single-key actions
free.

## 5. Views (switch with `g` + letter, 1-2 keys)

| View | Key | What |
|------|-----|------|
| All Issues (cross-project) | `ga` | Every non-deleted issue across projects |
| Project | `gp` | Current project's issues |
| Iteration | `gi` | Current iteration's issues |
| Board | `gb` | Horizontal state-grouped kanban panes (backlog · todo · in_progress · review · done) |
| Backlog | `gB` | state=backlog only |
| Mine | `gm` | assignee = current user |
| Blocked | `gk` | issues with pending blockers |
| Search results | `g/` | last FTS5 results |
| Activity | `gA` | global audit feed (all issues + system events) |

In **Activity** view the detail pane lists the global feed with **cursor pagination** (50 events per page). Keys: `j`/`k` scroll; `]` or `j` at the last loaded row fetches the next page (selection lands on the first new row at the top of the viewport). Title shows `N loaded+` when more history exists; `r` refreshes from the newest events.

The **Board** view uses the **full terminal width** for kanban columns (no sidebar/detail panes). Keys with board column focus:
- `h`/`l` or arrow keys — **focus** the previous/next column (including empty columns)
- `{`/`}` or `[`/`]` — **move the selected issue** to the previous/next column (state changes; leftmost column is backlog)
- `j`/`k` — scroll within the focused column
- `s`/`S` — cycle state forward/backward (`done` reopens to `todo`; return to backlog via `todo` or `{` column steps)
- `Enter` — open issue detail in an overlay (`Esc` to close; `j`/`k` scrolls within overlay)

## 6. Sort order (`o` leader)

Change issue list sort (session-persisted):
- **Default:** `workflow` (`state_importance`) — review → in_progress → todo → backlog → done (done always last); within each state, `updated_at desc`
- `o w` — workflow (state importance) · `o u` — updated_at · `o c` — created_at · `o p` — priority · `o d` — due_date · `o k` — sequence_number
- `O` (shift) — toggle asc/desc
- `u` or `Ctrl-z` — undo last state change (session stack, up to 32)

## Status bar (small terminals)

The bottom bar always shows the current view, filter summary, and sort mode. Key hints are included when space allows. On narrow terminals, the **entire status line** (summary + hints) scrolls as one unit so nothing is clipped off-screen — full keymap remains in `?` help.

Current sort is shown in the issue list header and status bar.

## 7. Quick filters (1-2 keys via `f`)

`f` opens a filter menu; common presets are single-key:
- `s` by state · `a` by assignee · `l` by label · `p` by priority · `P` by project ·
  `i` by iteration · `b` blocked-only · `d` due-soon · `D` overdue · `x` clear filters

Filters compose (e.g. project=ENG + label=bug + state=in_progress).

## 8. Info density & attribution (D-20)

- Configurable compact/comfortable row height.
- Inline **counts** (children, blockers).
- Inline **attribution**: show which agent last touched an issue (`actor_id` → name),
  and a subtle "agent X updated" indicator when a notification arrives (D-11).
- Color by state/priority; dim soft-deleted (only shown when `deleted` filter on, user
  capability).

## 9. Live updates (D-11)

- On connect: call `subscribe` (all events within actor visibility).
- On a notification: re-render the affected row(s); if the selected issue changed,
  refresh the detail pane; show a transient "agent X updated ENG-104" toast + a
  badge on the list row.
- On `subscription.lag`: re-fetch the full current list (the daemon dropped some
  notifications); show a brief "refreshed" notice.
- Connection loss: show a status-bar warning + auto-reconnect with backoff; on reconnect
  re-subscribe + re-fetch.

## 10. Markdown rendering

- Render `description` + comment `body` as markdown in the detail pane (ratatui has
  markdown renderers; keep to a safe subset — headings, lists, code, links, emphasis).
- Raw markdown available via a toggle (`m`).

## 11. Editing flows

- **New issue** (`n`): opens a form (project, title, description [markdown editor],
  state, priority, assignee, labels, due, parent, iteration). Submits with
  `expected_version` omitted (create) + an `idempotency_key` (UUID) so a retry doesn't
  double-create (D-28).
- **Edit field** (single-key then prompt): e.g. `s` → state picker; `a` → assignee
  picker; `l` → label multi-select. Submits with `expected_version` = current displayed
  version; on `E_CONFLICT` re-fetch + show a diff + retry prompt.
- **Comment** (`c`): opens an inline markdown editor; add/update with optimistic
  versioning.

## 12. Shared client crate (D-30)

- `tui/client` is a shared Rust crate wrapping the UDS + length-prefixed JSON-RPC +
  `session.hello` + subscribe. The **GTK4 GUI (roadmap)** reuses this crate so both UIs
  hit the daemon identically.
- `tui/proto` is a hand-maintained mirror of `internal/proto` (Go) — method names,
  error codes, request/response types. **Round-trip integration tests** (a Go test
  that sends a request and asserts the Rust struct round-trips) guard against drift;
  generated protocol bindings are roadmap.

## 13. Footprint target (D-27)

TUI cold start < 150 ms; tiny binary (no toolkit). Documented target in
[testing.md](testing.md) — local target; not automated in CI today.

## 14. Connected mode (shared server)

Set `BEART_REMOTE` to point the TUI at a `beart-server` instead of the local daemon:

```bash
export BEART_REMOTE=tls://beart.example.ts.net:8443
export BEART_TOKEN=YOUR_HUMAN_TOKEN
beart-tui
```

- **Scheme:** `tls://host:port` only. Plaintext is refused by the server.
- **Certificate:** the server certificate must be trusted by the system store. The TUI does
  not skip verification and has no insecure override.
- **TLS version:** the client offers TLS 1.2 and above; the server requires TLS 1.3.
- **Token lookup order** (first non-empty wins):

  | Mode | 1st | 2nd | 3rd |
  |------|-----|-----|-----|
  | Connected (`BEART_REMOTE` set) | `BEART_AGENT_TOKEN` | `BEART_TOKEN` | `user_token` in `config.toml` |
  | Local (`BEART_REMOTE` unset) | `BEART_TOKEN` | `BEART_AGENT_TOKEN` | `user_token` in `config.toml` |

  The TUI exits with an error if none of these is set. The `config.toml` fallback is your
  **personal** token. When connected, set an explicit token so the personal one is not sent to
  a shared server.
- Unset `BEART_REMOTE` to return to the local daemon.

Full variable reference: [usage.md](usage.md#environment-variables). Threat model for remote
access: [security.md](security.md#12-connected-mode).
