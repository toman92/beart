# Schema

> Decisions: D-06 (IDs/timestamps), D-07 (sequence/key), D-08 (migrations), D-09 (issue
> fields), D-10 (comments/search), D-16 (rename cycles→iterations), D-28 (versioning),
> D-29 (deletion/audit).

This is the complete v1 SQLite schema. It ships as **migration 001** (D-08). All IDs are
UUID v7 (36-char TEXT, Go-generated). All timestamps are TEXT ISO-8601 UTC with
millisecond precision, Go-generated. `issue_key` is display/lookup only; sort by the
INTEGER `sequence_number`.

## Conventions

- **IDs**: `TEXT PRIMARY KEY CHECK(length(id) == 36)`; UUID v7 generated in Go
  (`crypto/rand` + unix-time ms). Never via SQLite.
- **Timestamps**: `TEXT NOT NULL` ISO-8601 UTC ms, e.g. `2026-06-20T19:21:54.123Z`.
  Lexicographic sort works. Go-generated. **No** SQLite `strftime` defaults (seconds-only).
- **Foreign keys**: `PRAGMA foreign_keys = ON` (D-22).
- **Soft delete**: `deleted_at TEXT` (nullable); queries filter `deleted_at IS NULL`.
- **Optimistic concurrency**: `version INTEGER NOT NULL DEFAULT 1` on mutable rows.

## DDL (migration 001)

