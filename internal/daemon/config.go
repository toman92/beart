package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type DaemonConfig struct {
	SocketPath     string   `toml:"socket_path"`
	DataDir        string   `toml:"data_dir"`
	IdleTimeout    Duration `toml:"idle_timeout"`
	MaxConnections int      `toml:"max_connections"`
	RequestTimeout Duration `toml:"request_timeout"`
}

type LimitsConfig struct {
	FrameMax        Size `toml:"frame_max"`
	BodyMax         Size `toml:"body_max"`
	TitleMax        int  `toml:"title_max"`
	MaxNestingDepth int  `toml:"max_nesting_depth"`
}

type RateLimitConfig struct {
	Enabled              bool `toml:"enabled"`
	PerActorWritesPerMin int  `toml:"per_actor_writes_per_min"`
}

type BackupConfig struct {
	Enabled  bool   `toml:"enabled"`
	Schedule string `toml:"schedule"`
	Keep     int    `toml:"keep"`
}

// OffsiteConfig controls optional post-backup push to restic/rclone (BRT-36).
// Default disabled. Credentials are as sensitive as the HMAC key.
type OffsiteConfig struct {
	Enabled         bool     `toml:"enabled"`
	Backend         string   `toml:"backend"`          // restic | rclone
	Repository      string   `toml:"repository"`       // restic -r
	RemotePath      string   `toml:"remote_path"`      // rclone destination
	PasswordFile    string   `toml:"password_file"`    // restic --password-file
	PasswordEnv     string   `toml:"password_env"`     // env var name (default RESTIC_PASSWORD)
	Binary          string   `toml:"binary"`           // optional path override
	IncludeConfig   *bool    `toml:"include_config"`   // nil → true (D-CN-09)
	AssumeEncrypted bool     `toml:"assume_encrypted"` // required for rclone when include_config
	Timeout         Duration `toml:"timeout"`
	Tags            []string `toml:"tags"` // restic tags (beart always added)
}

type LoggingConfig struct {
	Level  string `toml:"level"`
	Format string `toml:"format"`
}

type PolicyConfig struct {
	DefaultAutoCompleteParent string `toml:"default_auto_complete_parent"`
	DefaultAutoReopenParent   bool   `toml:"default_auto_reopen_parent"`
	ForbidDoneToBacklog       bool   `toml:"forbid_done_to_backlog"`
}

type SecurityConfig struct {
	HMACKeyFile         string `toml:"hmac_key_file"`
	FailClosedOnTamper  bool   `toml:"fail_closed_on_tamper"`
	AuditVerifySchedule string `toml:"audit_verify_schedule"`
}

type Config struct {
	Daemon    DaemonConfig    `toml:"daemon"`
	Limits    LimitsConfig    `toml:"limits"`
	RateLimit RateLimitConfig `toml:"rate_limit"`
	Backup    BackupConfig    `toml:"backup"`
	Offsite   OffsiteConfig   `toml:"offsite"`
	Logging   LoggingConfig   `toml:"logging"`
	Policy    PolicyConfig    `toml:"policy"`
	Security  SecurityConfig  `toml:"security"`
}

type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalText(text []byte) error {
	var err error
	d.Duration, err = time.ParseDuration(string(text))
	return err
}

func (d Duration) MarshalText() ([]byte, error) {
	return []byte(d.Duration.String()), nil
}

type Size struct {
	Bytes int64
}

func (s *Size) UnmarshalText(text []byte) error {
	v, err := parseSize(string(text))
	if err != nil {
		return err
	}
	s.Bytes = v
	return nil
}

func (s Size) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("%d", s.Bytes)), nil
}

func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "KiB"):
		mult = 1024
		s = strings.TrimSuffix(s, "KiB")
	case strings.HasSuffix(s, "MiB"):
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "MiB")
	case strings.HasSuffix(s, "GiB"):
		mult = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "GiB")
	case strings.HasSuffix(s, "KB"):
		mult = 1000
		s = strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "MB"):
		mult = 1000 * 1000
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "GB"):
		mult = 1000 * 1000 * 1000
		s = strings.TrimSuffix(s, "GB")
	}
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size: %s", s)
	}
	return v * mult, nil
}

func DefaultConfig() Config {
	return Config{
		Daemon: DaemonConfig{
			SocketPath:     "",
			DataDir:        "",
			IdleTimeout:    Duration{5 * time.Minute},
			MaxConnections: 64,
			RequestTimeout: Duration{30 * time.Second},
		},
		Limits: LimitsConfig{
			FrameMax:        Size{4 * 1024 * 1024},
			BodyMax:         Size{64 * 1024},
			TitleMax:        512,
			MaxNestingDepth: 10,
		},
		RateLimit: RateLimitConfig{
			Enabled:              false,
			PerActorWritesPerMin: 0,
		},
		Backup: BackupConfig{
			Enabled:  true,
			Schedule: "0 3 * * 0",
			Keep:     8,
		},
		Offsite: OffsiteConfig{
			Enabled:     false,
			Backend:     "restic",
			PasswordEnv: "RESTIC_PASSWORD",
			Timeout:     Duration{30 * time.Minute},
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "json",
		},
		Policy: PolicyConfig{
			DefaultAutoCompleteParent: "review",
			DefaultAutoReopenParent:   true,
			ForbidDoneToBacklog:       true,
		},
		Security: SecurityConfig{
			HMACKeyFile:         "",
			FailClosedOnTamper:  false,
			AuditVerifySchedule: "0 4 * * *",
		},
	}
}

