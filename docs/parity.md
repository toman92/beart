# Issue feature parity

Verified on 2026-12-31 against Beart `master` at `ca58295` (BRT-147) and the open pull requests listed below. Harbour is [toman92/harbour-beart](https://github.com/toman92/harbour-beart): `main`, plus open PRs [#11](https://github.com/toman92/harbour-beart/pull/11) through [#16](https://github.com/toman92/harbour-beart/pull/16), read from `src/beartclient.cpp`, `src/issuequery.cpp`, and the issue QML. Harbour access was available, so these Harbour cells are from that code.

Cells are `yes`, `no`, or `n/a`. A cell describes `master` / Harbour `main`. The Gap column names the ticket or open PR that covers a missing surface. `n/a` means that surface is not expected to offer the feature.

Open Beart PRs checked:

- [#12 BRT-151](https://github.com/toman92/beart/pull/12): CLI due, labels, iteration, restore, and deleted-issue list.
- [#14 BRT-150](https://github.com/toman92/beart/pull/14): CLI comment list/add and dependency list/add/remove.
- [#15 BRT-148](https://github.com/toman92/beart/pull/15): TUI assign-to-actor, unassign, and blocked-by add/remove. Branched from #14 because #14 is unmerged.

Open Harbour PRs checked:

- [#11 HBT-24](https://github.com/toman92/harbour-beart/pull/11): due date show, set, and clear (`issue update --due` / `--clear-due`).
- [#12 HBT-25](https://github.com/toman92/harbour-beart/pull/12): label chips and `--add-label`.
- [#13 HBT-26](https://github.com/toman92/harbour-beart/pull/13): show and set iteration (`--iteration`).
- [#14 HBT-29](https://github.com/toman92/harbour-beart/pull/14): delete and restore (`issue restore`, `issue deleted`).
- [#15 HBT-20](https://github.com/toman92/harbour-beart/pull/15): server-side list paging, filter, and sort.
- [#16 HBT-27](https://github.com/toman92/harbour-beart/pull/16): comment list and add.

Harbour `main` calls `project list`, `issue list` (project, state, limit, cursor), `issue get`, `issue create`, `issue update` (title, description, priority, assignee, unassign), `issue state`, `issue delete`, `search`, and `agent list`.

| Feature | CLI | TUI | MCP | Harbour | Gap |
|---------|-----|-----|-----|---------|-----|
| Create issue | yes | yes | yes | yes | |
| Set parent on create | yes | yes | yes | no | Harbour create omits `--parent`. No Harbour ticket found. |
| Reparent an existing issue | no | no | no | no | Daemon has `issue.reparent`. No CLI, TUI, MCP, or Harbour command. No ticket found. |
| Show parent and children | yes | no | yes | no | CLI and MCP `issue get` return `refs.parent` and `refs.children`. The TUI shows children and does not show the parent on the detail pane. Harbour `main` reads only the issue object. No ticket found. |
| Get issue | yes | yes | yes | yes | |
| List issues | yes | yes | yes | yes | |
| Page issue list | yes | yes | yes | yes | |
| Sort issue list | yes | yes | yes | no | [HBT-20](https://github.com/toman92/harbour-beart/pull/15) |
| Filter by state | yes | yes | yes | yes | |
| Filter by assignee | yes | yes | yes | no | [HBT-20](https://github.com/toman92/harbour-beart/pull/15) adds `--assignee` and `--mine`. |
| Filter by label | yes | yes | yes | no | Harbour list JSON on current CLI does not include labels. [HBT-20](https://github.com/toman92/harbour-beart/pull/15) still filters labels only when list JSON contains them. [BRT-151](https://github.com/toman92/beart/pull/12) adds labels to CLI list/get JSON. |
| Filter by priority | yes | yes | yes | no | [HBT-20](https://github.com/toman92/harbour-beart/pull/15) |
| Filter by iteration | yes | yes | yes | no | [HBT-20](https://github.com/toman92/harbour-beart/pull/15) reads `iteration_id` from list JSON. |
| Filter due soon / overdue | yes | yes | yes | no | MCP filters `due_before` / `due_after`. [HBT-20](https://github.com/toman92/harbour-beart/pull/15) adds `--due-soon` and `--overdue`. |
| Filter blocked | yes | yes | yes | no | [HBT-20](https://github.com/toman92/harbour-beart/pull/15) adds `--blocked`. |
| Search issues | yes | yes | yes | yes | |
| Edit title | yes | no | yes | yes | TUI creates a title and does not edit it later. [BRT-148](https://github.com/toman92/beart/pull/15) left this out. |
| Edit description | yes | no | yes | yes | Same TUI gap as title. MCP cannot clear a description: an empty `description` is ignored. No ticket found for the MCP clear. |
| Change state | yes | yes | yes | yes | |
| Set priority | yes | yes | yes | yes | |
| Assign to an actor | yes | no | yes | yes | TUI `a` assigns only the current actor. [BRT-148](https://github.com/toman92/beart/pull/15) adds `A`. |
| Unassign | yes | no | no | yes | TUI `a` unassigns only when the issue is assigned to the current actor. MCP `update_issue` drops an empty `assignee_id`, so it cannot send the daemon's unassign value. [BRT-148](https://github.com/toman92/beart/pull/15). BRT-128 covered MCP unassign; the current handler still ignores `""`. |
| Set due date on create | yes | no | yes | no | TUI can set the due date after create (`d`). [HBT-24](https://github.com/toman92/harbour-beart/pull/11) |
| Change or clear due date | no | yes | yes | no | CLI update on `master` has no `--due`. MCP `update_issue` can set `due_date` and ignores an empty value, so it cannot clear a due date. [BRT-151](https://github.com/toman92/beart/pull/12), [HBT-24](https://github.com/toman92/harbour-beart/pull/11). No MCP ticket found for clear. |
| Show due date | yes | yes | yes | no | `issue get --json` includes `due_date`. Harbour `main` does not display it. [HBT-24](https://github.com/toman92/harbour-beart/pull/11) |
| Set labels on create | yes | no | yes | no | TUI can toggle labels after create (`l`). [HBT-25](https://github.com/toman92/harbour-beart/pull/12) |
| Add or remove labels later | no | yes | yes | no | CLI `master` has no label assign on `issue update`. [BRT-151](https://github.com/toman92/beart/pull/12), [HBT-25](https://github.com/toman92/harbour-beart/pull/12) |
| Show labels | yes | yes | yes | no | CLI `issue get` returns `refs.labels`. [HBT-25](https://github.com/toman92/harbour-beart/pull/12) |
| Set iteration on create | no | no | yes | no | CLI create has no `--iteration`. [BRT-151](https://github.com/toman92/beart/pull/12) adds update, not create. [HBT-26](https://github.com/toman92/harbour-beart/pull/13) sets iteration on an existing issue. |
| Change or clear iteration | no | no | yes | no | MCP can set `iteration_id` and ignores an empty value, so it cannot clear. TUI filters by iteration and does not assign one. [BRT-151](https://github.com/toman92/beart/pull/12), [HBT-26](https://github.com/toman92/harbour-beart/pull/13), [BRT-148](https://github.com/toman92/beart/pull/15) left TUI assignment out. No MCP ticket found for clear. |
| Show iteration | yes | no | yes | no | Issue JSON includes `iteration_id`. The TUI detail pane does not print it. [HBT-26](https://github.com/toman92/harbour-beart/pull/13) |
| List dependencies | yes | yes | yes | no | CLI `master` shows blockers on `issue get`. Dedicated `issue dep list` is [BRT-150](https://github.com/toman92/beart/pull/14). No Harbour ticket found. |
| Add or remove a dependency | no | no | yes | no | [BRT-150](https://github.com/toman92/beart/pull/14), [BRT-148](https://github.com/toman92/beart/pull/15). No Harbour ticket found. |
| List comments | no | yes | yes | no | [BRT-150](https://github.com/toman92/beart/pull/14), [HBT-27](https://github.com/toman92/harbour-beart/pull/16) |
| Add a comment | no | yes | yes | no | [BRT-150](https://github.com/toman92/beart/pull/14), [HBT-27](https://github.com/toman92/harbour-beart/pull/16) |
| Edit or delete a comment | no | no | yes | no | MCP `update_comment` and `delete_comment`. No CLI, TUI, or Harbour ticket found. |
| Soft-delete an issue | yes | yes | yes | yes | |
| List deleted issues | no | no | no | no | [BRT-151](https://github.com/toman92/beart/pull/12) adds `issue deleted`. [HBT-29](https://github.com/toman92/harbour-beart/pull/14) uses it. |
| Restore a deleted issue | no | no | no | no | Daemon has `issue.restore`. [BRT-151](https://github.com/toman92/beart/pull/12), [HBT-29](https://github.com/toman92/harbour-beart/pull/14). TUI restore was left out of [BRT-148](https://github.com/toman92/beart/pull/15) because the CLI on that branch cannot restore. No MCP restore tool. |
| Issue activity history | yes | yes | yes | no | CLI: `beart --json activity list --issue <id-or-key>`. HBT-28 is the Harbour activity page; no open Harbour PR for it was found among #11–#16. |
| Optimistic concurrency on update | yes | yes | yes | yes | TUI sends `expected_version` for state, priority, and due date. Assignee and label writes omit it. No ticket found. |
| Admin: agents, users, backup, config | yes | n/a | n/a | n/a | Admin stays CLI-only. [BRT-148](https://github.com/toman92/beart/pull/15) |

## How to read a gap

If a later pull request lands, update the matching cell to `yes` and clear the Gap text for that surface. Keep the ticket link while any surface is still `no`.
