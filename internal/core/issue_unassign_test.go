package core

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

// BRT-128: update_issue with assignee_id "" (intended as unassign) failed with
// "SQL logic error: near \",\": syntax error" because an empty update map
// produced "UPDATE issues SET , version = ...".

func issueAssigneeAndVersion(t *testing.T, db *sql.DB, id string) (sql.NullString, int) {
	t.Helper()
	var a sql.NullString
	var v int
	if err := db.QueryRow("SELECT assignee_id, version FROM issues WHERE id = ?", id).Scan(&a, &v); err != nil {
		t.Fatalf("select issue: %v", err)
	}
	return a, v
}

func TestUpdateIssueEmptyUpdatesIsNoop(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	projectID := newTestProject(t, db.Writer, store, "BQ1")
	issueID := createTestIssue(t, db.Writer, store, projectID, "BQ1-1", "noop")

	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()
	if _, err := store.UpdateIssue(tx, issueID, map[string]interface{}{}, 0); err != nil {
		t.Fatalf("UpdateIssue with no fields: %v", err)
	}
}

func TestUpdateIssueClearsAssignee(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	actorID := newTestActor(t, db.Writer)
	projectID := newTestProject(t, db.Writer, store, "BQ2")
	issueID := createTestIssue(t, db.Writer, store, projectID, "BQ2-1", "unassign")
	if _, err := db.Writer.Exec("UPDATE issues SET assignee_id = ? WHERE id = ?", actorID, issueID); err != nil {
		t.Fatalf("seed assignee: %v", err)
	}

	w := NewWriter(db.Writer, store, nil, nil)
	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	params, _ := json.Marshal(proto.IssueUpdateParams{IssueID: issueID, AssigneeID: ptrStr("")})
	if _, rpcErr := w.execute(tx, proto.MethodIssueUpdate, params, actorID); rpcErr != nil {
		tx.Rollback()
		t.Fatalf("update assignee_id=\"\": %v", rpcErr)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	a, v := issueAssigneeAndVersion(t, db.Writer, issueID)
	if a.Valid {
		t.Fatalf("assignee_id = %q, want NULL (unassigned)", a.String)
	}
	if v != 2 { // created at 1 (seeded assignee via SQL, no bump); unassign bumps to 2
		t.Fatalf("version = %d, want 2", v)
	}
}

func ptrStr(s string) *string { return &s }
