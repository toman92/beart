# State Machine & DAG

> Decisions: D-07 (sequence), D-14 (state transitions/blockers), D-15 (rollups/nesting),
> D-16 (cross-project deps/DAG guards/iteration rename).

## 1. States

Five fixed states for v1 (custom statuses/workflows are roadmap — D-09):

`backlog` → `todo` → `in_progress` → `review` → `done`

Priority enum (separate from state): `urgent | high | medium | low | none` (default
`medium`).

## 2. State transition matrix (D-14)

**Free transitions** — any state may transition to any state, including backward and
skips. The daemon does **not** enforce a forward-only flow (a personal/cross-project
tracker should not be artificially linear).

```
            → backlog  todo  in_progress  review  done
backlog       ✓        ✓     ✓[B]         ✓[B]    ✓[B]
todo          ✓        ✓     ✓[B]         ✓[B]    ✓[B]
in_progress   ✓        ✓     ✓            ✓[B]    ✓[B]
review        ✓        ✓     ✓            ✓       ✓[B]
done          ✓*[1]    ✓     ✓[2]         ✓       ✓
```

- `[B]` = blocker check applies on **entering** {in_progress, review, done}: all issues
  in `issue_dependencies` where this issue is the `blocked_issue_id` must be
  `state='done'`, else `E_BLOCKER_PENDING` carrying the blocking issue ids.
- `[1]` `done → backlog` is **forbidden by default** (`E_STATE_TRANSITION_INVALID`),
  configurable via `[policy] forbid_done_to_backlog` (default true) — force reopen via
  `in_progress`. `done → in_progress` (reopen, `[2]`) is always allowed.
