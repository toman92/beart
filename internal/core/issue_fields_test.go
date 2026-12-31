package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func userRC(actorID string) proto.RequestContext {
	return proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Kind:         proto.ActorKindUser,
			Capabilities: proto.AllCapabilities(),
		},
	}
}

func TestIssueUpdateDueIterationLabelsAndClear(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "FLD")
	actorID := newTestActor(t, db.Writer)
	rc := userRC(actorID)

	createRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{ProjectID: projID, Title: "fields"}),
	})
	if rpcErr != nil {
		t.Fatalf("create: %v", rpcErr)
	}
	var issue proto.Issue
	if err := json.Unmarshal(createRaw, &issue); err != nil {
		t.Fatal(err)
	}

	iterRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIterationCreate,
		Params: mustJSON(proto.IterationCreateParams{ProjectID: projID, Name: "Sprint 14", StartDate: "2026-07-01", EndDate: "2026-07-14"}),
	})
	if rpcErr != nil {
		t.Fatalf("iteration: %v", rpcErr)
	}
	var iter proto.Iteration
	if err := json.Unmarshal(iterRaw, &iter); err != nil {
		t.Fatal(err)
	}

	due := "2026-08-01"
	updateRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueUpdate,
		Params: mustJSON(proto.IssueUpdateParams{
			IssueID:     issue.ID,
			DueDate:     &due,
			IterationID: &iter.ID,
			LabelNames:  []string{"bug"},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("update: %v", rpcErr)
	}
	var updated proto.Issue
	if err := json.Unmarshal(updateRaw, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.DueDate == nil || *updated.DueDate != due {
		t.Fatalf("due = %v", updated.DueDate)
	}
	if updated.IterationID == nil || *updated.IterationID != iter.ID {
		t.Fatalf("iteration = %v", updated.IterationID)
	}
	if len(updated.Labels) != 1 || updated.Labels[0].Name != "bug" {
		t.Fatalf("labels = %+v", updated.Labels)
	}

	empty := ""
	clearRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueUpdate,
		Params: mustJSON(proto.IssueUpdateParams{
			IssueID:     issue.ID,
			DueDate:     &empty,
			IterationID: &empty,
			Labels:      []string{},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("clear: %v", rpcErr)
	}
	var cleared proto.Issue
	if err := json.Unmarshal(clearRaw, &cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.DueDate != nil {
		t.Fatalf("due still set: %v", *cleared.DueDate)
	}
	if cleared.IterationID != nil {
		t.Fatalf("iteration still set: %v", *cleared.IterationID)
	}
	if len(cleared.Labels) != 0 {
		t.Fatalf("labels still set: %+v", cleared.Labels)
	}
}

func TestIssueUpdateRejectsBadDateAndUnknownIteration(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "BAD")
	actorID := newTestActor(t, db.Writer)
	rc := userRC(actorID)

	createRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{ProjectID: projID, Title: "bad"}),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var issue proto.Issue
	_ = json.Unmarshal(createRaw, &issue)

	bad := "2026-02-31"
	_, rpcErr = handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueUpdate,
		Params: mustJSON(proto.IssueUpdateParams{IssueID: issue.ID, DueDate: &bad}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeValidation {
		t.Fatalf("bad date: %v", rpcErr)
	}

	missing := "33333333-3333-7333-8333-333333333333"
	_, rpcErr = handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueUpdate,
		Params: mustJSON(proto.IssueUpdateParams{IssueID: issue.ID, IterationID: &missing}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeValidation {
		t.Fatalf("unknown iteration: %v", rpcErr)
	}
}

func TestIssueListAndGetIncludeDueLabelsIteration(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "LST")
	actorID := newTestActor(t, db.Writer)
	rc := userRC(actorID)

	iterRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIterationCreate,
		Params: mustJSON(proto.IterationCreateParams{ProjectID: projID, Name: "Sprint 1", StartDate: "2026-07-01", EndDate: "2026-07-14"}),
	})
	if rpcErr != nil {
		t.Fatalf("iteration: %v", rpcErr)
	}
	var iter proto.Iteration
	_ = json.Unmarshal(iterRaw, &iter)

	due := "2026-07-10"
	createRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{
			ProjectID:   projID,
			Title:       "listed",
			DueDate:     &due,
			IterationID: &iter.ID,
			LabelNames:  []string{"bug"},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("create: %v", rpcErr)
	}
	var created proto.Issue
	_ = json.Unmarshal(createRaw, &created)

	getRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueGet,
		Params: mustJSON(proto.IssueGetParams{IssueID: created.ID}),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var got proto.IssueGetResult
	_ = json.Unmarshal(getRaw, &got)
	if got.Issue.DueDate == nil || *got.Issue.DueDate != due {
		t.Fatalf("get due = %v", got.Issue.DueDate)
	}
	if got.Issue.IterationID == nil || *got.Issue.IterationID != iter.ID {
		t.Fatalf("get iteration = %v", got.Issue.IterationID)
	}
	if len(got.Issue.Labels) != 1 || len(got.Refs.Labels) != 1 {
		t.Fatalf("get labels issue=%d refs=%d", len(got.Issue.Labels), len(got.Refs.Labels))
	}

	listRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(proto.IssueListParams{PageRequest: proto.PageRequest{Filter: proto.Filter{ProjectID: projID}}}),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var page proto.PageResponse[*proto.Issue]
	_ = json.Unmarshal(listRaw, &page)
	if len(page.Items) != 1 {
		t.Fatalf("list items = %d", len(page.Items))
	}
	item := page.Items[0]
	if item.DueDate == nil || item.IterationID == nil || len(item.Labels) != 1 {
		t.Fatalf("list item due=%v iteration=%v labels=%d", item.DueDate, item.IterationID, len(item.Labels))
	}

	labelRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodLabelList,
		Params: mustJSON(proto.LabelListParams{ProjectID: "LST"}),
	})
	if rpcErr != nil {
		t.Fatalf("label list by identifier: %v", rpcErr)
	}
	var labels proto.PageResponse[*proto.Label]
	_ = json.Unmarshal(labelRaw, &labels)
	if len(labels.Items) == 0 {
		t.Fatal("label list by identifier returned no labels")
	}

	iterListRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIterationList,
		Params: mustJSON(proto.IterationListParams{ProjectID: "LST"}),
	})
	if rpcErr != nil {
		t.Fatalf("iteration list by identifier: %v", rpcErr)
	}
	var iters proto.PageResponse[*proto.Iteration]
	_ = json.Unmarshal(iterListRaw, &iters)
	if len(iters.Items) != 1 {
		t.Fatalf("iteration list = %d", len(iters.Items))
	}
}

