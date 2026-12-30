---
name: beart
description: Use when managing Beart issues, projects, labels, iterations, comments, or dependencies through MCP tools or the beart CLI. Covers the 31 MCP tools, states, blockers, optimistic concurrency, pagination, and safe deletion.
version: 1.0.0
---

# Beart

Beart is a local-first issue tracker. Agents manage it through the MCP server (`beart-mcp`) or the `beart` CLI. This skill makes an agent fluent in both. It works with any model or provider and is plain Markdown.

This is an agent-usage guide. It is not `AGENTS.md`, which covers developing Beart itself.

## 1. Choose an interface

1. **MCP first.** Use the 31 tools listed in `references/tools.md`. They return structured JSON and enforce capabilities.
2. **CLI fallback.** If MCP is unavailable, run `beart --json <command>`. Add `--json` for machine-readable output. Without it, output is human text.

## 2. Connect

- **Local (default).** `beart-mcp` talks to the local daemon over a Unix socket (`BEART_SOCKET_PATH`).
- **Connected (shared server).** Set `BEART_REMOTE=tls://<host>:<port>` and `BEART_AGENT_TOKEN=<token>`. Run `beart mcp config --format cursor` to print a host config. Do not paste the output with real values into chat.
- **Secrets.** Tokens are `bt_...` values. Never print, log, or quote them. Read them from the environment. If you must check whether one is set, report only "set" or "unset".
- **Health check.** `beart doctor` verifies install, daemon, and MCP readiness. `beart mcp tools` lists the tools the current token can call.

## 3. Core model

- **Projects** have a short identifier (2–5 chars, for example `ENG`). Issues are addressed by UUID or key (`ENG-104`).
- **States** are exactly: `backlog`, `todo`, `in_progress`, `review`, `done`. Use these strings exactly.
- **Priority** is one of: `urgent`, `high`, `medium`, `low`, `none`. The default is `medium`.
- **Parent and child issues** form a tree. Nesting is capped at a configurable depth (default 10).
- **Dependencies** are blockers: "X blocks Y".
- **Iterations** are sprints with a start and end date (`YYYY-MM-DD`).
- **Labels** are per project. Passing `label_names` creates missing labels.

## 4. State transitions and blockers

- Any state can move to any other state. Backward moves are allowed, and `done` is not terminal.
- **Blocker check.** Moving an issue into `in_progress`, `review`, or `done` fails with `E_BLOCKER_PENDING` (`-32005`) if any blocking issue is not `done`. The error lists the blocking IDs. Finish or unblock those first.
- Moving to `todo` or `backlog` is always allowed, even when blocked. Use this for triage.
- `done → backlog` is forbidden by default (`E_STATE_TRANSITION_INVALID`). To reopen, move `done → in_progress`.
- **Parent rollups** (per project, defaults shown):
  - When all children are `done`, the parent moves to `review` (`auto_complete_parent=review`).
  - When a child reopens, the parent reopens (`auto_reopen_parent=1`).
  - Setting `auto_complete_parent=off` disables the upward rollup.

## 5. Workflows

**Find**
- `search_issues` for full-text search (FTS5 `MATCH` syntax, for example `"login" AND NOT old`).
- `list_issues` for filtered lists. Filters include `project_id`, `state`, `priority`, `label_key`, `iteration_id`, `parent_id`, `blocked_by`, `blocking`, `due_before` and `due_after`. Sort with `sort` and `order`.
- `get_issue` takes a UUID or key. `get_issue_tree` expands the subtree, with `depth` to limit nesting.

**Create**
1. Confirm the project with `list_projects`. Do not guess an identifier.
2. `create_issue` with `project_id` and `title` (max 512 chars). Optional: `description` (markdown), `priority`, `state`, `parent_id`, `label_names`, `iteration_id`, `assignee_id`, `due_date`.
3. Pass an `idempotency_key` when retrying a create, so a retry does not duplicate it.

