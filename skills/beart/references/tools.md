# Beart MCP tools (31)

Names are exact. All IDs accept UUIDs. Issue fields accept a UUID or a key such as `ENG-104`, unless noted. Check each tool's schema for the full required list. The key params below were verified against `internal/mcp/tools.go`.

## Projects
- `create_project`: `name`, `identifier` (2–5 chars). Optional: `description`, `seed_labels`, `auto_complete_parent` (`review`|`done`|`off`), `auto_reopen_parent`.
- `list_projects`: `limit`, `cursor`, `sort` (`updated_at`|`created_at`|`name`), `order`.
- `get_project`: project ID or identifier.
- `update_project`: `project_id`. Optional: `name`, `description`, `auto_complete_parent`, `auto_reopen_parent`, `expected_version`.
- `delete_project`: soft delete (archive). Ask the user first.

## Issues
- `create_issue`: `project_id`, `title` (≤512). Optional: `description`, `state`, `priority`, `parent_id`, `label_names`, `labels`, `iteration_id`, `assignee_id`, `due_date` (YYYY-MM-DD), `idempotency_key`.
- `get_issue`: issue ID or key.
- `get_issue_tree`: `issue_id`, optional `depth`.
- `update_issue`: `issue_id`. Optional: `title`, `description`, `priority`, `labels`, `label_names`, `iteration_id`, `assignee_id`, `due_date`, `expected_version`, `idempotency_key`. Empty `description` is ignored.
- `update_issue_state`: `issue_id`, `state`. Optional: `expected_version`, `idempotency_key`. Blocker checks apply.
- `list_issues`: filters `project_id`, `state`, `priority`, `label_id`, `label_key`, `iteration_id`, `parent_id`, `assignee_id`, `has_parent`, `has_children`, `blocked_by`, `blocking`, `due_before`, `due_after`. Sort `sort` (`state_importance`|`updated_at`|`created_at`|`priority`|`due_date`|`sequence_number`), `order`, `limit`, `cursor`.
- `search_issues`: `query` (FTS5 MATCH), `limit`, `cursor`.
- `delete_issue`: soft delete. Ask the user first.

## Dependencies
- `add_dependency`: `blocking_issue_id`, `blocked_issue_id`.
- `remove_dependency`: same two params.
- `list_dependencies`: `issue_id`.

## Comments
- `add_comment`: `issue_id`, `body` (markdown, ≤64 KiB).
- `list_comments`: `issue_id`, `limit`, `cursor`, `sort` (`created_at`|`updated_at`), `order`.
- `update_comment`: `comment_id`, `body`, `expected_version`.
- `delete_comment`: `comment_id`. Ask the user first.

## Labels
- `create_label`: `project_id`, `name`, `color` (hex). Returns the existing label if the name exists.
- `list_labels`: optional `project_id`, `limit`, `cursor`.
- `update_label`: label update (name, color).
- `manage_labels`: `issue_id`. Add or remove by `add_label_names` / `add_labels` and `remove_label_names` / `remove_labels`.
- `delete_label`: ask the user first.

## Iterations
- `create_iteration`: `project_id`, `name`, `start_date`, `end_date` (YYYY-MM-DD).
- `list_iterations`: `project_id`, `limit`, `cursor`.
- `get_iteration`: iteration ID.
- `update_iteration`: iteration ID and fields to change.
- `delete_iteration`: ask the user first.

## Audit
- `list_activities`: optional `issue_id`, `limit`, `cursor`. Read-only.

## Resources (read-only, `beart://`)
- `beart://issue/{issue_key}`
- `beart://project/{project_id}`
- `beart://iteration/{iteration_id}`
- `beart://issue/{issue_key}/log`
- `beart://issue/{issue_key}/comments`

## Count check
`RegisteredToolNames()` in `internal/mcp/tools_diag.go` returns the 31 names. `internal/mcp/skill_test.go` fails if any name is missing from this file.
