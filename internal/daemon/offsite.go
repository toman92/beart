package daemon

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// OffsitePushResult reports the outcome of a post-backup offsite push.
type OffsitePushResult struct {
	Attempted  bool
	OK         bool
	Backend    string
	Error      string
	DurationMS int64
}

// pushOffsite copies a verified backup (+ optional key material) to restic/rclone.
// Must not hold the backup manager lock or touch the live writer DB.
func pushOffsite(ctx context.Context, cfg OffsiteConfig, backupPath, configPath, dataDir string) OffsitePushResult {
	backend := strings.ToLower(strings.TrimSpace(cfg.Backend))
	if backend == "" {
		backend = "restic"
	}
	res := OffsitePushResult{Attempted: true, Backend: backend}
	start := time.Now()
	defer func() {
		res.DurationMS = time.Since(start).Milliseconds()
	}()

	stageDir, err := os.MkdirTemp(filepath.Join(dataDir, "backups"), ".offsite-stage-*")
	if err != nil {
		res.Error = fmt.Sprintf("create stage dir: %v", err)
		return res
	}
	defer os.RemoveAll(stageDir)

	if err := stageOffsitePayload(stageDir, backupPath, configPath, cfg.IncludeConfigEffective()); err != nil {
		res.Error = err.Error()
		return res
	}

	timeout := cfg.Timeout.Duration
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var pushErr error
	switch backend {
	case "restic":
		pushErr = runResticBackup(runCtx, cfg, stageDir)
	case "rclone":
		pushErr = runRcloneCopy(runCtx, cfg, stageDir)
	default:
		pushErr = fmt.Errorf("unsupported backend %q", backend)
	}
	if pushErr != nil {
		res.Error = pushErr.Error()
		slog.Error("offsite_push_failed",
			"backend", backend,
			"error", pushErr.Error(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return res
	}

	res.OK = true
	slog.Info("offsite_push_ok",
		"backend", backend,
		"duration_ms", time.Since(start).Milliseconds(),
		"include_config", cfg.IncludeConfigEffective(),
	)
	return res
}

func stageOffsitePayload(stageDir, backupPath, configPath string, includeConfig bool) error {
	dstDB := filepath.Join(stageDir, "data.db")
	if err := copyFileRestricted(backupPath, dstDB, 0600); err != nil {
		return fmt.Errorf("stage data.db: %w", err)
	}
	if !includeConfig {
		return nil
	}
	if strings.TrimSpace(configPath) == "" {
		return fmt.Errorf("include_config set but config path empty")
	}
	if _, err := os.Stat(configPath); err != nil {
		return fmt.Errorf("include_config: config %s: %w", configPath, err)
	}
	dstCfg := filepath.Join(stageDir, "config.toml")
	if err := copyFileRestricted(configPath, dstCfg, 0600); err != nil {
		return fmt.Errorf("stage config.toml: %w", err)
	}
	return nil
}

func copyFileRestricted(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func offsiteBinary(cfg OffsiteConfig, defaultName string) string {
	if b := strings.TrimSpace(cfg.Binary); b != "" {
		return b
	}
	return defaultName
}

func runResticBackup(ctx context.Context, cfg OffsiteConfig, stageDir string) error {
	bin := offsiteBinary(cfg, "restic")
	args := []string{"-r", cfg.Repository, "backup", stageDir, "--tag", "beart"}
	for _, tag := range cfg.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || tag == "beart" {
			continue
		}
		args = append(args, "--tag", tag)
	}
	if pf := strings.TrimSpace(cfg.PasswordFile); pf != "" {
		args = append([]string{"--password-file", pf}, args...)
	}

	cmd := exec.CommandContext(ctx, bin, args...) // #nosec G204 -- binary path comes from operator offsite config
	env := os.Environ()
	if strings.TrimSpace(cfg.PasswordFile) == "" {
		envName := strings.TrimSpace(cfg.PasswordEnv)
		if envName == "" {
			envName = "RESTIC_PASSWORD"
		}
		if os.Getenv(envName) == "" {
			return fmt.Errorf("restic password env %s is unset (or set offsite.password_file)", envName)
		}
		// Ensure restic sees the password under the canonical name when a custom env is used.
		if envName != "RESTIC_PASSWORD" {
			env = append(env, "RESTIC_PASSWORD="+os.Getenv(envName))
		}
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("restic backup: %w (%s)", err, truncateOutput(out))
	}
	return nil
}

func runRcloneCopy(ctx context.Context, cfg OffsiteConfig, stageDir string) error {
	bin := offsiteBinary(cfg, "rclone")
	args := []string{"copy", stageDir, cfg.RemotePath, "--checksum"}
	cmd := exec.CommandContext(ctx, bin, args...) // #nosec G204 -- binary path comes from operator offsite config
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rclone copy: %w (%s)", err, truncateOutput(out))
	}
	return nil
}

func truncateOutput(b []byte) string {
	const max = 512
	s := strings.TrimSpace(string(b))
	// Never echo likely secrets from tool stderr.
	lower := strings.ToLower(s)
	for _, needle := range []string{"password", "secret", "token", "hmac"} {
		if strings.Contains(lower, needle) {
			return "[redacted tool output]"
		}
	}
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
