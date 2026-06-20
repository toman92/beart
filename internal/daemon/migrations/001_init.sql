-- Migration 001: Initial schema
-- Decisions: D-06 (UUID v7 IDs), D-07 (sequence), D-09 (issue fields),
-- D-10 (comments/search), D-16 (iterations rename), D-28 (versioning), D-29 (deletion/audit)

CREATE TABLE actors (
    id            TEXT    PRIMARY KEY CHECK(length(id) == 36),
    name          TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    kind          TEXT    NOT NULL CHECK(kind IN ('user', 'agent')),
    token_hash    TEXT    UNIQUE NOT NULL,
    capabilities  TEXT    NOT NULL DEFAULT '{}',
    enabled       INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);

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
    deleted_by            TEXT,
    created_at            TEXT    NOT NULL,
    updated_at            TEXT    NOT NULL
);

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

CREATE TABLE labels (
    id          TEXT    PRIMARY KEY CHECK(length(id) == 36),
    project_id  TEXT    NOT NULL,
    name        TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    color       TEXT    NOT NULL DEFAULT '',
    version     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    FOREIGN KEY(project_id) REFERENCES projects(id) ON DELETE RESTRICT,
    UNIQUE(project_id, name)
);

CREATE TABLE issues (
    id              TEXT    PRIMARY KEY CHECK(length(id) == 36),
    project_id      TEXT    NOT NULL,
    iteration_id    TEXT,
    parent_id       TEXT,
    sequence_number INTEGER NOT NULL,
    issue_key       TEXT    UNIQUE NOT NULL,
    title           TEXT    NOT NULL CHECK(length(trim(title)) > 0 AND length(title) <= 512),
    description     TEXT    NOT NULL DEFAULT '',
    state           TEXT    NOT NULL DEFAULT 'backlog'
                            CHECK(state IN ('backlog','todo','in_progress','review','done')),
    priority        TEXT    NOT NULL DEFAULT 'medium'
                            CHECK(priority IN ('urgent','high','medium','low','none')),
    assignee_id     TEXT,
    due_date        TEXT,
    version         INTEGER NOT NULL DEFAULT 1,
    deleted_at      TEXT,
    deleted_by      TEXT,
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL,
    FOREIGN KEY(project_id)   REFERENCES projects(id)   ON DELETE RESTRICT,
    FOREIGN KEY(iteration_id) REFERENCES iterations(id) ON DELETE SET NULL,
    FOREIGN KEY(parent_id)    REFERENCES issues(id)     ON DELETE CASCADE,
    FOREIGN KEY(assignee_id)  REFERENCES actors(id)     ON DELETE SET NULL,
    CHECK(id <> parent_id),
    UNIQUE(project_id, sequence_number)
);

CREATE TABLE issue_dependencies (
    blocking_issue_id TEXT    NOT NULL,
    blocked_issue_id  TEXT    NOT NULL,
    created_at        TEXT    NOT NULL,
    PRIMARY KEY (blocking_issue_id, blocked_issue_id),
    FOREIGN KEY(blocking_issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(blocked_issue_id)  REFERENCES issues(id) ON DELETE CASCADE,
    CHECK(blocking_issue_id <> blocked_issue_id)
);

CREATE TABLE issue_labels (
    issue_id  TEXT    NOT NULL,
    label_id  TEXT    NOT NULL,
    PRIMARY KEY (issue_id, label_id),
    FOREIGN KEY(issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(label_id) REFERENCES labels(id) ON DELETE CASCADE
);

CREATE TABLE issue_comments (
    id          TEXT    PRIMARY KEY CHECK(length(id) == 36),
    issue_id    TEXT    NOT NULL,
    author_id   TEXT    NOT NULL,
    body        TEXT    NOT NULL CHECK(length(body) <= 65536),
    version     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    FOREIGN KEY(issue_id)  REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(author_id) REFERENCES actors(id) ON DELETE RESTRICT
);

CREATE TABLE activities (
    id            TEXT    PRIMARY KEY CHECK(length(id) == 36),
    issue_id      TEXT,
    actor_id      TEXT    NOT NULL,
    scope         TEXT    NOT NULL CHECK(scope IN ('issue','system')),
    event_type    TEXT    NOT NULL,
    field_changed TEXT    NOT NULL DEFAULT '',
    old_value     TEXT,
    new_value     TEXT,
    created_at    TEXT    NOT NULL,
    prev_hash     TEXT,
    current_hash  TEXT    NOT NULL,
    FOREIGN KEY(issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(actor_id) REFERENCES actors(id) ON DELETE RESTRICT
);

CREATE TABLE idempotency (
    id              TEXT    PRIMARY KEY CHECK(length(id) == 36),
    actor_id        TEXT    NOT NULL,
    idempotency_key TEXT    NOT NULL,
    method          TEXT    NOT NULL,
    response        BLOB    NOT NULL,
    created_at      TEXT    NOT NULL,
    expires_at      TEXT    NOT NULL,
    UNIQUE(actor_id, idempotency_key),
    FOREIGN KEY(actor_id) REFERENCES actors(id) ON DELETE CASCADE
);

CREATE TABLE schema_migrations (
    version     INTEGER PRIMARY KEY,
    applied_at  TEXT    NOT NULL,
    checksum    TEXT    NOT NULL
);

CREATE TABLE chain_meta (
    id               INTEGER PRIMARY KEY CHECK(id = 1),
    install_id       TEXT    NOT NULL,
    last_hash        TEXT    NOT NULL,
    last_activity_id TEXT    NOT NULL,
    created_at       TEXT    NOT NULL
);

CREATE VIRTUAL TABLE issues_fts USING fts5(
    issue_key UNINDEXED,
    title,
    description,
    content='issues',
    content_rowid='rowid',
    tokenize='porter unicode61'
);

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

CREATE INDEX idx_issues_proj_seq   ON issues(project_id, sequence_number);
CREATE INDEX idx_issues_updated_seq ON issues(updated_at, sequence_number);
CREATE INDEX idx_issues_assignee    ON issues(assignee_id);
CREATE INDEX idx_issues_iteration   ON issues(iteration_id);
CREATE INDEX idx_issues_parent      ON issues(parent_id);
CREATE INDEX idx_issues_state       ON issues(project_id, state);
CREATE INDEX idx_issues_deleted     ON issues(deleted_at);
CREATE INDEX idx_issue_labels_label ON issue_labels(label_id);
CREATE INDEX idx_activities_issue   ON activities(issue_id, created_at);
CREATE INDEX idx_activities_chain    ON activities(created_at, id);
CREATE INDEX idx_idempotency_expires ON idempotency(expires_at);
CREATE INDEX idx_iterations_project  ON iterations(project_id, start_date);
