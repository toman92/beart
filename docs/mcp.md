# MCP (Model Context Protocol)

> Decisions: D-17 (MCP surface), D-18 (errors & result shape), D-26 (versioning).

## 1. Server process & transport (D-17)

`beart-mcp` is a small **Go** binary using **stdio** transport:
- The MCP host (Claude Desktop, Kilo, Cline, etc.) spawns it as a subprocess per session.
- It reads from env:
  - `BEART_AGENT_TOKEN` — the agent's `bt_<base64url>` token (minted via
    `beart agent add`).
  - `BEART_SOCKET_PATH` — the UDS path (default
    `$XDG_RUNTIME_DIR/local-tracker/core.sock`).
- It dials the UDS, calls `session.hello` with the token + `protocol_version`, and pins
  the negotiated version. Every MCP tool call is authenticated + attributed to the
  agent's `actor_id` in the audit trail.
- **Go** is chosen so it shares `internal/proto` + `internal/client` + tests with the
  daemon (one language, one test suite).
- Targets the **current stable MCP spec** at release time; the negotiated protocol
  version is pinned in server capabilities.

### Host config example (Claude Desktop / Cursor)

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

Use an absolute path to the compiled binary (typically `~/.local/bin/beart-mcp` after
install). Do not wrap `beart-mcp` in a shell script.

Generate with `beart mcp config --token bt_...`.

### Host config example (Kilo Code)

