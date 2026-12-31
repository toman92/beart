package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestParseCommentListArgs(t *testing.T) {
	opts, err := parseCommentListArgs([]string{"CLI-1", "--limit", "2", "--cursor", "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.IssueID != "CLI-1" || opts.Limit != 2 || opts.Cursor != "c1" {
		t.Fatalf("opts = %+v", opts)
	}
	opts, err = parseCommentListArgs([]string{"--limit", "3", "CLI-2"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.IssueID != "CLI-2" || opts.Limit != 3 {
		t.Fatalf("flags-first opts = %+v", opts)
	}
	if _, err := parseCommentListArgs(nil); err == nil {
		t.Fatal("expected usage error")
	}
}

func TestParseCommentAddArgs(t *testing.T) {
	opts, err := parseCommentAddArgs([]string{"CLI-1", "--body", "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.IssueID != "CLI-1" || opts.Body != "hello" || !opts.HasBody {
		t.Fatalf("opts = %+v", opts)
	}
	if _, err := parseCommentAddArgs([]string{"CLI-1", "--body", "a", "--body-file", "f"}); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("combined body flags: %v", err)
	}
	if _, err := parseCommentAddArgs([]string{"CLI-1"}); err == nil {
		t.Fatal("expected missing body error")
	}
}

func TestCommentListJSON_LastPageCursorNull(t *testing.T) {
	page := commentListJSON(proto.PageResponse[proto.IssueComment]{
		Items: []proto.IssueComment{{
			ID: "c1", AuthorID: "a1", AuthorName: "user", Body: "hi", CreatedAt: "t",
		}},
	})
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["next_cursor"] != nil {
		t.Fatalf("next_cursor = %#v, want null", decoded["next_cursor"])
	}
	items := decoded["items"].([]any)
	item := items[0].(map[string]any)
	if item["id"] != "c1" || item["author"] != "user" || item["body"] != "hi" || item["created_at"] != "t" {
		t.Fatalf("item = %#v", item)
	}
}

func TestParseIssueDepEdgeArgs(t *testing.T) {
	issue, blockedBy, err := parseIssueDepEdgeArgs("add", []string{"CLI-1", "--blocked-by", "CLI-2"})
	if err != nil {
		t.Fatal(err)
	}
	if issue != "CLI-1" || blockedBy != "CLI-2" {
		t.Fatalf("issue=%s blockedBy=%s", issue, blockedBy)
	}
	if _, _, err := parseIssueDepEdgeArgs("add", []string{"CLI-1"}); err == nil || !strings.Contains(err.Error(), "--blocked-by") {
		t.Fatalf("missing --blocked-by: %v", err)
	}
}
