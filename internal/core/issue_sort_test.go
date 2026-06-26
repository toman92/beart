package core

import (
	"fmt"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func createTestIssueWithState(t *testing.T, db Querier, store *Store, projectID, key, title, state, updatedAt string) string {
	t.Helper()
	id := NewUUIDv7()
	seq, _, err := store.AssignSequence(db, projectID)
	if err != nil {
		t.Fatalf("AssignSequence: %v", err)
	}
	issue := &proto.Issue{
		ID: id, ProjectID: projectID, SequenceNumber: seq,
		IssueKey: key, Title: title,
		State: state, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: updatedAt, UpdatedAt: updatedAt,
	}
	if err := store.CreateIssue(db, issue); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	return id
}

func TestListIssuesStateImportanceSort(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")

	// Same updated_at within groups; sequence_number breaks ties.
	base := "2026-06-01T10:00:00.000Z"
	createTestIssueWithState(t, db.Writer, store, projID, "TST-1", "done one", proto.StateDone, base)
	createTestIssueWithState(t, db.Writer, store, projID, "TST-2", "backlog one", proto.StateBacklog, base)
	createTestIssueWithState(t, db.Writer, store, projID, "TST-3", "review one", proto.StateReview, base)
	createTestIssueWithState(t, db.Writer, store, projID, "TST-4", "in progress", proto.StateInProgress, base)
	createTestIssueWithState(t, db.Writer, store, projID, "TST-5", "todo one", proto.StateTodo, base)

	issues, err := store.ListIssues(db.Writer, 50, "", "state_importance", "asc", proto.Filter{})
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if len(issues) != 5 {
		t.Fatalf("got %d issues, want 5", len(issues))
	}

	wantOrder := []string{
		proto.StateReview,
		proto.StateInProgress,
		proto.StateTodo,
		proto.StateBacklog,
		proto.StateDone,
	}
	for i, want := range wantOrder {
		if issues[i].State != want {
			t.Errorf("position %d: state %q, want %q (key %s)", i, issues[i].State, want, issues[i].IssueKey)
		}
	}
}

func TestListIssuesStateImportancePagination(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")

	base := "2026-06-01T10:00:00.000Z"
	ids := make([]string, 0, 6)
	for i, state := range []string{
		proto.StateReview,
		proto.StateInProgress,
		proto.StateTodo,
		proto.StateBacklog,
		proto.StateDone,
		proto.StateDone,
	} {
		id := createTestIssueWithState(t, db.Writer, store, projID,
			fmt.Sprintf("TST-%d", i+1), fmt.Sprintf("issue %d", i+1), state, base)
		ids = append(ids, id)
	}

	page1, err := store.ListIssues(db.Writer, 3, "", "state_importance", "asc", proto.Filter{})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 4 { // limit+1 for has-more detection in handler; store returns limit+1
		t.Fatalf("page1 len %d, want 4", len(page1))
	}
	cursor := page1[2].ID

	page2, err := store.ListIssues(db.Writer, 3, cursor, "state_importance", "asc", proto.Filter{})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) < 2 {
		t.Fatalf("page2 len %d, want at least 2", len(page2))
	}
	if page2[0].State != proto.StateBacklog {
		t.Errorf("page2[0] state %q, want backlog", page2[0].State)
	}
}
