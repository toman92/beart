package core

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/toman92/beart/internal/proto"
)

func labelNameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// CountCaseDuplicateLabels returns how many duplicate labels would be removed.
func (s *Store) CountCaseDuplicateLabels(q Querier, projectID string) (int, error) {
	groups, err := s.groupCaseDuplicateLabels(q, projectID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, group := range groups {
		if len(group) > 1 {
			count += len(group) - 1
		}
	}
	return count, nil
}

// MergeCaseDuplicateLabels merges labels that differ only by case within a project.
func (s *Store) MergeCaseDuplicateLabels(q Querier, projectID string) (int, error) {
	groups, err := s.groupCaseDuplicateLabels(q, projectID)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		canonical := group[0]
		for _, dup := range group[1:] {
			if err := s.repointIssueLabels(q, dup.ID, canonical.ID); err != nil {
				return removed, err
			}
			if err := s.DeleteLabel(q, dup.ID); err != nil {
				return removed, err
			}
			removed++
		}
	}
	return removed, nil
}

func (s *Store) groupCaseDuplicateLabels(q Querier, projectID string) (map[string][]proto.Label, error) {
	var rows *sql.Rows
	var err error
	if projectID != "" {
		rows, err = q.Query(
			`SELECT id, project_id, name, color, version, created_at, updated_at
			 FROM labels WHERE project_id = ? ORDER BY project_id, created_at ASC, id ASC`, projectID,
		)
	} else {
		rows, err = q.Query(
			`SELECT id, project_id, name, color, version, created_at, updated_at
			 FROM labels ORDER BY project_id, created_at ASC, id ASC`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type groupKey struct {
		projectID string
		nameKey   string
	}
	groups := map[groupKey][]proto.Label{}
	for rows.Next() {
		var l proto.Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color, &l.Version, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		k := groupKey{projectID: l.ProjectID, nameKey: labelNameKey(l.Name)}
		groups[k] = append(groups[k], l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make(map[string][]proto.Label, len(groups))
	for k, labels := range groups {
		out[k.projectID+"\x00"+k.nameKey] = labels
	}
	return out, nil
}

func (s *Store) repointIssueLabels(q Querier, fromID, toID string) error {
	if fromID == toID {
		return nil
	}
	_, err := q.Exec(
		`DELETE FROM issue_labels
		 WHERE label_id = ? AND issue_id IN (SELECT issue_id FROM issue_labels WHERE label_id = ?)`,
		fromID, toID,
	)
	if err != nil {
		return err
	}
	_, err = q.Exec(`UPDATE issue_labels SET label_id = ? WHERE label_id = ?`, toID, fromID)
	return err
}

// EnsureCanonicalLabelNames lowercases label display names to match name_key.
func EnsureCanonicalLabelNames(db *sql.DB) error {
	_, err := db.Exec(`UPDATE labels SET name = lower(trim(name)) WHERE name != lower(trim(name))`)
	return err
}

// EnsureLabelsNameKeyColumn adds name_key and case-insensitive uniqueness without breaking FKs.
func EnsureLabelsNameKeyColumn(db *sql.DB) error {
	hasColumn, err := tableHasColumn(db, "labels", "name_key")
	if err != nil {
		return err
	}
	if hasColumn {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	store := NewStore()
	if _, err := store.MergeCaseDuplicateLabels(tx, ""); err != nil {
		return fmt.Errorf("merge duplicate labels: %w", err)
	}

	steps := []string{
		`ALTER TABLE labels ADD COLUMN name_key TEXT NOT NULL DEFAULT ''`,
		`UPDATE labels SET name_key = lower(trim(name))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_labels_project_name_key ON labels(project_id, name_key)`,
	}
	for _, stmt := range steps {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("labels name_key migration: %w", err)
		}
	}

	return tx.Commit()
}

func tableHasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}