func TestIssueRestoreAndDeletedList(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "RST")
	actorID := newTestActor(t, db.Writer)
	rc := userRC(actorID)

	createRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{ProjectID: projID, Title: "gone", LabelNames: []string{"bug"}}),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var issue proto.Issue
	_ = json.Unmarshal(createRaw, &issue)

	if _, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueDelete,
		Params: mustJSON(proto.IssueDeleteParams{IssueID: issue.ID}),
	}); rpcErr != nil {
		t.Fatal(rpcErr)
	}

	listRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(proto.IssueListParams{PageRequest: proto.PageRequest{Filter: proto.Filter{ProjectID: projID, Deleted: true}}}),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var page proto.PageResponse[*proto.Issue]
	_ = json.Unmarshal(listRaw, &page)
	found := false
	for _, item := range page.Items {
		if item.ID == issue.ID {
			found = true
			if item.DeletedAt == nil {
				t.Fatal("deleted issue missing deleted_at")
			}
		}
	}
	if !found {
		t.Fatal("deleted issue missing from filter.deleted=true list")
	}

	restoreRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueRestore,
		Params: mustJSON(proto.IssueRestoreParams{IssueID: issue.ID}),
	})
	if rpcErr != nil {
		t.Fatalf("restore: %v", rpcErr)
	}
	var restored proto.Issue
	_ = json.Unmarshal(restoreRaw, &restored)
	if restored.DeletedAt != nil {
		t.Fatal("restored issue still deleted")
	}
	if len(restored.Labels) != 1 {
		t.Fatalf("restored labels = %d", len(restored.Labels))
	}
}

func TestIssueUpdateVersionConflict(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()
	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "VER")
	actorID := newTestActor(t, db.Writer)
	rc := userRC(actorID)

	createRaw, _ := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{ProjectID: projID, Title: "ver"}),
	})
	var issue proto.Issue
	_ = json.Unmarshal(createRaw, &issue)

	due := "2026-07-01"
	_, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueUpdate,
		Params: mustJSON(proto.IssueUpdateParams{IssueID: issue.ID, DueDate: &due, ExpectedVersion: 99}),
	})
	if rpcErr == nil || rpcErr.Code != proto.CodeConflict {
		t.Fatalf("conflict = %v", rpcErr)
	}
}
