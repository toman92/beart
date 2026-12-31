# IPC Protocol (local socket / JSON-RPC 2.0)

Developer wire-format reference. Product guides start at [../README.md](../README.md).

## 1. Transport & framing

- **Transport**: Unix domain socket (local socket file), path
  `$XDG_RUNTIME_DIR/local-tracker/core.sock` (fallback
  `/run/user/$UID/local-tracker/core.sock`), permission `0600`, owned by the user.
- **Protocol**: JSON-RPC 2.0 over that socket.
- **Framing**: length-prefixed. Every message is prefixed with a **4-byte big-endian
  unsigned integer** indicating the byte length of the oncoming JSON payload, then the
  UTF-8 JSON bytes. No delimiters; one frame = one JSON-RPC message.
- **Direction**: bidirectional on a single connection. A client may send
  requests/notifications; the server sends responses + (for subscribed clients) server
  notifications.

## 2. Connection lifecycle & auth handshake (D-03)

**Every connection must authenticate as its first frame.** No other methods are honored
until `session.hello` succeeds.

```
client ──session.hello──▶ server
client ◀──session.ready── server   (or error)
```

### `session.hello` (request)

```json
{
  "jsonrpc": "2.0",
  "method": "session.hello",
  "params": {
    "protocol_version": 1,
    "client": { "name": "beart-tui", "version": "0.1.0" },
    "token": "bt_<base64url>"
  },
  "id": 1
}
```

### `session.ready` (success response)

```json
{
  "jsonrpc": "2.0",
  "result": {
    "protocol_version": 1,
    "server": { "name": "beartd", "version": "0.1.0" },
    "actor": { "id": "...", "name": "alice", "kind": "user", "capabilities": ["*"] }
  },
  "id": 1
}
```

### Handshake rules

- The daemon hashes the token (SHA-256) and looks up `actors.token_hash` where
  `enabled = 1`. On miss/disabled → `E_CAPABILITY_DENIED` and the connection is closed.
- `protocol_version` (D-26): the daemon supports a contiguous range `[min, max]`; if the
  client's value is outside → error with `{code: -32010, message: "unsupported protocol version", data: {supported: [min,max]}}` and the connection is closed. Within range the daemon
  pins to `min(client, max)` and echoes it.
- On success the connection is bound to an `actor_id` + capabilities for its lifetime.
- Auth failures are logged (actor_id if recoverable, never the token) — D-24.

## 3. Error taxonomy (D-13)

JSON-RPC error object: `{ "code": int, "message": string, "data": any }`.

### Predefined JSON-RPC codes (reused)

| Code | Meaning |
|------|---------|
| -32700 | Parse error (invalid JSON / bad frame) |
| -32701 | Invalid request (not a valid JSON-RPC object) |
| -32702 | Method not found |
| -32703 | Invalid params (schema/shape) |

### App error catalog (`-32000..-32099`, stable, enumerated, versioned)

| Constant | Code | Meaning | `data` |
|----------|------|---------|--------|
| `E_INTERNAL` | -32000 | Unexpected internal error | `{trace_id}` |
| `E_CAPABILITY_DENIED` | -32001 | Actor lacks capability for method | `{method, actor_id}` |
| `E_NOT_FOUND` | -32002 | Referenced entity missing | `{entity, id}` |
| `E_VALIDATION` | -32003 | Param failed validation | `{field, reason}` |
| `E_CYCLE_DETECTED` | -32004 | Proposed dependency creates a DAG cycle | `{blocking_id, blocked_id}` |
| `E_BLOCKER_PENDING` | -32005 | Cannot enter active/done; blockers not done | `{blocking_issue_ids:[...], blocking_keys:[...]}` |
| `E_STATE_TRANSITION_INVALID` | -32006 | Invalid state transition (e.g. forbidden done→backlog) | `{from, to}` |
| `E_CONFLICT` | -32007 | Optimistic version mismatch | `{current_version}` |
| `E_AUDIT_TAMPER` | -32008 | Write rejected: chain tamper detected (read-only mode) | `{first_broken_activity_id}` |
| `E_RATE_LIMITED` | -32009 | Per-actor write rate exceeded | `{retry_after_ms}` |
| `E_DEPENDENCY_DEPTH` | -32011 | Dependency graph too deep to validate (depth cap) | `{depth, cap}` |
| `E_PROTOCOL_VERSION` | -32010 | Unsupported protocol version | `{supported:[min,max]}` |

Error codes are stable constants in `internal/proto` (Go) and mirrored in `tui/proto`
(Rust). Never branch on message strings; branch on `code`.

## 4. Limits & DoS guards (D-13)

| Guard | Value | Failure |
|-------|-------|---------|
| Max frame size | 4 MiB | reject frame + close connection |
| Title max | 512 chars | `E_VALIDATION` |
| Description/comment body max | 64 KiB | `E_VALIDATION` |
| Identifier (project) | 2-5 chars | `E_VALIDATION` (schema CHECK) |
| Max concurrent connections | 64 | reject new with `E_INTERNAL`/close |
| Per-request deadline | 30 s | cancel + `E_INTERNAL` |
| Per-connection idle read timeout | 5 min | close connection |
| Per-actor write rate | configurable token-bucket; default generous/off | `E_RATE_LIMITED` |

All params are validated (lengths/enums/UUID format/date format/existence) **before** any
DB write. The validation order: shape → types → constraints → existence → capability →
business rules.

## 5. Pagination (D-12)

All list methods accept and return:

```json
// request params (optional)
{ "limit": 50, "cursor": "<opaque>", "sort": "updated_at", "order": "desc", "filter": { ... } }

// response
{ "items": [ ... ], "next_cursor": "<opaque-or-null>" }
```