func DefaultXDGPaths() (configDir, dataDir, runtimeDir string) {
	home, _ := os.UserHomeDir()

	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		xdgConfig = filepath.Join(home, ".config")
	}
	configDir = filepath.Join(xdgConfig, "local-tracker")

	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" {
		xdgData = filepath.Join(home, ".local", "share")
	}
	dataDir = filepath.Join(xdgData, "local-tracker")

	xdgRuntime := os.Getenv("XDG_RUNTIME_DIR")
	if xdgRuntime == "" {
		xdgRuntime = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	runtimeDir = filepath.Join(xdgRuntime, "local-tracker")

	return
}

func ResolveConfigPath(cfgPath string) string {
	if cfgPath != "" {
		return cfgPath
	}
	cd, _, _ := DefaultXDGPaths()
	return filepath.Join(cd, "config.toml")
}

func ResolveDataDir(dataDir string) string {
	if dataDir != "" {
		return dataDir
	}
	_, dd, _ := DefaultXDGPaths()
	return dd
}

func ResolveSocketPath(socketPath string) string {
	if socketPath != "" {
		return socketPath
	}
	_, _, rd := DefaultXDGPaths()
	return filepath.Join(rd, "core.sock")
}

func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		if os.IsNotExist(err) {
			return &cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}

	return &cfg, nil
}

func validateConfig(cfg *Config) error {
	if cfg.Daemon.MaxConnections < 1 || cfg.Daemon.MaxConnections > 1024 {
		return fmt.Errorf("daemon.max_connections: must be 1-1024, got %d", cfg.Daemon.MaxConnections)
	}
	if cfg.Limits.TitleMax < 1 || cfg.Limits.TitleMax > 4096 {
		return fmt.Errorf("limits.title_max: must be 1-4096, got %d", cfg.Limits.TitleMax)
	}
	if cfg.Limits.MaxNestingDepth < 1 || cfg.Limits.MaxNestingDepth > 100 {
		return fmt.Errorf("limits.max_nesting_depth: must be 1-100, got %d", cfg.Limits.MaxNestingDepth)
	}
	if cfg.Backup.Keep < 1 || cfg.Backup.Keep > 1000 {
		return fmt.Errorf("backup.keep: must be 1-1000, got %d", cfg.Backup.Keep)
	}
	if err := validateOffsiteConfig(&cfg.Offsite); err != nil {
		return err
	}
	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLevels[cfg.Logging.Level] {
		return fmt.Errorf("logging.level: must be one of debug|info|warn|error, got %q", cfg.Logging.Level)
	}
	validFormats := map[string]bool{"json": true, "logfmt": true}
	if !validFormats[cfg.Logging.Format] {
		return fmt.Errorf("logging.format: must be one of json|logfmt, got %q", cfg.Logging.Format)
	}
	validACP := map[string]bool{"review": true, "done": true, "off": true}
	if !validACP[cfg.Policy.DefaultAutoCompleteParent] {
		return fmt.Errorf("policy.default_auto_complete_parent: must be review|done|off, got %q", cfg.Policy.DefaultAutoCompleteParent)
	}
	return nil
}

func (c OffsiteConfig) IncludeConfigEffective() bool {
	if c.IncludeConfig == nil {
		return true // D-CN-09 default
	}
	return *c.IncludeConfig
}

func validateOffsiteConfig(cfg *OffsiteConfig) error {
	if !cfg.Enabled {
		return nil
	}
	backend := strings.ToLower(strings.TrimSpace(cfg.Backend))
	if backend == "" {
		backend = "restic"
		cfg.Backend = backend
	}
	switch backend {
	case "restic":
		if strings.TrimSpace(cfg.Repository) == "" {
			return fmt.Errorf("offsite.repository: required when offsite.enabled and backend=restic")
		}
		if strings.TrimSpace(cfg.PasswordFile) == "" && strings.TrimSpace(cfg.PasswordEnv) == "" {
			return fmt.Errorf("offsite.password_file or offsite.password_env: required for restic")
		}
	case "rclone":
		if strings.TrimSpace(cfg.RemotePath) == "" {
			return fmt.Errorf("offsite.remote_path: required when offsite.enabled and backend=rclone")
		}
		if cfg.IncludeConfigEffective() && !cfg.AssumeEncrypted {
			return fmt.Errorf("offsite.assume_encrypted: must be true when backend=rclone and include_config (key material must land on an encrypted remote, e.g. rclone crypt)")
		}
	default:
		return fmt.Errorf("offsite.backend: must be restic|rclone, got %q", cfg.Backend)
	}
	if cfg.Timeout.Duration <= 0 {
		cfg.Timeout = Duration{30 * time.Minute}
	}
	return nil
}

func EnsureDirs(dataDir, runtimeDir string) error {
	for _, d := range []string{dataDir, runtimeDir, filepath.Join(dataDir, "backups")} {
		if err := os.MkdirAll(d, 0700); err != nil {
			return fmt.Errorf("create dir %s: %w", d, err)
		}
	}
	return nil
}

func SetUmask() {
	syscall.Umask(0077)
}

func formatSize(bytes int64) string {
	switch {
	case bytes >= 1024*1024*1024 && bytes%(1024*1024*1024) == 0:
		return fmt.Sprintf("%dGiB", bytes/(1024*1024*1024))
	case bytes >= 1024*1024 && bytes%(1024*1024) == 0:
		return fmt.Sprintf("%dMiB", bytes/(1024*1024))
	case bytes >= 1024 && bytes%1024 == 0:
		return fmt.Sprintf("%dKiB", bytes/1024)
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}
