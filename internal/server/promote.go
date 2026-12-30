// Package server promote: personal → connected-mode tenant migration (BRT-103).
//
// Audit-chain semantics (locked):
//   - Promote copies the personal SQLite file and the HMAC key into the server
//     tenant directory. The audit chain is preserved (same key, same activities).
//   - The personal install must stop being a live writer after promote. We write a
//     marker beside the personal data.db and refuse a second promote into a
//     non-empty tenant (no silent two-writer merge / chain fork).
//   - Do not Syncthing or dual-open personal + server against the same bytes.
package server

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	PromoteMarkerName = "PROMOTED_TO_SERVER"
	PromoteMetaName   = "promote.json"
)

// PromoteOptions configures a personal → server tenant promote.
type PromoteOptions struct {
	// SourceDB is the personal data.db path (must exist).
	SourceDB string
	// SourceHMACKey is the 32-byte HMAC key (raw bytes).
	SourceHMACKey []byte
	// ServerDataDir is beart-server -data-dir.
	ServerDataDir string
	// TenantID selects the tenant subdirectory (default "default").
	TenantID string
	// PersonalDataDir receives the PROMOTED_TO_SERVER marker (optional).
	PersonalDataDir string
	// Force replaces an empty-looking destination only when set with care;
	// non-empty tenants (any activities beyond none) are always refused.
	Force bool
}

// Promote copies a verified personal DB into an empty server tenant and archives
// the personal side with a marker so operators do not keep two live writers.
func Promote(opts PromoteOptions) error {
	if opts.SourceDB == "" {
		return fmt.Errorf("source DB path is required")
	}
	if len(opts.SourceHMACKey) != 32 {
		return fmt.Errorf("HMAC key must be 32 bytes")
	}
	if opts.ServerDataDir == "" {
		return fmt.Errorf("server data dir is required")
	}
	if opts.TenantID == "" {
		opts.TenantID = "default"
	}
	if _, err := os.Stat(opts.SourceDB); err != nil {
		return fmt.Errorf("source DB: %w", err)
	}

	tenantDir := TenantDir(opts.ServerDataDir, opts.TenantID)
	if err := os.MkdirAll(tenantDir, 0700); err != nil {
		return fmt.Errorf("create tenant dir: %w", err)
	}
	destDB := filepath.Join(tenantDir, "data.db")

	if err := refuseNonEmptyTenant(destDB, opts.Force); err != nil {
		return err
	}

	if err := verifySQLiteFile(opts.SourceDB); err != nil {
		return fmt.Errorf("source integrity: %w", err)
	}

	// Remove any leftover empty bootstrap artifacts before copy.
	_ = os.Remove(destDB)
	_ = os.Remove(destDB + "-wal")
	_ = os.Remove(destDB + "-shm")
	_ = os.Remove(hmacKeyPath(destDB))
	_ = os.Remove(filepath.Join(tenantDir, "bootstrap-agent.token"))
	_ = os.Remove(filepath.Join(tenantDir, "bootstrap-user.token"))

	if err := copyFile(opts.SourceDB, destDB); err != nil {
		return fmt.Errorf("copy DB: %w", err)
	}
	if err := os.Chmod(destDB, 0600); err != nil {
		return fmt.Errorf("chmod dest DB: %w", err)
	}
	if err := verifySQLiteFile(destDB); err != nil {
		_ = os.Remove(destDB)
		return fmt.Errorf("dest integrity after copy: %w", err)
	}

	keyHex := hex.EncodeToString(opts.SourceHMACKey)
	if err := os.WriteFile(hmacKeyPath(destDB), []byte(keyHex+"\n"), 0600); err != nil {
		return fmt.Errorf("write hmac key: %w", err)
	}

	meta := fmt.Sprintf(
		"{\n  \"promoted_at\": %q,\n  \"source_db\": %q,\n  \"tenant\": %q,\n  \"audit\": \"chain preserved (same HMAC key)\"\n}\n",
		time.Now().UTC().Format(time.RFC3339),
		opts.SourceDB,
		opts.TenantID,
	)
	if err := os.WriteFile(filepath.Join(tenantDir, PromoteMetaName), []byte(meta), 0600); err != nil {
		return fmt.Errorf("write promote meta: %w", err)
	}

	if opts.PersonalDataDir != "" {
		marker := filepath.Join(opts.PersonalDataDir, PromoteMarkerName)
		body := fmt.Sprintf(
			"This personal data directory was promoted to beart-server tenant %q at %s.\n"+
				"Do not run beartd as a second live writer against this dataset.\n"+
				"Use BEART_REMOTE=tls://… against the server instead.\n"+
				"See docs/migrate.md\n",
			opts.TenantID,
			time.Now().UTC().Format(time.RFC3339),
		)
		if err := os.WriteFile(marker, []byte(body), 0600); err != nil {
			return fmt.Errorf("write personal promote marker: %w", err)
		}
	}

	return nil
}

func refuseNonEmptyTenant(destDB string, force bool) error {
	st, err := os.Stat(destDB)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.Size() == 0 {
		return nil
	}
	n, err := countActivities(destDB)
	if err != nil {
		// Unreadable / corrupt dest: refuse unless force (still refuse if we cannot tell).
		if !force {
			return fmt.Errorf("destination tenant DB exists at %s and could not be inspected: %w (refuse two-writer hazard)", destDB, err)
		}
		return fmt.Errorf("destination tenant DB exists at %s — delete it explicitly before promote (two-writer / fork hazard)", destDB)
	}
	if n > 0 {
		return fmt.Errorf("destination tenant already has %d activities at %s — refuse import (would fork or merge two live writers); delete tenant dir only if intentional wipe", n, destDB)
	}
	// Genesis-only empty-ish DB from a prior bootstrap: still refuse without force
	// because actors/tokens differ from the personal DB.
	if !force {
		return fmt.Errorf("destination tenant DB already exists at %s (bootstrap stub) — remove it or pass force after confirming wipe (two-writer hazard)", destDB)
	}
	return nil
}

func countActivities(dbPath string) (int, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT COUNT(*) FROM activities`).Scan(&n)
	if err != nil {
		// Missing table → treat as uninspectable.
		if strings.Contains(err.Error(), "no such table") {
			return 0, err
		}
		return 0, err
	}
	return n, nil
}

func verifySQLiteFile(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check=%s", result)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.ReadFile(src) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return err
	}
	return os.WriteFile(dst, in, 0600) // #nosec G703 -- path is chosen by the local operator or process config
}