- **Cursor**: opaque, base64url-encoded, encoding the last row's sort key + tiebreaker.
  Stable under concurrent inserts (no skips/dupes).
- **Default page size** 50, **hard max** 200 (clamp; `E_VALIDATION` if larger).
- **Default sort** `updated_at DESC` with `sequence_number` tiebreaker. Sort is a request
  param: `state_importance | updated_at | created_at | priority | due_date | sequence_number`,
  order `asc | desc`. Unknown `sort` or `order` values return `E_VALIDATION`.
- **Filter** params (all optional): `project_id`, `state`, `assignee_id`, `label_id`,
  `priority`, `iteration_id`, `parent_id`, `due_before`, `due_after`, `has_parent`,
  `has_children`, `blocked_by` (bool), `blocking` (bool), `deleted` (bool; default
  false — soft-deleted hidden unless requested; user-only capability).
- `list_activities` paginated by `(created_at, id)`.
- Cursor format aligns 1:1 with MCP's `ListPaginatedResult` (no reshaping).

## 6. Notifications / subscription (D-11)

A client may call `subscribe` to receive server-pushed JSON-RPC **notifications**
(messages with no `id`).

### `subscribe` (request)

```json
{
  "jsonrpc": "2.0",
  "method": "subscribe",
  "params": { "filter": { "project_id": "...", "event_types": ["issue.created","issue.updated"] } },
  "id": 2
}
```
Response: `{ "result": { "subscription_id": "..." }, "id": 2 }`. An empty/unset filter
subscribes to all events (within the actor's visibility).

### Notification frames (server → client, no `id`)

```json
{ "jsonrpc": "2.0", "method": "issue.updated",
  "params": { "issue_id": "...", "issue_key": "ENG-104", "changed": ["state","priority"],
              "actor_id": "...", "actor_name": "devbot", "version": 4, "at": "2026-06-20T19:21:54.123Z" } }
```

Event methods: `issue.created`, `issue.updated`, `issue.state_changed`,
`issue.deleted` (soft), `issue.restored`, `issue.reparented`, `dependency.added`,
`dependency.removed`, `comment.added`, `comment.updated`, `comment.deleted`,
`label.added`, `label.removed`, `project.created`, `project.deleted` (soft),
`iteration.created`, `iteration.deleted`, `system.agent_revoked`, `subscription.lag`.

Each carries the `actor_id` so the UI shows who changed it (user vs which agent).

### Backpressure

- Bounded per-subscriber queue (default 256). On overflow: **drop the oldest**
  notifications (liveness over completeness) and emit one `subscription.lag`
  notification so the client re-fetches full state.
- Configurable policy: `drop_oldest` (default) or `close_slow_subscriber`.
- Subscriptions are optional; unsubscribed clients poll list methods.

## 7. Optimistic concurrency & idempotency (D-28)

Both **optional** (omitting = last-write-wins / non-idempotent).

### Optimistic version

Update methods accept optional `expected_version`:

```json
{ "method": "issue.update", "params": { "issue_id": "...", "fields": {"title":"..."},
    "expected_version": 3, "idempotency_key": "uuid" }, "id": 5 }
```
- If `expected_version` provided and `!= current` → `E_CONFLICT` with
  `{current_version}`; caller re-fetches + retries.
- The daemon increments `version` on each successful update.

### Idempotency

- Write methods accept optional `idempotency_key` (client-generated UUID).
- The daemon stores `(actor_id, key, method, response, created_at, expires_at)` in
  `idempotency` (TTL ~24h). A repeat call with the same `(actor_id, key)` within the
  window returns the **cached response without re-executing**.
- Keys are scoped per actor. TTL cleanup via the `expires_at` index scan.

## 8. Method namespace (v1, non-exhaustive)

Grouped by prefix; full schemas live in `internal/proto`. Capabilities are matched by
method **prefix** (see `security.md`).

- `session.*`: `hello`, `bye`, `ping`
- `daemon.*`: `status`
- `subscribe` / `unsubscribe`
- `project.*`: `create`, `get`, `list`, `update`, `delete` (soft), `restore`
- `iteration.*`: `create`, `get`, `list`, `update`, `delete`
- `label.*`: `create`, `get`, `list`, `update`, `delete`, `assign` (to issue), `unassign`
- `issue.*`: `create`, `get`, `get_tree`, `list`, `update`, `update_state`, `delete`
  (soft), `restore`, `reparent`, `set_assignee`, `set_priority`, `set_due`,
  `change_iteration`
  - `set_assignee`: `actor_id` is an actor UUID or a handle (actor name,
    case-insensitive), resolved by the daemon; null or omitted unassigns. The target
    must exist and be enabled (`E_VALIDATION` otherwise). Accepts `expected_version`.
  - `get` and `list` results include a read-only `assignee_name`, omitted when
    unassigned.
- `dependency.*`: `add`, `remove`, `list` (blocking/blocked-by)
  - `add` stores `(blocking_issue_id, blocked_issue_id)`: the blocking issue blocks the blocked issue. A self-edge is `E_VALIDATION`; a duplicate edge is `E_CONFLICT`.
  - `list` returns `blocking` (issues this issue blocks) and `blocked_by` (issues that block this issue).
- `comment.*`: `add`, `update`, `delete`, `list`, `get`
  - `list` accepts `limit` and `cursor` and returns `{items, next_cursor}`. Each item includes `author_id` and `author_name`.
- `search.*`: `issues`
- `audit.*`: `verify`, `list_activities`
- `agent.*` (user-only): `add`, `list`, `revoke`, `update` (caps), `rotate_token`
- `user.*` (user-only): `add`, `list`, `revoke`, `rotate_token`

All list methods use the pagination envelope; all write methods accept
`expected_version` + `idempotency_key` where applicable.