```sql
-- 1. actors: users + agents (D-02, D-03). User seeded at init.
CREATE TABLE actors (
    id            TEXT    PRIMARY KEY CHECK(length(id) == 36),
    name          TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    kind          TEXT    NOT NULL CHECK(kind IN ('user', 'agent')),
    token_hash    TEXT    UNIQUE NOT NULL,                 -- SHA-256 of bt_<base64url> token
    capabilities  TEXT    NOT NULL DEFAULT '{}',           -- JSON method-prefix allow-list + destructive deny-set
    enabled       INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);

-- 2. projects: top-level namespace container
CREATE TABLE projects (
    id                    TEXT    PRIMARY KEY CHECK(length(id) == 36),
    name                  TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    identifier            TEXT    UNIQUE NOT NULL CHECK(length(identifier) BETWEEN 2 AND 5),
    description           TEXT    NOT NULL DEFAULT '',
    auto_complete_parent  TEXT    NOT NULL DEFAULT 'review'
                                  CHECK(auto_complete_parent IN ('review','done','off')),
    auto_reopen_parent    INTEGER NOT NULL DEFAULT 1 CHECK(auto_reopen_parent IN (0,1)),
    version               INTEGER NOT NULL DEFAULT 1,
    deleted_at            TEXT,
    deleted_by            TEXT,                             -- actor_id (nullable)
    created_at            TEXT    NOT NULL,
    updated_at            TEXT    NOT NULL
);

-- 3. iterations: time-bounded iterations bound to a project (renamed from cycles, D-16)
CREATE TABLE iterations (
    id          TEXT    PRIMARY KEY CHECK(length(id) == 36),
    project_id  TEXT    NOT NULL,
    name        TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    start_date  TEXT    NOT NULL CHECK(date(start_date) IS NOT NULL),
    end_date    TEXT    NOT NULL CHECK(date(end_date) IS NOT NULL),
    version     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    FOREIGN KEY(project_id) REFERENCES projects(id) ON DELETE RESTRICT,
    CHECK(date(start_date) <= date(end_date))
);
-- Status (active/upcoming/completed) is DERIVED from start/end vs today, not stored.

-- 4. labels
CREATE TABLE labels (
    id          TEXT    PRIMARY KEY CHECK(length(id) == 36),
    project_id  TEXT    NOT NULL,
    name        TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    name_key    TEXT    NOT NULL CHECK(length(trim(name_key)) > 0),  -- lower(trim(name)); migration 002
    color       TEXT    NOT NULL DEFAULT '',                -- hex e.g. '#ff5733' (validated app-level)
    version     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    FOREIGN KEY(project_id) REFERENCES projects(id) ON DELETE RESTRICT,
    UNIQUE(project_id, name)  -- exact display name (legacy); case-insensitive via name_key index
);
CREATE UNIQUE INDEX idx_labels_project_name_key ON labels(project_id, name_key);

-- 5. issues: central work entity, hierarchical nesting + soft delete
CREATE TABLE issues (
    id              TEXT    PRIMARY KEY CHECK(length(id) == 36),
    project_id      TEXT    NOT NULL,
    iteration_id    TEXT,                                   -- nullable; one iteration per issue in v1 (D-16)
    parent_id       TEXT,                                   -- nullable; sub-task link
    sequence_number INTEGER NOT NULL,                       -- per-project, gap-tolerant, no reuse (D-07)
    issue_key       TEXT    UNIQUE NOT NULL,                -- e.g. 'ENG-104'; display/lookup only
    title           TEXT    NOT NULL CHECK(length(trim(title)) > 0 AND length(title) <= 512),
    description     TEXT    NOT NULL DEFAULT '',            -- markdown (D-09)
    state           TEXT    NOT NULL DEFAULT 'backlog'
                            CHECK(state IN ('backlog','todo','in_progress','review','done')),
    priority        TEXT    NOT NULL DEFAULT 'medium'
                            CHECK(priority IN ('urgent','high','medium','low','none')),
    assignee_id     TEXT,                                   -- single assignee (D-09); nullable
    due_date        TEXT,                                   -- ISO-8601 DATE only (D-09); nullable
    version         INTEGER NOT NULL DEFAULT 1,            -- optimistic concurrency (D-28)
    deleted_at      TEXT,
    deleted_by      TEXT,                                   -- actor_id (nullable)
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL,
    FOREIGN KEY(project_id)   REFERENCES projects(id)  ON DELETE RESTRICT,  -- projects soft-delete (D-29)
    FOREIGN KEY(iteration_id) REFERENCES iterations(id) ON DELETE SET NULL,
    FOREIGN KEY(parent_id)    REFERENCES issues(id)     ON DELETE CASCADE,  -- see D-29 note below
    FOREIGN KEY(assignee_id)  REFERENCES actors(id)    ON DELETE SET NULL,
    CHECK(id <> parent_id),
    UNIQUE(project_id, sequence_number)                   -- defensive safety net (D-07)
);

-- 6. issue_dependencies: adjacency list defining the DAG (cross-project allowed, D-16)
CREATE TABLE issue_dependencies (
    blocking_issue_id TEXT    NOT NULL,                    -- X blocks Y
    blocked_issue_id  TEXT    NOT NULL,                     -- Y is blocked by X
    created_at        TEXT    NOT NULL,
    PRIMARY KEY (blocking_issue_id, blocked_issue_id),
    FOREIGN KEY(blocking_issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(blocked_issue_id)  REFERENCES issues(id) ON DELETE CASCADE,
    CHECK(blocking_issue_id <> blocked_issue_id)
);

-- 7. issue_labels: junction (labels hard-delete OK, D-29)
CREATE TABLE issue_labels (
    issue_id  TEXT    NOT NULL,
    label_id  TEXT    NOT NULL,
    PRIMARY KEY (issue_id, label_id),
    FOREIGN KEY(issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(label_id) REFERENCES labels(id) ON DELETE CASCADE
);

-- 8. issue_comments: flat markdown comments (D-10)
CREATE TABLE issue_comments (
    id          TEXT    PRIMARY KEY CHECK(length(id) == 36),
    issue_id    TEXT    NOT NULL,
    author_id   TEXT    NOT NULL,
    body        TEXT    NOT NULL CHECK(length(body) <= 65536),  -- 64 KiB (D-13)
    version     INTEGER NOT NULL DEFAULT 1,                       -- optimistic concurrency
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    FOREIGN KEY(issue_id)  REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(author_id) REFERENCES actors(id)  ON DELETE RESTRICT
);

-- 9. activities: UNIFIED global HMAC audit chain (D-04, D-29). issue_id NULLABLE for system events.
CREATE TABLE activities (
    id            TEXT    PRIMARY KEY CHECK(length(id) == 36),
    issue_id      TEXT,                                     -- NULLABLE: system events have no issue (D-29)
    actor_id      TEXT    NOT NULL,
    scope         TEXT    NOT NULL CHECK(scope IN ('issue','system')),
    event_type    TEXT    NOT NULL,                         -- free TEXT, app-validated vocabulary (D-09 fix)
    field_changed TEXT    NOT NULL DEFAULT '',
    old_value     TEXT,
    new_value     TEXT,
    created_at    TEXT    NOT NULL,
    prev_hash     TEXT,                                     -- NULL only for genesis row
    current_hash  TEXT    NOT NULL,                         -- HMAC-SHA256(key, prev_hash || canonical_json(fields))
    FOREIGN KEY(issue_id) REFERENCES issues(id) ON DELETE CASCADE,  -- see D-29 note
    FOREIGN KEY(actor_id) REFERENCES actors(id)  ON DELETE RESTRICT
);

-- 10. idempotency: per-actor idempotency keys with TTL (D-28)
CREATE TABLE idempotency (
    id              TEXT    PRIMARY KEY CHECK(length(id) == 36),
    actor_id        TEXT    NOT NULL,
    idempotency_key TEXT    NOT NULL,                        -- client-generated UUID
    method          TEXT    NOT NULL,
    response         BLOB    NOT NULL,                       -- cached JSON-RPC response
    created_at      TEXT    NOT NULL,
    expires_at      TEXT    NOT NULL,
    UNIQUE(actor_id, idempotency_key),
    FOREIGN KEY(actor_id) REFERENCES actors(id) ON DELETE CASCADE
);

-- 11. schema_migrations: migration log (NOT part of the HMAC chain, D-08)
CREATE TABLE schema_migrations (
    version     INTEGER PRIMARY KEY,                        -- PRAGMA user_version mirrors max(version)
    applied_at  TEXT    NOT NULL,
    checksum    TEXT    NOT NULL                             -- sha256 of the migration source
);

-- 12. chain_meta: single row holding the global chain head (D-04)
CREATE TABLE chain_meta (
    id               INTEGER PRIMARY KEY CHECK(id = 1),      -- enforced singleton
    install_id       TEXT    NOT NULL,                       -- random UUID at first-run
    last_hash        TEXT    NOT NULL,                       -- current_hash of the latest activity
    last_activity_id TEXT    NOT NULL,                       -- id of the latest activity
    created_at       TEXT    NOT NULL
);
INSERT INTO chain_meta (id, install_id, last_hash, last_activity_id, created_at)
VALUES (1, '', '', '', '');                                   -- seeded empty at init, filled after genesis
```

