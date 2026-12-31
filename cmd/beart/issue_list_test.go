package main

import (
	"encoding/json"
	"strings"
	"testing"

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

	params := issueListParams(opts, "")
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
