package core

import (
	"testing"
)

func TestPrepareFTSQuery(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"device", "device"},
		{"multi-device", `"multi-device"`},
		{`cloud OR multi-device OR SaaS`, `cloud OR "multi-device" OR SaaS`},
		{`"multi-device"`, `"multi-device"`},
		{`title:hello`, `title:hello`},
		{`a-b-c OR cloud`, `"a-b-c" OR cloud`},
		{`foo-bar*`, `"foo-bar"*`},
		{"no hyphens here", "no hyphens here"},
	}
	for _, tt := range tests {
		got := prepareFTSQuery(tt.in)
		if got != tt.want {
			t.Errorf("prepareFTSQuery(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSearchIssues_HyphenatedToken(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")
	createTestIssue(t, db.Writer, store, projID, "TST-1", "Enable multi-device sync")
	createTestIssue(t, db.Writer, store, projID, "TST-2", "Local-only backlog polish")

	se := NewSearchEngine()

	// Bare hyphenated token must not surface FTS "no such column" errors.
	results, err := se.SearchIssues(db.Writer, "multi-device", 50)
	if err != nil {
		t.Fatalf("SearchIssues(multi-device): %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("SearchIssues(multi-device): got %d results, want 1", len(results))
	}
	if results[0].Issue.IssueKey != "TST-1" {
		t.Errorf("expected TST-1, got %s", results[0].Issue.IssueKey)
	}

	// Original failing MCP-style OR query.
	results, err = se.SearchIssues(db.Writer,
		"cloud OR sync OR remote OR multi-device OR SaaS OR hosted OR federation OR replication", 50)
	if err != nil {
		t.Fatalf("SearchIssues(OR hyphenated): %v", err)
	}
	found := false
	for _, r := range results {
		if r.Issue.IssueKey == "TST-1" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected TST-1 in OR query results, got %d hits", len(results))
	}
}

func TestSearchIssues_HyphenatedTokenEmptyOK(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	_ = newTestProject(t, db.Writer, store, "TST")
	se := NewSearchEngine()

	results, err := se.SearchIssues(db.Writer, "multi-device OR cloud", 50)
	if err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected empty results, got %d", len(results))
	}
}