## FTS5 full-text search (D-10)

```sql
-- issues_fts: external-content FTS5 over issues (title, description, issue_key)
CREATE VIRTUAL TABLE issues_fts USING fts5(
    issue_key UNINDEXED,
    title,
    description,
    content='issues',
    content_rowid='rowid',
    tokenize='porter unicode61'                              -- porter stemming + unicode
);

-- Sync triggers (kept in sync with issues; the writer goroutine runs these in its txn)
CREATE TRIGGER issues_fts_ai AFTER INSERT ON issues BEGIN
    INSERT INTO issues_fts(rowid, issue_key, title, description)
    VALUES (new.rowid, new.issue_key, new.title, new.description);
END;
CREATE TRIGGER issues_fts_ad AFTER DELETE ON issues BEGIN
    INSERT INTO issues_fts(issues_fts, rowid, issue_key, title, description)
    VALUES ('delete', old.rowid, old.issue_key, old.title, old.description);
END;
CREATE TRIGGER issues_fts_au AFTER UPDATE ON issues BEGIN
    INSERT INTO issues_fts(issues_fts, rowid, issue_key, title, description)
    VALUES ('delete', old.rowid, old.issue_key, old.title, old.description);
    INSERT INTO issues_fts(rowid, issue_key, title, description)
    VALUES (new.rowid, new.issue_key, new.title, new.description);
END;
```

