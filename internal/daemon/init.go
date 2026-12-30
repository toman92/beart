package daemon

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/proto"
)

type FirstRunSecrets struct {
	InstallID string
	HMACKey   []byte
	UserToken string
}

func GenerateSecrets() (*FirstRunSecrets, error) {
	installID := uuid.New().String()

	hmacKey := make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		return nil, fmt.Errorf("generate HMAC key: %w", err)
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate user token: %w", err)
	}
	userToken := "bt_" + base64.RawURLEncoding.EncodeToString(tokenBytes)

	return &FirstRunSecrets{
		InstallID: installID,
		HMACKey:   hmacKey,
		UserToken: userToken,
	}, nil
}

func BuildConfigTOML(cfg Config, secrets *FirstRunSecrets) ([]byte, error) {
	cfg.Daemon.SocketPath = ResolveSocketPath(cfg.Daemon.SocketPath)
	cfg.Daemon.DataDir = ResolveDataDir(cfg.Daemon.DataDir)

	raw := map[string]any{
		"daemon": map[string]any{
			"socket_path":     cfg.Daemon.SocketPath,
			"data_dir":        cfg.Daemon.DataDir,
			"idle_timeout":    cfg.Daemon.IdleTimeout.String(),
			"max_connections": cfg.Daemon.MaxConnections,
			"request_timeout": cfg.Daemon.RequestTimeout.String(),
		},
		"limits": map[string]any{
			"frame_max":         formatSize(cfg.Limits.FrameMax.Bytes),
			"body_max":          formatSize(cfg.Limits.BodyMax.Bytes),
			"title_max":         cfg.Limits.TitleMax,
			"max_nesting_depth": cfg.Limits.MaxNestingDepth,
		},
		"rate_limit": map[string]any{
			"enabled":                  cfg.RateLimit.Enabled,
			"per_actor_writes_per_min": cfg.RateLimit.PerActorWritesPerMin,
		},
		"backup": map[string]any{
			"enabled":  cfg.Backup.Enabled,
			"schedule": cfg.Backup.Schedule,
			"keep":     cfg.Backup.Keep,
		},
		"logging": map[string]any{
			"level":  cfg.Logging.Level,
			"format": cfg.Logging.Format,
		},
		"policy": map[string]any{
			"default_auto_complete_parent": cfg.Policy.DefaultAutoCompleteParent,
			"default_auto_reopen_parent":   cfg.Policy.DefaultAutoReopenParent,
			"forbid_done_to_backlog":       cfg.Policy.ForbidDoneToBacklog,
		},
		"security": map[string]any{
			"install_id":            secrets.InstallID,
			"hmac_key":              hex.EncodeToString(secrets.HMACKey),
			"user_token":            secrets.UserToken,
			"hmac_key_file":         cfg.Security.HMACKeyFile,
			"fail_closed_on_tamper": cfg.Security.FailClosedOnTamper,
			"audit_verify_schedule": cfg.Security.AuditVerifySchedule,
		},
	}

	return toml.Marshal(raw)
}