Kilo uses a different schema — see [Kilo MCP docs](https://kilo.ai/docs/automate/mcp/using-in-kilo-code):

```json
{
  "mcp": {
    "beart": {
      "type": "local",
      "command": ["/home/user/.local/bin/beart-mcp"],
      "environment": {
        "BEART_AGENT_TOKEN": "REDACTED",
        "BEART_SOCKET_PATH": "/run/user/1000/local-tracker/core.sock"
      },
      "enabled": true,
      "timeout": 10000
    }
  }
}
```

Generate with `beart mcp config --token bt_... --format kilo`. Common Kilo UI issues (cannot toggle server on, command/env not visible) are caused by using a string `command` or `env` instead of `command` array + `environment`.

## 2. Exposed primitives (v1)

- **Tools** (primary, fine-grained, 31 — Section 3).
- **Resources & resource templates** (read-only context — Section 4).
- **Prompts** (triage/plan-iteration templates) — **roadmap**, not v1.

Fine-grained tools over coarse mega-tools: agents compose; unambiguous JSON schemas
reduce hallucinated params.

## 3. Tools (v1, 31)

Each tool has a clear JSON schema. All write tools accept optional `expected_version`
(optimistic) + `idempotency_key` (D-28). All list tools return one page + `nextCursor`
(MCP `ListPaginatedResult`, 1:1 with daemon pagination — D-12).

| Tool | Purpose |
|------|---------|
| `create_project` | Create a project (name, identifier[2-5], description) |
| `list_projects` | List projects (paginated, filter deleted) |
| `get_project` | Get a project by id or identifier |
| `update_project` | Update project name, description, auto-complete settings |
| `create_issue` | Create an issue (project, title, description, state?, parent_id?, iteration_id?, priority?, assignee_id?, due_date?, labels?, label_names?) |
| `update_issue` | Update issue fields (labels?, label_names?, expected_version?, idempotency_key?) |
| `update_issue_state` | Transition state (blocker-checked) |
| `get_issue` | Get issue fields + **refs/counts** (not full nested expansion) |
| `get_issue_tree` | Full nested expansion paginated by depth+breadth |
| `list_issues` | Paginated list w/ rich filters (D-12); `label_key` filters by canonical label name across projects |
| `search_issues` | FTS5 `MATCH` query; paginated; snippet + rank |
| `add_dependency` | X blocks Y (cycle-checked, depth-capped) |
| `remove_dependency` | Remove a dependency edge |
| `list_dependencies` | List blocking/blocked-by for an issue |
| `add_comment` | Add a markdown comment |
| `update_comment` | Update a comment (expected_version?) |
| `list_comments` | Paginated comments for an issue |
| `manage_labels` | Add/remove labels by ID or name (`add_label_names` / `remove_label_names`; names are created on add if missing) |
| `list_labels` | List labels (optionally by project) |
| `update_label` | Update label name or color |
| `create_label` | Create a label (idempotent — returns existing if name already exists in project) |
| `list_iterations` | List iterations for a project |
| `get_iteration` | Get an iteration by ID |
| `create_iteration` | Create an iteration (name, start, end) |
| `update_iteration` | Update iteration name or dates |
| `list_activities` | Paginated audit history (by issue or global) |
| `delete_project` | Soft-delete a project (archived; audit chain preserved) |
| `delete_issue` | Soft-delete an issue (children re-parented to the grandparent) |
| `delete_iteration` | Delete an iteration (issues keep their state; `iteration_id` is cleared) |
| `delete_label` | Delete a label |
| `delete_comment` | Soft-delete a comment |

> Capability enforcement: the **daemon** is the source of truth (per token). The MCP
> server registers **31 tools** and `tools/list` returns **all of them**. Capability
> enforcement happens on `tools/call` and in the daemon; denied calls return
> `E_CAPABILITY_DENIED`. Admin/user tokens with `allow: ["*"]` can call everything.

### Connection resilience

`beart-mcp` must stay connected to the writer (personal `beartd` over UDS, or `beart-server`
over TLS when `BEART_REMOTE` is set) while the MCP host may idle for minutes between tool
calls. There are **two connection layers**:

| Layer | What breaks | What recovers |
|-------|-------------|---------------|
| **Host ↔ beart-mcp** (stdio) | Cursor shows "Connection closed" / "Not connected" | Cursor respawns `beart-mcp`; process must not exit on bad stdin |
| **beart-mcp ↔ writer** (UDS or TLS) | Tool calls fail with connection errors | Built-in keepalive + reconnect (below) |

When `BEART_REMOTE=tls://…` is set, dial uses TLS 1.3 to `beart-server` (see
[connect-remote.md](connect-remote.md) and [self-host.md](self-host.md)). TLS sockets enable
TCP keepalive. Server outage, restart, or rollout produces a structured `E_UNAVAILABLE`
error within the ping/connect budget; personal UDS datasets on other machines are unaffected if
those clients leave `BEART_REMOTE` unset.

A timeout or deadline on the writer socket is treated as a dead connection. The cached
client is closed and `beart-mcp` redials. That covers half-open TLS sessions and proxy
blackholes where the old socket never returns EOF, including the isolate case where new
connections succeed and old ones stay dead.

Built-in defenses (writer layer):

1. **Keepalive** — `session.ping` every 90s (under the 5-minute idle timeout). A failed
   keepalive ping drops the client and redials with backoff and jitter.
2. **Deadlines** — read and write deadlines follow the call context. A blackholed
   socket fails after the ping timeout plus the connect budget (defaults 2s + 5s, about
   7s) instead of hanging for the full 30s request timeout.
3. **Reconnect** — on timeout or connection error, close the client and redial with
   backoff and jitter (connect budget default 5s). `reconnect` uses the caller's
   cancellable context.
4. **Retry policy** — after reconnect, retry once: read-only methods (`session.ping`,
   `*.list`, `*.get`, `issue.get_tree`, `search.issues`, `comment.list`/`get`,
   `dependency.list`, `audit.list_activities`, `daemon.status`) and writes that carry
   `idempotency_key`. If a supporting write arrives without a key, `beart-mcp` mints one
   before the first attempt so a retry cannot duplicate the mutation. Other mutations
   (`label.assign`, `label.unassign`, and any write without idempotency) are never replayed.
5. **Unavailable errors** — while the writer is down, tool calls return a structured
   `E_UNAVAILABLE` result. The process does not wait 30s per call.
6. **Initialize probe** — tries writer connectivity on session start; initialize still succeeds if writer is briefly down (retries on tool calls).
7. **Lazy writer connect** — process starts without requiring writer; connect retries with backoff instead of exiting (BRT-72).
8. **MCP `ping`** — host health checks; must return `{}` (do not treat as unknown method).
9. **Stdio hardening** — invalid or oversized stdin lines are logged and skipped; the process
   does not exit (see BRT-71).
10. **Request logging** — every MCP method logged when `BEART_MCP_LOG` is set (includes version + pid at startup).
11. **Diagnostics** — `beart doctor` and `beart mcp config --token <bt_...>` for any host.

Timeouts can be shortened in tests with `BEART_MCP_REQUEST_TIMEOUT`, `BEART_MCP_PING_TIMEOUT`,
`BEART_MCP_CONNECT_TIMEOUT`, `BEART_MCP_CONNECT_BUDGET`, `BEART_MCP_CONNECT_BACKOFF`, and
`BEART_MCP_KEEPALIVE_INTERVAL`.

Install rule: **`beart-mcp` must be the compiled Go binary** on PATH or an absolute path.
Do not wrap it in shell scripts (breaks upgrades, stale processes, and error handling).

#### Multiple beart-mcp processes

Each **MCP host** (Cursor, Kilo Code, Claude Desktop, etc.) spawns its **own** `beart-mcp`
subprocess with a dedicated stdio pipe. Two processes usually means two hosts — not a leak.

```bash
beart doctor   # lists each pid and parent host command
pgrep -a beart-mcp
```

If you only use one host, disable the Beart MCP server in the others (e.g. Kilo **and** Cursor
both configured). True orphans (parent pid 1) should exit when stdin closes; file an issue if not.

When a host restarts MCP it sends **SIGTERM** or **SIGINT**. `beart-mcp` cancels the process
context, stops keepalive, closes the writer client, and exits (target under 2s), including
when a tool call is in flight or the process is blocked reading stdin.

#### Upgrading beart-mcp

After building or installing new binaries, restart MCP in your host (Cursor: toggle the
Beart server off/on in MCP settings). The old subprocess keeps running until the host
restarts it — stale binaries cause symptoms like `unknown method: ping` in logs.

```bash
# From a git checkout (recommended)
./deploy/upgrade.sh --restart-mcp

# Or after building into bin/
beart upgrade --bin-dir ./bin --restart-mcp
```

Do **not** `cp` over `~/.local/bin/beart-mcp` while MCP hosts are running (`Text file busy`).
Do **not** rename the server entry in `mcp.json` to force a refresh — toggle the server
off/on instead.

Optional: set `BEART_MCP_LOG=/path/to/log` in the host env block. Logs go to stderr and the file (0600). Records startup, tool calls (with duration), reconnects, and daemon RPC failures. See `docs/usage.md` § Diagnostics & logging.

**Log patterns (BEART_MCP_LOG):**

| Log line | Meaning |
|----------|---------|
| `stdin closed, shutting down` | Host closed stdio; host will typically respawn a new process |
| `daemon connection lost, reconnecting...` | Writer socket dropped or timed out; auto-reconnect in progress |
| `E_UNAVAILABLE` | Writer still unreachable after the connect budget; retry the tool call |
| `invalid JSON-RPC request` | Bad stdin frame skipped; session continues (post BRT-71) |
| `unknown method: ping` | **Stale binary** — rebuild and restart MCP in the host |
| `starting beart-mcp server version=` | Confirms which binary/pid is running; check after upgrades |
| `received SIGTERM, shutting down` | Host restarted MCP; process exited cleanly |
| `daemon connect attempt` | Daemon was down at tool call; retries in progress |
| `tool … business_error` | Daemon rejected the call (validation, version conflict, etc.) — not a disconnect |

For `update_issue_state` / `update_issue` version conflicts, call `get_issue` first and pass
`expected_version`, or omit it for last-write-wins where supported.

### `get_issue` result shape (D-18)

Returns issue fields + **refs/counts**, **not** full nested expansion:

```json
{
  "issue": {
    "id": "...", "issue_key": "ENG-104", "project_id": "...", "project_key": "ENG",
    "title": "...", "description": "...", "state": "in_progress", "priority": "high",
    "assignee": { "id": "...", "name": "devbot" },
    "labels": [{ "id": "...", "name": "bug", "color": "#ff5733" }],
    "due_date": "2026-07-01", "iteration_id": "...",
    "parent_id": "...", "version": 4,
    "created_at": "...", "updated_at": "..."
  },
  "refs": {
    "parent": { "id": "...", "issue_key": "ENG-100", "title": "..." },
    "children_count": 3,
    "children_first_page": [ { "id": "...", "issue_key": "ENG-105", "title": "...", "state": "todo" } ],
    "children_next_cursor": "...",
    "blocking": [ { "id": "...", "issue_key": "ENG-103", "state": "done" } ],
    "blocked_by": [ { "id": "...", "issue_key": "ENG-107", "state": "in_progress" } ],
    "is_blocked": true
  }
}
```

Use `get_issue_tree` when the full nested subtree is needed (paginated by depth+breadth).

## 4. Resources & resource templates (v1)

Read-only context, returned as MCP resources:

| URI template | Returns |
|--------------|---------|
| `beart://issue/{issue_key}` | Full issue + refs (same as `get_issue`) |
| `beart://project/{project_id_or_identifier}` | Project + counts (issues by state) |
| `beart://iteration/{iteration_id}` | Iteration + derived status + issue counts |
| `beart://issue/{issue_key}/log` | Paginated activity history for an issue |
| `beart://issue/{issue_key}/comments` | Paginated comments |

Resources are read-only (GET semantics); mutations go through tools.

## 5. Error mapping (D-18)

### Business errors → MCP tool result with `isError=true` + structured content

These are **recoverable** — agents should branch on them and retry/fix:

```json
{
  "content": [
    { "type": "text", "text": "Issue ENG-104 cannot start: blockers not done (ENG-103)." },
    { "type": "application/json", "json": {
        "code": -32005, "name": "E_BLOCKER_PENDING",
        "message": "Cannot enter in_progress: blockers not done",
        "data": { "blocking_issue_ids": ["..."], "blocking_keys": ["ENG-103"] }
    } }
  ],
  "isError": true
}
```

Business errors mapped this way:
`E_VALIDATION`, `E_NOT_FOUND`, `E_CAPABILITY_DENIED`, `E_CYCLE_DETECTED`,
`E_BLOCKER_PENDING`, `E_STATE_TRANSITION_INVALID`, `E_CONFLICT`, `E_DEPENDENCY_DEPTH`,
`E_AUDIT_TAMPER`.

### Transport/protocol/internal errors → MCP JSON-RPC error response

`E_INTERNAL`, parse errors, framing errors, unsupported protocol version → standard MCP
JSON-RPC error (fatal-ish; the agent cannot recover by retrying the same call).

### Why split

Agents can programmatically branch: "if `E_BLOCKER_PENDING`, resolve the listed
blockers then retry" vs "if `E_INTERNAL`, stop + surface to the user".

## 6. Result shape & sizing (D-18)

- **No unbounded responses.** All `list_*`/`search`/`get_issue_tree` return one page +
  `nextCursor`.
- **Structured JSON is primary content** (agents parse reliably) + a short
  human-readable text summary, using MCP content blocks. Never text-only prose that
  agents must scrape.
- Large fields (e.g. full description) are included in `get_issue` but **not** in
  `list_issues` (list returns a truncated title/snippet + a fetch hint).

## 7. Capability model (see also `security.md`)

- Capabilities are a JSON **method-prefix allow-list** + a **destructive deny-set**,
  stored per actor in `actors.capabilities`.
- Default agent capabilities (minted by `beart agent add`): allow
  `issue.*, dependency.*, comment.*, label.*, search.*, iteration.*, project.*,
  audit.list_activities`; deny `project.restore, issue.restore, issue.reparent,
  agent.*, daemon.*, audit.verify`.
- Existing agents: `beart agent upgrade-caps --all` applies the current defaults
  (user token required); restart MCP in the host afterward.
- The `user` actor has `["*"]` (unrestricted).
- Enforcement is in the daemon (source of truth); the MCP server is a pass-through that
  maps denials to `E_CAPABILITY_DENIED`.

## 8. Versioning (D-26)

- One product semver across daemon+MCP+CLI+TUI; the MCP server reports its version in
  server capabilities.
- Protocol version negotiated in `session.hello` (D-26); the MCP server forwards it.

## 9. Testing

- MCP server tests assert tool schemas (inputSchema matches `internal/proto`), error
  mapping (business → isError structured; fatal → JSON-RPC error), pagination cursor
  pass-through, and capability denial mapping.
- Integration: spawn daemon in temp dir + run `beart-mcp` over a fake stdio loop,
  exercise each tool end-to-end.
