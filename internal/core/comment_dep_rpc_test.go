package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestCommentListRPC_PaginationAndAuthor(t *testing.T) {
	h, rc, projID := issueListHandler(t)
	issue := createIssueRPC(t, h, rc, projID, "commented")

	var ids []string
	for i := 0; i < 3; i++ {
		raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
			Method: proto.MethodCommentAdd,
			Params: mustJSON(proto.CommentAddParams{
				IssueID:  issue.ID,
				AuthorID: rc.Actor.ID,
				Body:     "note",
			}),
		})
		if rpcErr != nil {
			t.Fatalf("comment.add: %v", rpcErr)
		}
		var c proto.IssueComment
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if c.AuthorName != "test-actor" {
			t.Fatalf("author_name = %q", c.AuthorName)
		}
		ids = append(ids, c.ID)
	}

	page1 := listCommentsRPC(t, h, rc, proto.CommentListParams{
		IssueID:     issue.IssueKey,
		PageRequest: proto.PageRequest{Limit: 2},
	})
	if len(page1.Items) != 2 {
		t.Fatalf("page1 len %d, want 2", len(page1.Items))
	}
	if page1.NextCursor == "" {
		t.Fatal("page1 missing next_cursor")
	}
	page2 := listCommentsRPC(t, h, rc, proto.CommentListParams{
		IssueID:     issue.ID,
		PageRequest: proto.PageRequest{Limit: 2, Cursor: page1.NextCursor},
	})
	if len(page2.Items) != 1 {
		t.Fatalf("page2 = %+v", page2.Items)
	}
	if page2.NextCursor != "" {
		t.Fatalf("page2 next_cursor = %q", page2.NextCursor)
	}
	got := map[string]bool{}
	for _, c := range append(page1.Items, page2.Items...) {
		got[c.ID] = true
	}
	for _, id := range ids {
		if !got[id] {
			t.Fatalf("paged comments missing %s; got %v", id, got)
		}
	}
	if len(got) != 3 {
		t.Fatalf("paged unique comments = %d, want 3", len(got))
	}

	_, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodCommentList,
		Params: mustJSON(proto.CommentListParams{IssueID: "NOPE-1"}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeNotFound {
		t.Fatalf("unknown issue: %v", rpcErr)
	}
}

func TestDependencyRPC_DirectionSelfDuplicateAndUnknown(t *testing.T) {
	h, rc, projID := issueListHandler(t)
	a := createIssueRPC(t, h, rc, projID, "blocked issue")
	b := createIssueRPC(t, h, rc, projID, "blocker issue")

	_, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyAdd,
		Params: mustJSON(proto.DependencyAddParams{
			BlockingIssueID: b.ID,
			BlockedIssueID:  a.ID,
		}),
	})
	if rpcErr != nil {
		t.Fatalf("dependency.add: %v", rpcErr)
	}

	listedA := listDepsRPC(t, h, rc, a.ID)
	if len(listedA.BlockedBy) != 1 || listedA.BlockedBy[0].ID != b.ID {
		t.Fatalf("A blocked_by = %+v, want B", listedA.BlockedBy)
	}
	if len(listedA.Blocking) != 0 {
		t.Fatalf("A blocking = %+v, want empty", listedA.Blocking)
	}
	listedB := listDepsRPC(t, h, rc, b.ID)
	if len(listedB.Blocking) != 1 || listedB.Blocking[0].ID != a.ID {
		t.Fatalf("B blocking = %+v, want A", listedB.Blocking)
	}
	if len(listedB.BlockedBy) != 0 {
		t.Fatalf("B blocked_by = %+v, want empty", listedB.BlockedBy)
	}

	_, rpcErr = h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyAdd,
		Params: mustJSON(proto.DependencyAddParams{
			BlockingIssueID: a.ID,
			BlockedIssueID:  a.ID,
		}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeValidation {
		t.Fatalf("self-dependency: %v", rpcErr)
	}

	_, rpcErr = h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyAdd,
		Params: mustJSON(proto.DependencyAddParams{
			BlockingIssueID: b.ID,
			BlockedIssueID:  a.ID,
		}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeConflict {
		t.Fatalf("duplicate edge: %v", rpcErr)
	}

	_, rpcErr = h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyAdd,
		Params: mustJSON(proto.DependencyAddParams{
			BlockingIssueID: b.ID,
			BlockedIssueID:  "missing",
		}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeNotFound {
		t.Fatalf("unknown issue: %v", rpcErr)
	}
}

func listCommentsRPC(t *testing.T, h *CoreHandler, rc proto.RequestContext, params proto.CommentListParams) proto.PageResponse[proto.IssueComment] {
	t.Helper()
	raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodCommentList,
		Params: mustJSON(params),
	})
	if rpcErr != nil {
		t.Fatalf("comment.list: %v", rpcErr)
	}
	var page proto.PageResponse[proto.IssueComment]
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func listDepsRPC(t *testing.T, h *CoreHandler, rc proto.RequestContext, issueID string) proto.DependencyListResult {
	t.Helper()
	raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyList,
		Params: mustJSON(proto.DependencyListParams{IssueID: issueID}),
	})
	if rpcErr != nil {
		t.Fatalf("dependency.list: %v", rpcErr)
	}
	var result proto.DependencyListResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