func FirstRun(cfgPath, dataDir string, force bool, installSystemd bool) error {
	SetUmask()

	if !force {
		if _, err := os.Stat(cfgPath); err == nil {
			return fmt.Errorf("already initialized: %s exists (use --force to overwrite)", cfgPath)
		}
	}

	if dataDir == "" {
		dataDir = ResolveDataDir("")
	}

	secrets, err := GenerateSecrets()
	if err != nil {
		return fmt.Errorf("generate secrets: %w", err)
	}

	cd, _, rd := DefaultXDGPaths()
	cfgDir := filepath.Dir(cfgPath)
	if cfgDir == "." {
		cfgDir = cd
	}

	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	runtimeDir := rd
	if err := os.MkdirAll(runtimeDir, 0700); err != nil {
		return fmt.Errorf("create runtime dir: %w", err)
	}

	cfg := DefaultConfig()
	cfg.Daemon.SocketPath = ResolveSocketPath("")
	cfg.Daemon.DataDir = dataDir

	tomlData, err := BuildConfigTOML(cfg, secrets)
	if err != nil {
		return fmt.Errorf("build config: %w", err)
	}
	if err := os.WriteFile(cfgPath, tomlData, 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	if force {
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
	}
	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()

	if err := runInitMigrations(db.Writer); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	tx, err := db.Writer.Begin()
	if err != nil {
		return fmt.Errorf("begin txn: %w", err)
	}
	defer tx.Rollback()

	userID := core.NewUUIDv7()
	now := core.NowMS()
	tokenHash := sha256.Sum256([]byte(secrets.UserToken))
	tokenHashHex := hex.EncodeToString(tokenHash[:])
	capsJSON, _ := json.Marshal(proto.AllCapabilities())

	_, err = tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'user', ?, ?, 1, ?, ?)`,
		userID, "user", tokenHashHex, string(capsJSON), now, now,
	)
	if err != nil {
		return fmt.Errorf("seed user actor: %w", err)
	}

	if err := core.CreateGenesis(tx, secrets.HMACKey, secrets.InstallID); err != nil {
		return fmt.Errorf("create genesis: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit init: %w", err)
	}

	slog.Info("first_run_complete",
		"config", cfgPath,
		"data_dir", dataDir,
		"user_token", secrets.UserToken,
	)

	if installSystemd {
		if err := installSystemdUnit(); err != nil {
			slog.Warn("systemd_install_failed", "error", err.Error())
		}
	}

	return nil
}

func installSystemdUnit() error {
	unitDir := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user")
	if err := os.MkdirAll(unitDir, 0700); err != nil { // #nosec G703 -- path is chosen by the local operator or process config
		return fmt.Errorf("create systemd user dir: %w", err)
	}

	serviceContent := `[Unit]
Description=Beart local issue tracker daemon

[Service]
Type=simple
ExecStart=%h/.local/bin/beartd daemon
Restart=on-failure
RestartSec=5

NoNewPrivileges=true
RestrictAddressFamilies=AF_UNIX
PrivateTmp=true
ProtectSystem=strict
ProtectHome=false
ReadWritePaths=%h/.local/share/local-tracker
ReadWritePaths=%h/.config/local-tracker
RuntimeDirectory=local-tracker
RuntimeDirectoryMode=0700
CapabilityBoundingSet=
AmbientCapabilities=
RestrictNamespaces=true
MemoryDenyWriteExecute=true
LockPersonality=true
ProtectKernelTunables=true
ProtectControlGroups=true
ProtectKernelModules=true
ProtectClock=true
RestrictRealtime=true
RestrictSUIDSGID=true
SystemCallFilter=@system-service
SystemCallFilter=~@privileged @resources @mount

[Install]
WantedBy=default.target
`

	servicePath := filepath.Join(unitDir, "beart-daemon.service")
	if err := os.WriteFile(servicePath, []byte(serviceContent), 0600); err != nil { // #nosec G703 -- path is chosen by the local operator or process config
		return fmt.Errorf("write service file: %w", err)
	}

	return nil
}

func LoadConfigWithSecrets(cfgPath string) (*Config, *FirstRunSecrets, error) {
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return nil, nil, err
	}

	data, err := os.ReadFile(cfgPath) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return nil, nil, fmt.Errorf("read config for secrets: %w", err)
	}

	var raw struct {
		Security struct {
			InstallID string `toml:"install_id"`
			HMACKey   string `toml:"hmac_key"`
			UserToken string `toml:"user_token"`
		} `toml:"security"`
	}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("parse secrets from config: %w", err)
	}

	if raw.Security.InstallID == "" || raw.Security.HMACKey == "" || raw.Security.UserToken == "" {
		return nil, nil, fmt.Errorf("config missing required security fields (install_id, hmac_key, user_token)")
	}

	hmacKey, err := hex.DecodeString(raw.Security.HMACKey)
	if err != nil {
		return nil, nil, fmt.Errorf("decode hmac_key: %w", err)
	}

	return cfg, &FirstRunSecrets{
		InstallID: raw.Security.InstallID,
		HMACKey:   hmacKey,
		UserToken: raw.Security.UserToken,
	}, nil
}

func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

var initMigrationSQL = `-- Migration 001: Initial schema

CREATE TABLE IF NOT EXISTS actors (
    id            TEXT    PRIMARY KEY CHECK(length(id) == 36),
    name          TEXT    NOT NULL CHECK(length(trim(name)) > 0),
    kind          TEXT    NOT NULL CHECK(kind IN ('user', 'agent')),
    token_hash    TEXT    UNIQUE NOT NULL,
    capabilities  TEXT    NOT NULL DEFAULT '{}',
    enabled       INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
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

CREATE TABLE IF NOT EXISTS iterations (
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

CREATE TABLE IF NOT EXISTS labels (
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

CREATE TABLE IF NOT EXISTS issues (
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
    FOREIGN KEY(assignee_id)  REFERENCES actors(id)     ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS issue_dependencies (
    blocking_issue_id TEXT    NOT NULL,
    blocked_issue_id  TEXT    NOT NULL,
    created_at        TEXT    NOT NULL,
    PRIMARY KEY (blocking_issue_id, blocked_issue_id),
    FOREIGN KEY(blocking_issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(blocked_issue_id)  REFERENCES issues(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS issue_labels (
    issue_id  TEXT    NOT NULL,
    label_id  TEXT    NOT NULL,
    PRIMARY KEY (issue_id, label_id),
    FOREIGN KEY(issue_id) REFERENCES issues(id) ON DELETE CASCADE,
    FOREIGN KEY(label_id) REFERENCES labels(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS issue_comments (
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

CREATE TABLE IF NOT EXISTS activities (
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

CREATE TABLE IF NOT EXISTS idempotency (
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

CREATE TABLE IF NOT EXISTS schema_migrations (
    version     INTEGER PRIMARY KEY,
    applied_at  TEXT    NOT NULL,
    checksum    TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS chain_meta (
    id               INTEGER PRIMARY KEY CHECK(id = 1),
    install_id       TEXT    NOT NULL,
    last_hash        TEXT    NOT NULL,
    last_activity_id TEXT    NOT NULL,
    created_at       TEXT    NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_issues_proj_seq   ON issues(project_id, sequence_number);
CREATE INDEX IF NOT EXISTS idx_issues_updated_seq ON issues(updated_at, sequence_number);
CREATE INDEX IF NOT EXISTS idx_issues_assignee    ON issues(assignee_id);
CREATE INDEX IF NOT EXISTS idx_issues_iteration   ON issues(iteration_id);
CREATE INDEX IF NOT EXISTS idx_issues_parent      ON issues(parent_id);
CREATE INDEX IF NOT EXISTS idx_issues_state       ON issues(project_id, state);
CREATE INDEX IF NOT EXISTS idx_issues_deleted     ON issues(deleted_at);
CREATE INDEX IF NOT EXISTS idx_issue_labels_label ON issue_labels(label_id);
CREATE INDEX IF NOT EXISTS idx_activities_issue   ON activities(issue_id, created_at);
CREATE INDEX IF NOT EXISTS idx_activities_chain    ON activities(created_at, id);
CREATE INDEX IF NOT EXISTS idx_idempotency_expires ON idempotency(expires_at);
CREATE INDEX IF NOT EXISTS idx_iterations_project  ON iterations(project_id, start_date);

CREATE VIRTUAL TABLE IF NOT EXISTS issues_fts USING fts5(
    issue_key UNINDEXED,
    title,
    description,
    content='issues',
    content_rowid='rowid',
    tokenize='porter unicode61'
);`

type migrationEntry struct {
	Version int
	SQL     string
}

func loadMigrations() []migrationEntry {
	return []migrationEntry{
		{Version: 1, SQL: initMigrationSQL},
	}
}

func runInitMigrations(db *sql.DB) error {
	migrations := loadMigrations()

	var current int
	if err := db.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("get current version: %w", err)
	}

	for _, m := range migrations {
		if m.Version <= current {
			continue
		}
		checksum := sha256.Sum256([]byte(m.SQL))
		checksumHex := hex.EncodeToString(checksum[:])

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin txn for migration %d: %w", m.Version, err)
		}

		if _, err := tx.Exec(m.SQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", m.Version, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version %d: %w", m.Version, err)
		}

		now := core.NowMS()
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, applied_at, checksum) VALUES (?, ?, ?)`,
			m.Version, now, checksumHex,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert schema_migrations %d: %w", m.Version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.Version, err)
		}
	}
	return core.EnsureMigration002(db)
}