**Edit**
- `update_issue` changes title, description, priority, labels, iteration, assignee, or due date.
- **Empty description.** `update_issue` ignores an empty string for `description`, because the empty string is treated as unset. To clear a description, the operation is not currently supported over MCP. Tell the user, and do not claim it was cleared.
- Use `expected_version` from the last read. If it no longer matches, the call fails with `E_CONFLICT` (`-32007`). Re-read the issue and retry.

**Link**
- `add_dependency(blocking_issue_id, blocked_issue_id)` to add a blocker. `remove_dependency` removes one. `list_dependencies` shows both directions.
- Parent changes: the `issue.reparent` capability is denied for agents by default. Ask the user to do it.

**Close**
- `update_issue_state(issue_id, state="done")`. Blocker checks apply.

**Comment**
- `add_comment` (markdown, max 64 KiB), `list_comments` (paginated), `update_comment`, `delete_comment`.

**Audit**
- `list_activities` shows the history, optionally filtered by `issue_id`. Every state change is recorded in an HMAC chain.

## 6. Pagination and concurrency

- List tools return `nextCursor`. Pass it back as `cursor`. An empty cursor means the end. `limit` defaults to 50, max 200.
- Writes accept `expected_version` (optimistic concurrency) and `idempotency_key` (safe retry). Use both on automated writes.

## 7. Deletion and restore

- **Ask the user before any delete** (`delete_issue`, `delete_project`, `delete_label`, `delete_iteration`, `delete_comment`). Deletes are soft, but they still change the user's data. Never delete in bulk without explicit approval.
- Agent defaults deny `project.restore` and `issue.restore`. Restore is a human action.

## 8. Errors and capabilities

Errors are JSON-RPC style with a numeric code:

| Code | Name | Meaning |
|---|---|---|
| -32001 | `CAPABILITY_DENIED` | Token lacks the capability. Do not retry. Report it. |
| -32002 | `NOT_FOUND` | Wrong ID or key, or soft-deleted. |
| -32003 | `VALIDATION` | Bad field. Check the enum or format. |
| -32004 | `CYCLE_DETECTED` | Dependency would form a loop. |
| -32005 | `BLOCKER_PENDING` | Blockers not done. Read the blocking IDs from the error data. |
| -32006 | `STATE_TRANSITION_INVALID` | Forbidden transition (for example `done → backlog`). |
| -32007 | `CONFLICT` | `expected_version` is stale. Re-read and retry. |
| -32009 | `RATE_LIMITED` | Back off and retry later. |
| -32011 | `DEPENDENCY_DEPTH` | Nesting or dependency depth exceeded. |

Default agent capabilities allow `issue.*`, `dependency.*`, `comment.*`, `label.*`, `search.*`, `iteration.*`, `project.*`, and `audit.list_activities`. They deny `project.restore`, `issue.restore`, `issue.reparent`, `agent.*`, `user.*`, `daemon.*`, and `audit.verify`. If a call is denied, say so and name the capability. Do not try to work around it.

## 9. Resources

Five read-only resources are available through MCP:

- `beart://issue/{issue_key}`
- `beart://project/{project_id}`
- `beart://iteration/{iteration_id}`
- `beart://issue/{issue_key}/log`
- `beart://issue/{issue_key}/comments`

Use them to load context cheaply before editing.

## 10. Known mismatches (verified against code)

- `docs/usage.md` documents `beart issue update <id> --parent` and `beart issue restore <id>`. The CLI implements neither. `issue update` supports only `--title`, `--priority`, and `--state`. Reparent and restore are not available from the CLI.
- MCP `update_issue` cannot clear a description, because an empty string is treated as unset (`stringPtrArg`).

If a doc and the code disagree, trust the code and tell the user.

## 11. Rules

- Ask before deleting anything.
- Never print tokens, hostnames, or IPs in chat, commits, or public docs.
- Prefer the MCP tools. Use CLI only when MCP is unavailable.
- Use `expected_version` on updates made from stale reads.
- Report `CAPABILITY_DENIED` and blocker errors plainly. They are not bugs to work around.
