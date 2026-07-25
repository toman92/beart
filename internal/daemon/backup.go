package daemon

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/toman92/beart/internal/core"
)

type BackupManager struct {
	mu      sync.Mutex
	db      *sql.DB
	cfg     BackupConfig
	dataDir string
	cron    *cron.Cron
	lastAt  string
	lastOK  bool
}

func NewBackupManager(db *sql.DB, cfg BackupConfig, dataDir string) *BackupManager {
	return &BackupManager{
		db:      db,
		cfg:     cfg,
		dataDir: dataDir,
	}
}

func (bm *BackupManager) Start() {
	if !bm.cfg.Enabled {
		slog.Info("backup_disabled")
		return
	}

	if _, err := bm.RunBackup(); err != nil {
		slog.Warn("startup_backup_failed", "error", err.Error())
	}

	bm.cron = cron.New(cron.WithParser(cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)))
	if _, err := bm.cron.AddFunc(bm.cfg.Schedule, func() {
		if _, err := bm.RunBackup(); err != nil {
			slog.Error("scheduled_backup_failed", "error", err.Error())
		}
	}); err != nil {
		slog.Warn("invalid_backup_schedule", "schedule", bm.cfg.Schedule, "error", err.Error())
		return
	}
	bm.cron.Start()
	slog.Info("backup_scheduler_started", "schedule", bm.cfg.Schedule)
}

func (bm *BackupManager) Stop() {
	if bm.cron != nil {
		bm.cron.Stop()
	}
}

func (bm *BackupManager) LastBackup() (string, bool) {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	return bm.lastAt, bm.lastOK
}

func (bm *BackupManager) RunBackup() (string, error) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	backupDir := filepath.Join(bm.dataDir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}

	ts := time.Now().UTC().Format("2006-01-02T150405.000Z")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("data-%s.db", ts))

	if err := bm.createBackup(backupPath); err != nil {
		bm.lastAt = ts
		bm.lastOK = false
		LogBackupResult(false, backupPath, 0, err.Error())
		return "", fmt.Errorf("create backup: %w", err)
	}

	info, err := os.Stat(backupPath)
	if err != nil {
		bm.lastAt = ts
		bm.lastOK = false
		return "", fmt.Errorf("stat backup: %w", err)
	}

	backupDB, err := sql.Open("sqlite", backupPath)
	if err != nil {
		bm.lastAt = ts
		bm.lastOK = false
		os.Remove(backupPath)
		LogBackupResult(false, backupPath, 0, err.Error())
		return "", fmt.Errorf("open backup for verify: %w", err)
	}

	var integrityCheck string
	if err := backupDB.QueryRow("PRAGMA integrity_check").Scan(&integrityCheck); err != nil || integrityCheck != "ok" {
		backupDB.Close()
		os.Remove(backupPath)
		bm.lastAt = ts
		bm.lastOK = false
		LogBackupResult(false, backupPath, 0, "integrity check failed: "+integrityCheck)
		return "", fmt.Errorf("backup integrity check failed: %s", integrityCheck)
	}
	backupDB.Close()

	if err := bm.pruneOldBackups(backupDir); err != nil {
		slog.Warn("backup_prune_failed", "error", err.Error())
	}

	bm.lastAt = ts
	bm.lastOK = true
	LogBackupResult(true, backupPath, info.Size(), "")
	return backupPath, nil
}

func (bm *BackupManager) createBackup(path string) error {
	query := fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(path, "'", "''"))
	_, err := bm.db.Exec(query)
	return err
}

func (bm *BackupManager) pruneOldBackups(backupDir string) error {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return err
	}

	var backups []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "data-") && strings.HasSuffix(e.Name(), ".db") {
			backups = append(backups, e.Name())
		}
	}

	sort.Sort(sort.Reverse(sort.StringSlice(backups)))

	if len(backups) <= bm.cfg.Keep {
		return nil
	}

	for _, name := range backups[bm.cfg.Keep:] {
		p := filepath.Join(backupDir, name)
		if err := os.Remove(p); err != nil {
			slog.Warn("prune_backup_failed", "path", p, "error", err.Error())
		}
	}

	return nil
}

func (bm *BackupManager) RunIntegrityCheck(hmacKey []byte) (*core.VerifyResult, error) {
	return core.VerifyChain(bm.db, hmacKey)
}
