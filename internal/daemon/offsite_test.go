package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/core"
)

func TestStageOffsitePayloadIncludesConfig(t *testing.T) {
	dir := t.TempDir()
	backup := filepath.Join(dir, "data-test.db")
	cfg := filepath.Join(dir, "config.toml")
	stage := filepath.Join(dir, "stage")
	if err := os.WriteFile(backup, []byte("db"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("secret=1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := stageOffsitePayload(stage, backup, cfg, true); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stage, "data.db")); err != nil {
		t.Fatalf("missing staged db: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stage, "config.toml")); err != nil {
		t.Fatalf("missing staged config: %v", err)
	}
}

func TestStageOffsitePayloadDBOnly(t *testing.T) {
	dir := t.TempDir()
	backup := filepath.Join(dir, "data-test.db")
	stage := filepath.Join(dir, "stage")
	if err := os.WriteFile(backup, []byte("db"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := stageOffsitePayload(stage, backup, "", false); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stage, "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("expected no config.toml, err=%v", err)
	}
}

func TestPushOffsiteResticFakeBinary(t *testing.T) {
	dir := t.TempDir()
	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(backupDir, "data-1.db")
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(backup, []byte("sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("[security]\nhmac_key=\"x\"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	fake := filepath.Join(dir, "fake-restic")
	logPath := filepath.Join(dir, "restic-args.log")
	script := "#!/bin/sh\necho \"$@\" > '" + logPath + "'\nexit 0\n"
	if err := os.WriteFile(fake, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}

	inc := true
	cfg := OffsiteConfig{
		Enabled:       true,
		Backend:       "restic",
		Repository:    "s3:bucket/beart",
		PasswordFile:  filepath.Join(dir, "pw"),
		Binary:        fake,
		IncludeConfig: &inc,
		Timeout:       Duration{time.Minute},
	}
	if err := os.WriteFile(cfg.PasswordFile, []byte("test-password\n"), 0600); err != nil {
		t.Fatal(err)
	}

	res := pushOffsite(context.Background(), cfg, backup, cfgPath, dir)
	if !res.OK {
		t.Fatalf("expected ok, got %#v", res)
	}
	if res.Backend != "restic" {
		t.Fatalf("backend=%s", res.Backend)
	}
	args, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	s := string(args)
	if !strings.Contains(s, "-r s3:bucket/beart") {
		t.Errorf("missing repo in args: %s", s)
	}
	if !strings.Contains(s, "backup") || !strings.Contains(s, "--tag beart") {
		t.Errorf("unexpected args: %s", s)
	}
	if !strings.Contains(s, "--password-file") {
		t.Errorf("expected password-file: %s", s)
	}
}

func TestPushOffsiteRcloneFakeBinary(t *testing.T) {
	dir := t.TempDir()
	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(backupDir, "data-1.db")
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(backup, []byte("sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("x=1\n"), 0600); err != nil {
		t.Fatal(err)
	}

	fake := filepath.Join(dir, "fake-rclone")
	logPath := filepath.Join(dir, "rclone-args.log")
	script := "#!/bin/sh\necho \"$@\" > '" + logPath + "'\nexit 0\n"
	if err := os.WriteFile(fake, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}

	inc := true
	cfg := OffsiteConfig{
		Enabled:         true,
		Backend:         "rclone",
		RemotePath:      "crypt:bucket/beart",
		Binary:          fake,
		IncludeConfig:   &inc,
		AssumeEncrypted: true,
		Timeout:         Duration{time.Minute},
	}

	res := pushOffsite(context.Background(), cfg, backup, cfgPath, dir)
	if !res.OK {
		t.Fatalf("expected ok, got %#v", res)
	}
	args, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	s := string(args)
	if !strings.Contains(s, "copy") || !strings.Contains(s, "crypt:bucket/beart") {
		t.Errorf("unexpected args: %s", s)
	}
}

func TestOffsiteDisabledSkipsPush(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.toml")
	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}
	_, secrets, err := LoadConfigWithSecrets(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cdb, err := core.OpenDB(filepath.Join(dataDir, "data.db"), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer cdb.Close()

	bm := NewBackupManagerWithOptions(BackupManagerOptions{
		DB:         cdb.Writer,
		Backup:     BackupConfig{Enabled: false, Keep: 8},
		Offsite:    OffsiteConfig{Enabled: false},
		DataDir:    dataDir,
		ConfigPath: cfgPath,
		HMACKey:    secrets.HMACKey,
	})
	path, err := bm.RunBackup(context.Background())
	if err != nil {
		t.Fatalf("RunBackup: %v", err)
	}
	if path == "" {
		t.Fatal("empty path")
	}
	off := bm.LastOffsite()
	if off.Attempted {
		t.Fatalf("offsite should not run when disabled: %#v", off)
	}
}

func TestBackupManagerOffsiteRestic(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.toml")
	if err := FirstRun(cfgPath, dataDir, false, false); err != nil {
		t.Fatalf("FirstRun: %v", err)
	}
	_, secrets, err := LoadConfigWithSecrets(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cdb, err := core.OpenDB(filepath.Join(dataDir, "data.db"), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer cdb.Close()

	fake := filepath.Join(dir, "fake-restic")
	logPath := filepath.Join(dir, "args.log")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho \"$@\" > '"+logPath+"'\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	pw := filepath.Join(dir, "pw")
	if err := os.WriteFile(pw, []byte("pw\n"), 0600); err != nil {
		t.Fatal(err)
	}
	inc := true
	bm := NewBackupManagerWithOptions(BackupManagerOptions{
		DB:     cdb.Writer,
		Backup: BackupConfig{Enabled: false, Keep: 8},
		Offsite: OffsiteConfig{
			Enabled:       true,
			Backend:       "restic",
			Repository:    "/tmp/beart-restic-repo",
			PasswordFile:  pw,
			Binary:        fake,
			IncludeConfig: &inc,
			Timeout:       Duration{time.Minute},
		},
		DataDir:    dataDir,
		ConfigPath: cfgPath,
		HMACKey:    secrets.HMACKey,
	})
	if _, err := bm.RunBackup(context.Background()); err != nil {
		t.Fatalf("RunBackup: %v", err)
	}
	off := bm.LastOffsite()
	if !off.Attempted || !off.OK {
		t.Fatalf("offsite result: %#v", off)
	}
	args, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "backup") {
		t.Fatalf("restic not invoked for backup: %s", args)
	}
}