> **Verify** at build time that `modernc.org/sqlite` is compiled with FTS5 enabled (open
> risk). FTS5 over comments is a future enhancement.

## Indexes

```sql
-- issues
CREATE INDEX idx_issues_proj_seq     ON issues(project_id, sequence_number);  -- sequence allocation (D-07)
CREATE INDEX idx_issues_updated_seq   ON issues(updated_at, sequence_number);  -- default list sort (D-12)
CREATE INDEX idx_issues_assignee      ON issues(assignee_id);
CREATE INDEX idx_issues_iteration     ON issues(iteration_id);
CREATE INDEX idx_issues_parent        ON issues(parent_id);
CREATE INDEX idx_issues_state         ON issues(project_id, state);           -- board/filter views
CREATE INDEX idx_issues_deleted       ON issues(deleted_at);                   -- soft-delete filter

-- issue_labels
CREATE INDEX idx_issue_labels_label    ON issue_labels(label_id);              -- list issues by label

-- activities (global chain; walk by chain order via PK, but index for issue-history lookups)
CREATE INDEX idx_activities_issue_time ON activities(issue_id, created_at);    -- per-issue history
CREATE INDEX idx_activities_chain       ON activities(created_at, id);          -- list_activities pagination (D-12)

-- idempotency
CREATE INDEX idx_idempotency_expires   ON idempotency(expires_at);             -- TTL cleanup scan

-- iterations
CREATE INDEX idx_iterations_project    ON iterations(project_id, start_date);
```

## Note on `issues.parent_id ON DELETE CASCADE` and `activities.issue_id ON DELETE CASCADE`

With soft-delete (D-29), issues are **not** hard-deleted in v1, so these CASCADE FKs do
not fire in normal operation. They remain as a safety net for the future physical-purge
admin op (roadmap), at which point purge must recompute/relate the chain carefully (see
`audit-and-deletion.md`). Parent soft-delete **re-parents** children in the app layer
(D-29) before marking the parent `deleted_at`; the CASCADE is only a last-resort
integrity backstop.

## Migration application (D-08)

- Migrations live in `internal/core/migrations/NNN_*.sql`, embedded via `go:embed`, applied
  in numeric order.
- On daemon startup, **before** the listener accepts connections: read
  `PRAGMA user_version`, apply each pending migration in its own transaction, bump
  `user_version`, insert a `schema_migrations` row (version, applied_at, checksum).
- Hold an exclusive lock during migration so no reader sees a half-migrated schema.
- On failure: abort startup, log clearly, instruct to restore from backup
  (forward-only — no down-migrations).
- Migrations are **not** part of the HMAC chain (structural, not issue data).

## Versioned event-type vocabulary (D-09 fix)

`activities.event_type` is free `TEXT`, validated in the app against a versioned
vocabulary (a Go constant set) so adding event types never requires a migration. v1
vocabulary (non-exhaustive, extend freely):

`create`, `update_state`, `update_field` (generic field change; `field_changed` names
it), `change_iteration`, `add_dependency`, `remove_dependency`, `add_label`,
`remove_label`, `assign`, `set_priority`, `set_due`, `add_comment`, `update_comment`,
`delete_comment`, `delete_issue` (soft), `restore_issue`, `reparent`,
`create_project`, `delete_project` (soft), `create_iteration`, `delete_iteration`,
`create_label`, `delete_label`, `agent_token_issued`, `agent_revoked`,
`agent_token_rotated`, `human_token_rotated`, `chain_genesis`.

## Derived fields (not stored)

- **Iteration status**: `active` (today within [start, end]), `upcoming` (today <
  start), `completed` (today > end). Computed at read time.
- **Issue has_children / child_count**: computed from `issues.parent_id`.
- **Issue blocking / blocked_by**: computed from `issue_dependencies`.
- **Issue is_blocked**: exists a row in `issue_dependencies` where this issue is
  `blocked_issue_id` and the blocking issue `state != 'done'`.
