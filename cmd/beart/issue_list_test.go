package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/proto"
)

func TestParseIssueListArgs(t *testing.T) {
	opts, err := parseIssueListArgs([]string{
		"--project", "p1", "--state", "todo", "--assignee", "a1",
		"--limit", "10", "--cursor", "cur1", "--sort", "priority", "--order", "ASC",
	})
	if err != nil {
		t.Fatal(err)
	}
	if opts.ProjectID != "p1" || opts.State != "todo" || opts.AssigneeID != "a1" {
		t.Fatalf("filters = %+v", opts)
	}
	if opts.Limit != 10 || opts.Cursor != "cur1" || opts.Sort != "priority" || opts.Order != "ASC" {
		t.Fatalf("paging = %+v", opts)
	}

	params, err := issueListParams(opts, "")
	if err != nil {
		t.Fatal(err)
	}
	if params.Cursor != "cur1" || params.Sort != "priority" || params.Order != "ASC" || params.Limit != 10 {
		t.Fatalf("params = %+v", params)
	}
	if params.Filter.ProjectID != "p1" || params.Filter.State != "todo" || params.Filter.AssigneeID != "a1" {
		t.Fatalf("filter = %+v", params.Filter)
	}
}

func TestParseIssueListArgs_UnknownSortAndOrder(t *testing.T) {
	if _, err := parseIssueListArgs([]string{"--sort", "title"}); err == nil || !strings.Contains(err.Error(), "unknown --sort") {
		t.Fatalf("sort error = %v", err)
	}
	if _, err := parseIssueListArgs([]string{"--order", "up"}); err == nil || !strings.Contains(err.Error(), "unknown --order") {
		t.Fatalf("order error = %v", err)
	}
}

func TestParseIssueListArgs_DefaultsUnchanged(t *testing.T) {
	opts, err := parseIssueListArgs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Limit != 50 || opts.Sort != "" || opts.Order != "" || opts.Cursor != "" {
		t.Fatalf("defaults = %+v", opts)
	}
}

func TestParseIssueListArgs_QuickFilters(t *testing.T) {
	opts, err := parseIssueListArgs([]string{
		"--label", "bug", "--priority", "high", "--iteration", "iter1",
		"--due-soon", "--blocked", "--mine", "--state", "todo", "--project", "p1",
	})
	if err != nil {
		t.Fatal(err)
	}
	params, err := issueListParams(opts, "actor-1")
	if err != nil {
		t.Fatal(err)
	}
	if params.Filter.LabelKey != "bug" || params.Filter.Priority != "high" || params.Filter.IterationID != "iter1" {
		t.Fatalf("filter = %+v", params.Filter)
	}
	if params.Filter.AssigneeID != "actor-1" || params.Filter.State != "todo" || params.Filter.ProjectID != "p1" {
		t.Fatalf("combined filter = %+v", params.Filter)
	}
	if params.Filter.BlockedBy == nil || !*params.Filter.BlockedBy {
		t.Fatal("expected blocked_by")
	}
	if params.Filter.DueAfter == "" || params.Filter.DueBefore == "" {
		t.Fatalf("due-soon bounds missing: %+v", params.Filter)
	}

	if _, err := parseIssueListArgs([]string{"--priority", "asap"}); err == nil {
		t.Fatal("expected unknown priority error")
	}
	if _, err := parseIssueListArgs([]string{"--due-soon", "--overdue"}); err == nil {
		t.Fatal("expected due-soon/overdue conflict")
	}
	opts, err = parseIssueListArgs([]string{"--mine", "--assignee", "other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := issueListParams(opts, "actor-1"); err == nil {
		t.Fatal("expected --mine/--assignee conflict")
	}
}

func TestDueDateBounds_MatchesTUI(t *testing.T) {
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	after, before := dueDateBounds(now, false, true)
	if after != "" || before != "2026-12-31" {
		t.Fatalf("overdue bounds = %q %q", after, before)
	}
	after, before = dueDateBounds(now, true, false)
	if after != "2026-12-30" || before != "2027-01-08" {
		t.Fatalf("due-soon bounds = %q %q", after, before)
	}
}

func TestIssueListJSON_CursorNullOnLastPage(t *testing.T) {
	page := issueListJSON(proto.PageResponse[proto.Issue]{
		Items:      []proto.Issue{{ID: "1", Title: "one"}},
		NextCursor: "abc",
	})
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["next_cursor"] != "abc" {
		t.Fatalf("next_cursor = %#v", decoded["next_cursor"])
	}
	if _, ok := decoded["items"]; !ok {
		t.Fatal("missing items")
	}

	last := issueListJSON(proto.PageResponse[proto.Issue]{NextCursor: ""})
	raw, err = json.Marshal(last)
	if err != nil {
		t.Fatal(err)
	}
	decoded = map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["next_cursor"] != nil {
		t.Fatalf("last page next_cursor = %#v, want null", decoded["next_cursor"])
	}
	items, ok := decoded["items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("items = %#v, want empty array", decoded["items"])
	}
}
