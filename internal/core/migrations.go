package core

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed migrations/001_init.sql
var migration001SQL string

//go:embed migrations/002_label_name_key.sql
var migration002SQL string

//go:embed migrations/003_label_canonical_names.sql
var migration003SQL string

func MigrationSQL() string {
	return migration001SQL
}

func MigrationSQL002() string {
	return migration002SQL
}

func embeddedMigrations() []Migration {
	return []Migration{
		{Version: 1, SQL: migration001SQL, Filename: "001_init.sql"},
		{Version: 2, SQL: migration002SQL, Filename: "002_label_name_key.sql"},
		{Version: 3, SQL: migration003SQL, Filename: "003_label_canonical_names.sql"},
	}
}

func migrationPostApply(version int, db *sql.DB) error {
	switch version {
	case 2:
		return EnsureLabelsNameKeyColumn(db)
	case 3:
		return EnsureCanonicalLabelNames(db)
	default:
		return nil
	}
}

func applyMigrationSQL(db *sql.DB, m Migration) error {
	if m.Version == 2 || m.Version == 3 {
		return migrationPostApply(m.Version, db)
	}
	if _, err := db.Exec(m.SQL); err != nil {
		return err
	}
	return nil
}

func RunMigrations(db *sql.DB) error {
	return applyMigrationsList(db, embeddedMigrations())
}

func EnsureMigration002(db *sql.DB) error {
	var pending []Migration
	for _, m := range embeddedMigrations() {
		if m.Version >= 2 {
			pending = append(pending, m)
		}
	}
	return applyMigrationsList(db, pending)
}

func applyMigrationsList(db *sql.DB, migrations []Migration) error {
	if len(migrations) == 0 {
		return nil
	}
	current, err := getCurrentVersion(db)
	if err != nil {
		return fmt.Errorf("get current version: %w", err)
	}
	for _, m := range migrations {
		if m.Version <= current {
			continue
		}
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(m.SQL)))
		if err := applyMigrationSQL(db, m); err != nil {
			return fmt.Errorf("apply migration %d: %w", m.Version, err)
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin txn for migration %d: %w", m.Version, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			tx.Rollback()
			return fmt.Errorf("set user_version %d: %w", m.Version, err)
		}
		now := NowMS()
		if _, err := tx.Exec(
			"INSERT INTO schema_migrations (version, applied_at, checksum) VALUES (?, ?, ?)",
			m.Version, now, checksum,
		); err != nil {
			tx.Rollback()
			return fmt.Errorf("insert schema_migrations %d: %w", m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.Version, err)
		}
	}
	return nil
}

type Migration struct {
	Version  int
	SQL      string
	Filename string
}

func loadMigrations(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var migrations []Migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		var version int
		if _, err := fmt.Sscanf(e.Name(), "%d", &version); err != nil {
			return nil, fmt.Errorf("parse migration version from %q: %w", e.Name(), err)
		}
		sqlBytes, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", e.Name(), err)
		}
		migrations = append(migrations, Migration{
			Version:  version,
			SQL:      string(sqlBytes),
			Filename: e.Name(),
		})
	}
	sort.Slice(migrations, func(i, j int) bool {
		if migrations[i].Version == migrations[j].Version {
			return migrations[i].Filename < migrations[j].Filename
		}
		return migrations[i].Version < migrations[j].Version
	})
	for i := 1; i < len(migrations); i++ {
		if migrations[i].Version == migrations[i-1].Version {
			return nil, fmt.Errorf("duplicate migration version %d: %s and %s",
				migrations[i].Version, migrations[i-1].Filename, migrations[i].Filename)
		}
	}
	return migrations, nil
}

func getCurrentVersion(db *sql.DB) (int, error) {
	var version int
	err := db.QueryRow("PRAGMA user_version").Scan(&version)
	return version, err
}

func runMigrations(db *sql.DB, migrationsDir string) error {
	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		return err
	}
	return applyMigrationsList(db, migrations)
}

func applyMigrationFromDir(db *sql.DB, m Migration) error {
	if m.Version == 2 || m.Version == 3 {
		return migrationPostApply(m.Version, db)
	}
	_, err := db.Exec(m.SQL)
	return err
}
