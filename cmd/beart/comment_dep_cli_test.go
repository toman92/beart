package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toman92/beart/internal/proto"
)

func TestCLICommentListAddAndPaging(t *testing.T) {
	d := startCLITestDaemon(t)
	issue := d.createIssue(t, "comment target")
	bin := buildBeartCLI(t)

	stdout, stderr, code := runBeart(t, bin, d.configHome, "--json", "comment", "add", issue.IssueKey, "--body", "first")
	if code != 0 {
		t.Fatalf("comment add exit %d stderr=%s", code, stderr)
	}
	var added commentItemJSON
	if err := json.Unmarshal([]byte(stdout), &added); err != nil {
		t.Fatal(err)
	}
	if added.ID == "" || added.Author != "user" || added.Body != "first" || added.CreatedAt == "" {
		t.Fatalf("add json = %+v", added)
	}

	bodyFile := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(bodyFile, []byte("from file"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = runBeart(t, bin, d.configHome, "--json", "comment", "add", issue.ID, "--body-file", bodyFile)
	if code != 0 {
		t.Fatalf("comment add file exit %d stderr=%s", code, stderr)
	}
	_, stderr, code = runBeart(t, bin, d.configHome, "comment", "add", issue.ID, "--body", "third")
	if code != 0 {
		t.Fatalf("comment add third exit %d stderr=%s", code, stderr)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "comment", "list", issue.IssueKey, "--limit", "2")
	if code != 0 {
		t.Fatalf("comment list exit %d stderr=%s", code, stderr)
	}
	var page1 commentListPageJSON
	if err := json.Unmarshal([]byte(stdout), &page1); err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 2 || page1.NextCursor == nil || *page1.NextCursor == "" {
		t.Fatalf("page1 = %+v", page1)
	}
	if page1.Items[0].Author == "" || page1.Items[0].Body == "" || page1.Items[0].CreatedAt == "" {
		t.Fatalf("page1 item = %+v", page1.Items[0])
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "comment", "list", issue.ID, "--limit", "2", "--cursor", *page1.NextCursor)
	if code != 0 {
		t.Fatalf("comment list page2 exit %d stderr=%s", code, stderr)
	}
	var page2 commentListPageJSON
	if err := json.Unmarshal([]byte(stdout), &page2); err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 || page2.NextCursor != nil {
		t.Fatalf("page2 = %+v stdout=%s", page2, stdout)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "comment", "list", "NOPE-1")
	if code != 1 {
		t.Fatalf("unknown issue exit %d, want 1; stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "not found") {
		t.Fatalf("unknown issue stderr = %q", stderr)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "comment", "add", issue.ID)
	if code != 2 {
		t.Fatalf("missing body exit %d, want 2; stderr=%s", code, stderr)
	}
}

func TestCLIIssueDepBlockedByDirectionAndErrors(t *testing.T) {
	d := startCLITestDaemon(t)
	blocked := d.createIssue(t, "A blocked")
	blocker := d.createIssue(t, "B blocker")
	bin := buildBeartCLI(t)

	stdout, stderr, code := runBeart(t, bin, d.configHome, "--json", "issue", "dep", "add", blocked.IssueKey, "--blocked-by", blocker.IssueKey)
	if code != 0 {
		t.Fatalf("dep add exit %d stderr=%s", code, stderr)
	}
	var edge issueDepEdgeJSON
	if err := json.Unmarshal([]byte(stdout), &edge); err != nil {
		t.Fatal(err)
	}
	if edge.IssueKey != blocked.IssueKey || edge.BlockedByKey != blocker.IssueKey {
		t.Fatalf("edge json = %+v", edge)
	}
	if edge.BlockingIssueID != blocker.ID || edge.BlockedIssueID != blocked.ID {
		t.Fatalf("stored direction ids = %+v", edge)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var listed proto.DependencyListResult
	if err := d.client.Call(ctx, proto.MethodDependencyList, proto.DependencyListParams{IssueID: blocked.ID}, &listed); err != nil {
		t.Fatalf("dependency.list: %v", err)
	}
	if len(listed.BlockedBy) != 1 || listed.BlockedBy[0].ID != blocker.ID {
		t.Fatalf("A blocked_by = %+v, want B", listed.BlockedBy)
	}
	if len(listed.Blocking) != 0 {
		t.Fatalf("A blocking = %+v, want empty", listed.Blocking)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "dep", "list", blocked.ID)
	if code != 0 {
		t.Fatalf("dep list exit %d stderr=%s", code, stderr)
	}
	var deps issueDepListJSON
	if err := json.Unmarshal([]byte(stdout), &deps); err != nil {
		t.Fatal(err)
	}
	if len(deps.BlockedBy) != 1 || deps.BlockedBy[0].IssueKey != blocker.IssueKey {
		t.Fatalf("list blocked_by = %+v", deps.BlockedBy)
	}
	if deps.Blocking == nil || len(deps.Blocking) != 0 {
		t.Fatalf("list blocking = %+v", deps.Blocking)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "dep", "add", blocked.ID, "--blocked-by", blocked.IssueKey)
	if code != 1 {
		t.Fatalf("self-dep exit %d, want 1; stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "itself") {
		t.Fatalf("self-dep stderr = %q", stderr)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "dep", "add", blocked.ID, "--blocked-by", blocker.ID)
	if code != 1 {
		t.Fatalf("duplicate exit %d, want 1; stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "already exists") {
		t.Fatalf("duplicate stderr = %q", stderr)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "dep", "add", "NOPE-1", "--blocked-by", blocker.ID)
	if code != 1 {
		t.Fatalf("unknown issue exit %d, want 1; stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "not found") {
		t.Fatalf("unknown issue stderr = %q", stderr)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "dep", "add", blocked.ID)
	if code != 2 {
		t.Fatalf("missing --blocked-by exit %d, want 2; stderr=%s", code, stderr)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "dep", "remove", blocked.IssueKey, "--blocked-by", blocker.IssueKey)
	if code != 0 {
		t.Fatalf("dep remove exit %d stderr=%s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &edge); err != nil {
		t.Fatal(err)
	}
	if edge.BlockedByKey != blocker.IssueKey {
		t.Fatalf("remove json = %+v", edge)
	}
}
