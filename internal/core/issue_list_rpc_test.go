package core

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func issueListHandler(t *testing.T) (*CoreHandler, proto.RequestContext, string) {
	t.Helper()
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}
	projID := newTestProject(t, db.Writer, store, "LST")
	return handler, rc, projID
}

func createIssueRPC(t *testing.T, h *CoreHandler, rc proto.RequestContext, projectID, title string) proto.Issue {
	t.Helper()
	raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{ProjectID: projectID, Title: title}),
	})
	if rpcErr != nil {
		t.Fatalf("create issue: %v", rpcErr)
	}
	var issue proto.Issue
	if err := json.Unmarshal(raw, &issue); err != nil {
		t.Fatal(err)
	}
	return issue
}

func listIssuesRPC(t *testing.T, h *CoreHandler, rc proto.RequestContext, params proto.IssueListParams) proto.PageResponse[proto.Issue] {
	t.Helper()
	raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(params),
	})
	if rpcErr != nil {
		t.Fatalf("issue.list: %v", rpcErr)
	}
	var page proto.PageResponse[proto.Issue]
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func TestIssueListRPC_PaginationCursor(t *testing.T) {
	h, rc, projID := issueListHandler(t)
	for i := 0; i < 5; i++ {
		createIssueRPC(t, h, rc, projID, fmt.Sprintf("page %d", i))
	}

	page1 := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{Limit: 2, Filter: proto.Filter{ProjectID: projID}},
	})
	if len(page1.Items) != 2 {
		t.Fatalf("page1 len %d, want 2", len(page1.Items))
	}
	if page1.NextCursor == "" {
		t.Fatal("page1 missing next_cursor")
	}

	page2 := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{Limit: 2, Cursor: page1.NextCursor, Filter: proto.Filter{ProjectID: projID}},
	})
	if len(page2.Items) != 2 {
		t.Fatalf("page2 len %d, want 2", len(page2.Items))
	}
	if page2.Items[0].ID == page1.Items[0].ID || page2.Items[0].ID == page1.Items[1].ID {
		t.Fatal("page2 overlapped page1")
	}

	page3 := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{Limit: 2, Cursor: page2.NextCursor, Filter: proto.Filter{ProjectID: projID}},
	})
	if len(page3.Items) != 1 {
		t.Fatalf("page3 len %d, want 1", len(page3.Items))
	}
	if page3.NextCursor != "" {
		t.Fatalf("last page next_cursor = %q, want empty", page3.NextCursor)
	}
}

func TestIssueListRPC_SortFields(t *testing.T) {
	h, rc, projID := issueListHandler(t)
	createIssueRPC(t, h, rc, projID, "alpha")
	createIssueRPC(t, h, rc, projID, "beta")

	for _, sort := range proto.IssueListSortFields {
		page := listIssuesRPC(t, h, rc, proto.IssueListParams{
			PageRequest: proto.PageRequest{
				Limit:  50,
				Sort:   sort,
				Order:  "asc",
				Filter: proto.Filter{ProjectID: projID},
			},
		})
		if len(page.Items) != 2 {
			t.Fatalf("sort %s: got %d items, want 2", sort, len(page.Items))
		}
	}

	desc := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  50,
			Sort:   proto.IssueSortSequenceNumber,
			Order:  "desc",
			Filter: proto.Filter{ProjectID: projID},
		},
	})
	if desc.Items[0].SequenceNumber < desc.Items[1].SequenceNumber {
		t.Fatalf("sequence_number desc: got %d then %d", desc.Items[0].SequenceNumber, desc.Items[1].SequenceNumber)
	}
}

func TestIssueListRPC_DefaultSortUnchanged(t *testing.T) {
	h, rc, projID := issueListHandler(t)
	first := createIssueRPC(t, h, rc, projID, "older")
	second := createIssueRPC(t, h, rc, projID, "newer")

	page := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{Limit: 50, Filter: proto.Filter{ProjectID: projID}},
	})
	if len(page.Items) != 2 {
		t.Fatalf("got %d items, want 2", len(page.Items))
	}
	// Default remains updated_at DESC (then sequence_number DESC).
	if page.Items[0].ID != second.ID || page.Items[1].ID != first.ID {
		t.Fatalf("default order = [%s, %s], want newer then older", page.Items[0].Title, page.Items[1].Title)
	}
}

func TestIssueListRPC_UnknownSortAndOrder(t *testing.T) {
	h, rc, _ := issueListHandler(t)

	_, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(proto.IssueListParams{
			PageRequest: proto.PageRequest{Sort: "title"},
		}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeValidation {
		t.Fatalf("unknown sort: got %v, want validation error", rpcErr)
	}

	_, rpcErr = h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(proto.IssueListParams{
			PageRequest: proto.PageRequest{Order: "up"},
		}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeValidation {
		t.Fatalf("unknown order: got %v, want validation error", rpcErr)
	}
}