- **Backward transitions** (e.g. `review → todo`, `done → in_progress`) are **free of
  blocker checks** (reopening isn't advancing).
- **done is NOT terminal** — reopenable; recorded as an `update_state` audit event.
- Entering `todo` or `backlog` is always free (you can triage/plan a blocked issue
  without it being actionable) — this corrects the original sketch's over-strict rule.

Every transition writes an `activities` row (`event_type='update_state'`,
`field_changed='state'`, `old_value`, `new_value`) into the HMAC chain (D-04).

### `issue.update_state` algorithm

1. Validate `issue_id` exists + not soft-deleted (`E_NOT_FOUND`).
2. Validate `state` is in the enum (`E_VALIDATION`).
3. Load current `state`, `project_id`, `version`.
4. Optimistic check: if `expected_version` provided and `!= current` → `E_CONFLICT`
   (D-28).
5. If target ∈ {in_progress, review, done}:
   - Run the blocker check (Section 4); on violation → `E_BLOCKER_PENDING`.
6. If `from=done, to=backlog` and `forbid_done_to_backlog` → `E_STATE_TRANSITION_INVALID`.
7. (Writer txn) update `issues` (state, version, updated_at); insert `activities` row +
   HMAC; apply rollups (Section 3); emit notifications.
8. Return `{issue_id, state, version}`.

## 3. Parent-child rollups (D-15)

Configurable per-project:
- `auto_complete_parent` ∈ {review, done, off}, default **review**.
- `auto_reopen_parent` ∈ {0,1}, default **1**.
- `max_nesting_depth`, default **10** (global config; enforced on create/move-parent).

### Upward (child → done)

When a child transitions to `done`:
1. Find the parent (`parent_id`).
2. If parent is null → no rollup.
3. If parent state already `done` → leave it.
4. Else check **all sibling children** of the parent (`issues.parent_id = parent_id`,
   `deleted_at IS NULL`): if **all** are `done` → set parent state to
   `auto_complete_parent` target (if `off` → no auto change).
5. Record a parent `update_state` audit event (actor = the triggering actor;
   `field_changed='state'`).
6. Recurse upward (the parent becoming done may complete its grandparent) — capped at
   `max_nesting_depth`.

### Downward reopen (child leaves done)

When a child transitions **out of** `done`:
1. Find the parent.
2. If `auto_reopen_parent` and parent state ∈ {done, review} → set parent →
   `in_progress` (a done/review parent with a reopened child is inconsistent).
3. Recurse upward only if the parent itself was `done` and now `in_progress` (does not
   trigger further reopen above).
4. Record audit events.

### Downward start (parent → in_progress)

When a parent transitions to `in_progress`:
1. Find all **backlog** descendants (recursive via `parent_id`, capped at
   `max_nesting_depth`) and set each → `in_progress`.
2. Descendants already in {todo, in_progress, review, done} are **untouched**.
3. Record audit events per descendant (batched as one logical event with a list in
   `new_value`, or individual rows — implementation choice, but each must be in the chain).

### Same-project enforcement

A child's `project_id` must equal its parent's `project_id` (app-level validation on
create + reparent; `E_VALIDATION`). Cross-project **dependencies** are allowed (D-16);
cross-project **sub-tasks** are not.

### Cycle inheritance (D-15)

- On create, a child defaults to its parent's `iteration_id` (overridable by the caller).
- Changing a parent's iteration does **not** auto-propagate to existing children in v1
  (they can be moved independently). Propagation is roadmap.

### Nesting depth

- Enforce `max_nesting_depth` (default 10) on `issue.create` (when `parent_id` set) and
  `issue.reparent`. Compute current depth by walking `parent_id` up; if
  `depth + 1 > max_nesting_depth` → `E_VALIDATION`.
- Bounded recursion in rollups + cycle detection + UI.

## 4. Blocker check (D-14, D-16)

An issue's **blockers** are all rows in `issue_dependencies` where
`blocked_issue_id = this_issue`. Cross-project blockers are allowed (the FKs reference
the shared `issues` table).

```sql
-- Find non-done blockers of :issue_id (cross-project)
SELECT b.id, b.issue_key, b.state
FROM issue_dependencies d
JOIN issues b ON b.id = d.blocking_issue_id
WHERE d.blocked_issue_id = :issue_id
  AND b.deleted_at IS NULL
  AND b.state <> 'done';
```
If any row returns → `E_BLOCKER_PENDING` with
`{blocking_issue_ids:[...], blocking_keys:["ENG-103", ...]}` so the caller (UI/agent)
can resolve them and retry.

## 5. DAG cycle detection (D-16)

Before inserting `(blocking_issue_id=X, blocked_issue_id=Y)` (X blocks Y), verify Y
does not (transitively) block X — i.e. adding the edge would create a cycle. Cross-project
edges are validated across the shared `issues` table.

### Validation transaction (with depth cap)

```sql
WITH RECURSIVE check_cycle(node, depth) AS (
    -- Start with the target being blocked (Y): everything Y (transitively) blocks
    VALUES(:blocked_issue_id, 0)
    UNION ALL
    SELECT dep.blocked_issue_id, cc.depth + 1
    FROM issue_dependencies dep
    JOIN check_cycle cc ON dep.blocking_issue_id = cc.node
    WHERE cc.depth + 1 <= :depth_cap         -- :depth_cap = 1000
)
SELECT
  EXISTS(SELECT 1 FROM check_cycle WHERE node = :blocking_issue_id) AS would_cycle,
  (SELECT MAX(depth) FROM check_cycle) AS max_depth;
```

- If `would_cycle = 1` → abort, `E_CYCLE_DETECTED` with `{blocking_id, blocked_id}`.
- If `max_depth >= :depth_cap` (recursion hit the cap before resolving) → abort,
  `E_DEPENDENCY_DEPTH` with `{depth, cap}` (graph too deep to safely validate).
- Else commit the edge + an `add_dependency` audit event.

> Implementation note: `depth_cap` is also enforced as a guard against pathological
> graphs; the recursive CTE's `UNION ALL` + `WHERE depth <= cap` bounds it. Prefer
> `UNION ALL` (faster) since cycles are explicitly detected by the `EXISTS` check.

### Self-loop & duplicate prevention

- Schema `CHECK(blocking_issue_id <> blocked_issue_id)` prevents direct self-loops.
- PK `(blocking_issue_id, blocked_issue_id)` prevents duplicate edges.

## 6. Sequence & key allocation (D-07)

Inside the writer transaction (D-05):

```sql
SELECT COALESCE(MAX(sequence_number), 0) + 1 FROM issues WHERE project_id = :project_id;
```
- `issue_key = <project.identifier>-<sequence_number>` (e.g. `ENG-104`), stored UNIQUE
  globally.
- **No padding**. `issue_key` is display/lookup only.
- **Always sort by INTEGER `sequence_number`**, never by `issue_key` lexicographically
  (`ENG-9 > ENG-10` lexically).
- Deleted issues leave gaps; numbers **never reused** (audit trail + external refs).
- Defensive `UNIQUE(project_id, sequence_number)` catches any impossible-with-writer
  race.

## 7. Iterations (renamed from cycles, D-16)

- `iterations` table; `issues.iteration_id` (nullable, one per issue in v1).
- **Same-project validation**: an issue's iteration must belong to the issue's project
  (`iteration.project_id == issue.project_id`, app-level `E_VALIDATION`).
- **Status derived** (not stored): `active` if today ∈ [start_date, end_date];
  `upcoming` if today < start_date; `completed` if today > end_date.
- Iteration hard-delete sets `issues.iteration_id = NULL` (ON DELETE SET NULL) + emits a
  `delete_iteration` system event.
- Multiple iterations per issue = roadmap.

## 8. Dependency/iteration interactions with state

- A blocker in `done` satisfies the blocker check regardless of which project/iteration
  it belongs to (cross-project deps — D-16).
- An issue with no iteration can still be moved through states normally.
- Changing an issue's iteration (`change_iteration`) records a `change_iteration` audit
  event; it does **not** affect its state or blockers.
