package daemon

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/proto"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "beart-daemon-test-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", dir)
	_ = os.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	_ = os.Setenv("XDG_DATA_HOME", filepath.Join(dir, ".local", "share"))
	runtimeDir := filepath.Join(dir, "run")
	_ = os.MkdirAll(runtimeDir, 0o700)
	_ = os.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Daemon.MaxConnections != 64 {
		t.Errorf("expected max_connections=64, got %d", cfg.Daemon.MaxConnections)
	}
	if cfg.Daemon.IdleTimeout.Duration != 5*time.Minute {
		t.Errorf("expected idle_timeout=5m, got %v", cfg.Daemon.IdleTimeout.Duration)
	}
	if cfg.Daemon.RequestTimeout.Duration != 30*time.Second {
		t.Errorf("expected request_timeout=30s, got %v", cfg.Daemon.RequestTimeout.Duration)
	}
	if cfg.Limits.FrameMax.Bytes != 4*1024*1024 {
		t.Errorf("expected frame_max=4MiB, got %d", cfg.Limits.FrameMax.Bytes)
	}
	if cfg.Limits.BodyMax.Bytes != 64*1024 {
		t.Errorf("expected body_max=64KiB, got %d", cfg.Limits.BodyMax.Bytes)
	}
	if cfg.Limits.TitleMax != 512 {
		t.Errorf("expected title_max=512, got %d", cfg.Limits.TitleMax)
	}
	if cfg.Limits.MaxNestingDepth != 10 {
		t.Errorf("expected max_nesting_depth=10, got %d", cfg.Limits.MaxNestingDepth)
	}
	if cfg.Backup.Enabled != true {
		t.Errorf("expected backup.enabled=true")
	}
	if cfg.Backup.Schedule != "0 3 * * 0" {
		t.Errorf("expected backup.schedule=0 3 * * 0, got %s", cfg.Backup.Schedule)
	}
	if cfg.Backup.Keep != 8 {
		t.Errorf("expected backup.keep=8, got %d", cfg.Backup.Keep)
	}
	if cfg.Offsite.Enabled {
		t.Errorf("expected offsite.enabled=false by default")
	}
	if cfg.Offsite.Backend != "restic" {
		t.Errorf("expected offsite.backend=restic, got %s", cfg.Offsite.Backend)
	}
	if cfg.Offsite.IncludeConfigEffective() != true {
		t.Errorf("expected offsite.include_config default true (D-CN-09)")
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("expected logging.level=info, got %s", cfg.Logging.Level)
	}
	if cfg.Logging.Format != "json" {
		t.Errorf("expected logging.format=json, got %s", cfg.Logging.Format)
	}
	if cfg.Policy.DefaultAutoCompleteParent != "review" {
		t.Errorf("expected default_auto_complete_parent=review")
	}
	if !cfg.Policy.DefaultAutoReopenParent {
		t.Errorf("expected default_auto_reopen_parent=true")
	}
	if !cfg.Policy.ForbidDoneToBacklog {
		t.Errorf("expected forbid_done_to_backlog=true")
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")

	content := `
[daemon]
max_connections = 32
idle_timeout = "10m"

[logging]
level = "debug"
format = "logfmt"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.Daemon.MaxConnections != 32 {
		t.Errorf("expected max_connections=32, got %d", cfg.Daemon.MaxConnections)
	}
	if cfg.Daemon.IdleTimeout.Duration != 10*time.Minute {
		t.Errorf("expected idle_timeout=10m, got %v", cfg.Daemon.IdleTimeout.Duration)
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("expected logging.level=debug, got %s", cfg.Logging.Level)
	}
	if cfg.Logging.Format != "logfmt" {
		t.Errorf("expected logging.format=logfmt, got %s", cfg.Logging.Format)
	}
	if cfg.Daemon.RequestTimeout.Duration != 30*time.Second {
		t.Errorf("expected default request_timeout=30s, got %v", cfg.Daemon.RequestTimeout.Duration)
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	cfg, err := LoadConfig("/nonexistent/path/config.toml")
	if err != nil {
		t.Fatalf("expected nil error for missing config, got %v", err)
	}
	if cfg == nil {
		t.Fatal("expected default config, got nil")
	}
}

func TestValidateConfigErrors(t *testing.T) {
	tests := []struct {
		name   string
		config string
		errMsg string
	}{
		{
			name:   "invalid max_connections",
			config: `[daemon]` + "\n" + `max_connections = 0`,
			errMsg: "daemon.max_connections",
		},
		{
			name:   "max_connections too high",
			config: `[daemon]` + "\n" + `max_connections = 9999`,
			errMsg: "daemon.max_connections",
		},
		{
			name:   "invalid logging level",
			config: `[logging]` + "\n" + `level = "trace"`,
			errMsg: "logging.level",
		},
		{
			name:   "invalid logging format",
			config: `[logging]` + "\n" + `format = "xml"`,
			errMsg: "logging.format",
		},
		{
			name:   "invalid auto_complete_parent",
			config: `[policy]` + "\n" + `default_auto_complete_parent = "auto"`,
			errMsg: "policy.default_auto_complete_parent",
		},
		{
			name:   "invalid backup keep",
			config: `[backup]` + "\n" + `keep = 0`,
			errMsg: "backup.keep",
		},
		{
			name:   "backup keep too high",
			config: `[backup]` + "\n" + `keep = 9999`,
			errMsg: "backup.keep",
		},
		{
			name:   "offsite restic missing repository",
			config: `[offsite]` + "\n" + `enabled = true` + "\n" + `backend = "restic"` + "\n" + `password_file = "/tmp/pw"`,
			errMsg: "offsite.repository",
		},
		{
			name:   "offsite rclone without assume_encrypted",
			config: `[offsite]` + "\n" + `enabled = true` + "\n" + `backend = "rclone"` + "\n" + `remote_path = "crypt:bucket/beart"`,
			errMsg: "offsite.assume_encrypted",
		},
		{
			name:   "invalid nesting depth",
			config: `[limits]` + "\n" + `max_nesting_depth = 0`,
			errMsg: "limits.max_nesting_depth",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "config.toml")

			if err := os.WriteFile(cfgPath, []byte(tt.config), 0600); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := LoadConfig(cfgPath)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.errMsg) {
				t.Errorf("expected error containing %q, got %q", tt.errMsg, err.Error())
			}
		})
	}
}

func TestParseDuration(t *testing.T) {
	tests := []string{"5m", "30s", "1h", "1h30m", "300ms"}
	for _, s := range tests {
		t.Run(s, func(t *testing.T) {
			var d Duration
			if err := d.UnmarshalText([]byte(s)); err != nil {
				t.Fatalf("unmarshal %q: %v", s, err)
			}
			if d.Duration <= 0 {
				t.Errorf("expected positive duration for %q", s)
			}
		})
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"4MiB", 4 * 1024 * 1024},
		{"64KiB", 64 * 1024},
		{"1GiB", 1024 * 1024 * 1024},
		{"1000", 1000},
		{"1MB", 1000 * 1000},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			var s Size
			if err := s.UnmarshalText([]byte(tt.input)); err != nil {
				t.Fatalf("unmarshal %q: %v", tt.input, err)
			}
			if s.Bytes != tt.want {
				t.Errorf("expected %d, got %d", tt.want, s.Bytes)
			}
		})
	}
}

func TestParseSizeInvalid(t *testing.T) {
	tests := []string{"", "abc", "10XY"}
	for _, s := range tests {
		t.Run(s, func(t *testing.T) {
			var size Size
			if err := size.UnmarshalText([]byte(s)); err == nil {
				t.Errorf("expected error for %q", s)
			}
		})
	}
}

func TestTokenHash(t *testing.T) {
	token := "bt_test123"
	hash1 := TokenHash(token)
	hash2 := TokenHash(token)
	if hash1 != hash2 {
		t.Errorf("token hash not deterministic")
	}
	if len(hash1) != 64 {
		t.Errorf("expected 64 hex chars, got %d", len(hash1))
	}
}

func TestGenerateSecrets(t *testing.T) {
	s1, err := GenerateSecrets()
	if err != nil {
		t.Fatalf("GenerateSecrets: %v", err)
	}
	s2, err := GenerateSecrets()
	if err != nil {
		t.Fatalf("GenerateSecrets: %v", err)
	}

	if s1.InstallID == s2.InstallID {
		t.Errorf("expected unique install IDs")
	}
	if s1.UserToken == s2.UserToken {
		t.Errorf("expected unique user tokens")
	}
	if !strings.HasPrefix(s1.UserToken, "bt_") {
		t.Errorf("expected user token to start with bt_, got %s", s1.UserToken)
	}
	if len(s1.HMACKey) != 32 {
		t.Errorf("expected HMAC key of 32 bytes, got %d", len(s1.HMACKey))
	}
}

func TestBuildConfigTOML(t *testing.T) {
	cfg := DefaultConfig()
	secrets, err := GenerateSecrets()
	if err != nil {
		t.Fatalf("GenerateSecrets: %v", err)
	}

	data, err := BuildConfigTOML(cfg, secrets)
	if err != nil {
		t.Fatalf("BuildConfigTOML: %v", err)
	}

	if !strings.Contains(string(data), "bt_") {
		t.Errorf("expected user_token in output")
	}
	if !strings.Contains(string(data), secrets.InstallID) {
		t.Errorf("expected install_id in output")
	}
}

func TestDefaultXDGPaths(t *testing.T) {
	cd, dd, rd := DefaultXDGPaths()
	if cd == "" {
		t.Error("expected non-empty config dir")
	}
	if dd == "" {
		t.Error("expected non-empty data dir")
	}
	if rd == "" {
		t.Error("expected non-empty runtime dir")
	}
	if !strings.Contains(cd, "local-tracker") {
		t.Errorf("expected config dir to contain local-tracker, got %s", cd)
	}
	if !strings.Contains(dd, "local-tracker") {
		t.Errorf("expected data dir to contain local-tracker, got %s", dd)
	}
	if !strings.Contains(rd, "local-tracker") {
		t.Errorf("expected runtime dir to contain local-tracker, got %s", rd)
	}
}

func TestResolvePaths(t *testing.T) {
	custom := "/custom/path/sock.sock"
	result := ResolveSocketPath(custom)
	if result != custom {
		t.Errorf("expected %s, got %s", custom, result)
	}

	customData := "/custom/data"
	resultData := ResolveDataDir(customData)
	if resultData != customData {
		t.Errorf("expected %s, got %s", customData, resultData)
	}
}

func TestEnsureDirs(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	runtimeDir := filepath.Join(dir, "run")

	if err := EnsureDirs(dataDir, runtimeDir); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dataDir, "backups")); os.IsNotExist(err) {
		t.Error("expected backups dir to exist")
	}
}

func TestNewLogger(t *testing.T) {
	logger, err := NewLogger("info", "json")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	if logger == nil {
		t.Fatal("expected non-nil logger")
	}

	logger2, err := NewLogger("debug", "logfmt")
	if err != nil {
		t.Fatalf("NewLogger(logfmt): %v", err)
	}
	if logger2 == nil {
		t.Fatal("expected non-nil logger")
	}
}

func TestRedact(t *testing.T) {
	redacted := redact("bt_abc123def456")
	if !strings.Contains(redacted, "bt_**REDACTED**") {
		t.Errorf("expected redacted token, got %s", redacted)
	}

	plain := redact("hello world")
	if plain != "hello world" {
		t.Errorf("expected unchanged, got %s", plain)
	}
}

func TestFirstRunInitDB(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "data")

	err := FirstRun(cfgPath, dataDir, false, false)
	if err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		t.Error("expected config file to exist")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "data.db")); os.IsNotExist(err) {
		t.Error("expected data.db to exist")
	}

	err = FirstRun(cfgPath, dataDir, false, false)
	if err == nil {
		t.Error("expected error on second run without force")
	}
	if !strings.Contains(err.Error(), "already initialized") {
		t.Errorf("expected 'already initialized' error, got %v", err)
	}
}

func TestFirstRunForce(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "data")

	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("first FirstRun: %v", err)
	}

	if err := FirstRun(cfgPath, dataDir, true, false); err != nil {
		t.Fatalf("second FirstRun with --force: %v", err)
	}
}

func TestDefaultConfigTOMLRoundTrip(t *testing.T) {
	cfg := DefaultConfig()
	secrets, err := GenerateSecrets()
	if err != nil {
		t.Fatalf("GenerateSecrets: %v", err)
	}

	tomlData, err := BuildConfigTOML(cfg, secrets)
	if err != nil {
		t.Fatalf("BuildConfigTOML: %v", err)
	}

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, tomlData, 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	loaded, loadedSecrets, err := LoadConfigWithSecrets(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfigWithSecrets: %v", err)
	}

	if loaded.Daemon.MaxConnections != cfg.Daemon.MaxConnections {
		t.Errorf("round-trip max_connections mismatch")
	}
	if loadedSecrets.InstallID != secrets.InstallID {
		t.Errorf("round-trip install_id mismatch")
	}
	if loadedSecrets.UserToken != secrets.UserToken {
		t.Errorf("round-trip user_token mismatch")
	}
}

func TestDaemonBackupRPC(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "data")
	socketPath := filepath.Join(dir, "core.sock")

	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	cfg, secrets, err := LoadConfigWithSecrets(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfigWithSecrets: %v", err)
	}
	cfg.Daemon.SocketPath = socketPath
	cfg.Daemon.DataDir = dataDir
	cfg.Backup.Enabled = false // avoid scheduled/startup backup racing the RPC under test
	tomlData, err := BuildConfigTOML(*cfg, secrets)
	if err != nil {
		t.Fatalf("BuildConfigTOML: %v", err)
	}
	if err := os.WriteFile(cfgPath, tomlData, 0600); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}

	d, err := NewDaemon(cfgPath)
	if err != nil {
		t.Fatalf("NewDaemon: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = d.Shutdown(ctx)
	}()

	errCh := make(chan error, 1)
	go func() { errCh <- d.Serve() }()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(socketPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for socket")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cl, err := client.NewClient(socketPath, secrets.UserToken)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var result proto.DaemonBackupResult
	if err := cl.Call(ctx, proto.MethodDaemonBackup, nil, &result); err != nil {
		t.Fatalf("daemon.backup: %v", err)
	}
	if result.Path == "" {
		t.Fatal("expected backup path in result")
	}
	if !result.Verified {
		t.Fatal("expected verified=true")
	}
	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("backup file missing at %s: %v", result.Path, err)
	}
	if !strings.Contains(result.Path, filepath.Join(dataDir, "backups")) {
		t.Errorf("backup path %q not under backups dir", result.Path)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve exited early: %v", err)
		}
	default:
	}
}

func TestBackupManager(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}

	if err := FirstRun(filepath.Join(dir, "config.toml"), dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	cdb, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer cdb.Close()

	bm := NewBackupManager(cdb.Writer, DefaultConfig().Backup, dataDir)

	if _, err := bm.RunBackup(context.Background()); err != nil {
		t.Fatalf("RunBackup: %v", err)
	}

	at, ok := bm.LastBackup()
	if !ok {
		t.Error("expected backup to succeed")
	}
	if at == "" {
		t.Error("expected non-empty backup timestamp")
	}

	backupDir := filepath.Join(dataDir, "backups")
	entries, _ := os.ReadDir(backupDir)
	if len(entries) == 0 {
		t.Error("expected at least one backup file")
	}
}

func TestTokenHashDeterministic(t *testing.T) {
	token := "bt_abcdef1234567890"
	h1 := TokenHash(token)
	h2 := TokenHash(token)
	if h1 != h2 {
		t.Errorf("TokenHash not deterministic")
	}
}

func TestSizeMarshalUnmarshal(t *testing.T) {
	var s Size
	if err := s.UnmarshalText([]byte("4MiB")); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if s.Bytes != 4*1024*1024 {
		t.Errorf("expected 4194304, got %d", s.Bytes)
	}
}

func TestDurationMarshalUnmarshal(t *testing.T) {
	var d Duration
	if err := d.UnmarshalText([]byte("5m")); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if d.Duration != 5*time.Minute {
		t.Errorf("expected 5m, got %v", d.Duration)
	}

	text, err := d.MarshalText()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(text) != "5m0s" {
		t.Errorf("expected 5m0s, got %s", string(text))
	}
}

func TestIsJournaldAvailable(t *testing.T) {
	_ = isJournaldAvailable()
}

func TestInitLogging(t *testing.T) {
	InitLogging("info", "json")
}

func TestLogRequest(t *testing.T) {
	LogRequest(LogContext{
		ActorID:   "test-actor",
		Method:    "test.method",
		Duration:  time.Second,
		ErrorCode: 0,
	})
}

func TestLogAuth(t *testing.T) {
	LogAuth("test-actor", true)
	LogAuth("test-actor", false)
}

func TestLogBackupResult(t *testing.T) {
	LogBackupResult(true, "/tmp/backup.db", 1024, "")
	LogBackupResult(false, "/tmp/backup.db", 0, "some error")
}

func TestLogChainStatus(t *testing.T) {
	LogChainStatus("ok", 0)
	LogChainStatus("broken", 2)
}

func TestRunInitMigrations(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	if err := runInitMigrations(db.Writer); err != nil {
		t.Fatalf("runInitMigrations: %v", err)
	}

	var version int
	if err := db.Writer.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("get version: %v", err)
	}
	if version != 3 {
		t.Errorf("expected version 3, got %d", version)
	}

	var count int
	if err := db.Writer.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 3 {
		t.Errorf("expected 3 migration records, got %d", count)
	}

	if err := runInitMigrations(db.Writer); err != nil {
		t.Fatalf("second runInitMigrations (idempotent): %v", err)
	}

	var count2 int
	if err := db.Writer.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count2); err != nil {
		t.Fatalf("count migrations after second run: %v", err)
	}
	if count2 != 3 {
		t.Errorf("expected still 3 migration records, got %d", count2)
	}
}

func TestActorTableAfterInit(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "data")

	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	var count int
	if err := db.Writer.QueryRow("SELECT COUNT(*) FROM actors").Scan(&count); err != nil {
		t.Fatalf("count actors: %v", err)
	}
	if count < 1 {
		t.Errorf("expected at least 1 actor (system+user), got %d", count)
	}

	var kind, enabled string
	err = db.Writer.QueryRow("SELECT kind, enabled FROM actors WHERE name = 'user'").Scan(&kind, &enabled)
	if err == sql.ErrNoRows {
		t.Fatal("expected user actor row")
	}
	if err != nil {
		t.Fatalf("query user actor: %v", err)
	}
	if enabled != "1" {
		t.Errorf("expected user actor enabled=1, got %s", enabled)
	}
}

func TestChainMetaAfterInit(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dataDir := filepath.Join(dir, "data")

	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	var installID, lastHash string
	err = db.Writer.QueryRow("SELECT install_id, last_hash FROM chain_meta WHERE id = 1").Scan(&installID, &lastHash)
	if err != nil {
		t.Fatalf("query chain_meta: %v", err)
	}
	if installID == "" {
		t.Error("expected non-empty install_id")
	}
	if lastHash == "" {
		t.Error("expected non-empty last_hash")
	}
}

func TestBackupPrune(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}

	if err := FirstRun(filepath.Join(dir, "config.toml"), dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	cdb, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer cdb.Close()

	cfg := DefaultConfig()
	cfg.Backup.Keep = 2
	bm := NewBackupManager(cdb.Writer, cfg.Backup, dataDir)

	for i := 0; i < 4; i++ {
		if _, err := bm.RunBackup(context.Background()); err != nil {
			t.Fatalf("backup %d: %v", i, err)
		}
	}

	backupDir := filepath.Join(dataDir, "backups")
	entries, _ := os.ReadDir(backupDir)

	if len(entries) > 2 {
		t.Errorf("expected at most 2 backups after prune (keep=2), got %d", len(entries))
	}
}
