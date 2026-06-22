package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestLabelCreate_Idempotent(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "LBL")
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	create := func(name string) *proto.Label {
		t.Helper()
		params, err := json.Marshal(proto.LabelCreateParams{
			ProjectID: projID,
			Name:      name,
			Color:     "#ff0000",
		})
		if err != nil {
			t.Fatal(err)
		}
		raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
			Method: proto.MethodLabelCreate,
			Params: params,
		})
		if rpcErr != nil {
			t.Fatalf("create label: %v", rpcErr)
		}
		var label proto.Label
		if err := json.Unmarshal(raw, &label); err != nil {
			t.Fatal(err)
		}
		return &label
	}

	first := create("bug")
	second := create("bug")
	if first.ID != second.ID {
		t.Fatalf("idempotent create: got ids %q and %q", first.ID, second.ID)
	}
	if second.Name != "bug" {
		t.Fatalf("name = %q, want bug", second.Name)
	}
}

func TestIssueCreate_LabelNames(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "LNM")
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	params, err := json.Marshal(proto.IssueCreateParams{
		ProjectID:  projID,
		Title:      "Label by name",
		LabelNames: []string{"tui", "bug"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: params,
	})
	if rpcErr != nil {
		t.Fatalf("create issue: %v", rpcErr)
	}
	var issue proto.Issue
	if err := json.Unmarshal(raw, &issue); err != nil {
		t.Fatal(err)
	}

	getRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueGet,
		Params: mustJSON(proto.IssueGetParams{IssueID: issue.ID}),
	})
	if rpcErr != nil {
		t.Fatalf("get issue: %v", rpcErr)
	}
	var got proto.IssueGetResult
	if err := json.Unmarshal(getRaw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Refs.Labels) != 2 {
		t.Fatalf("labels = %d, want 2", len(got.Refs.Labels))
	}
	names := map[string]bool{}
	for _, l := range got.Refs.Labels {
		names[l.Name] = true
	}
	if !names["tui"] || !names["bug"] {
		t.Fatalf("labels = %v, want tui and bug", names)
	}
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func TestProjectCreate_SeedsDefaultLabels(t *testing.T) {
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

	raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodProjectCreate,
		Params: mustJSON(proto.ProjectCreateParams{
			Name:       "Seeded",
			Identifier: "SED",
		}),
	})
	if rpcErr != nil {
		t.Fatalf("create project: %v", rpcErr)
	}
	var project proto.Project
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}

	listRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodLabelList,
		Params: mustJSON(proto.LabelListParams{
			ProjectID: project.ID,
			PageRequest: proto.PageRequest{Limit: 50},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("list labels: %v", rpcErr)
	}
	var page proto.PageResponse[proto.Label]
	if err := json.Unmarshal(listRaw, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != len(defaultProjectLabels) {
		t.Fatalf("labels = %d, want %d", len(page.Items), len(defaultProjectLabels))
	}
}

func TestProjectCreate_SkipSeedLabels(t *testing.T) {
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

	seed := false
	raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodProjectCreate,
		Params: mustJSON(proto.ProjectCreateParams{
			Name:       "Bare",
			Identifier: "BAR",
			SeedLabels: &seed,
		}),
	})
	if rpcErr != nil {
		t.Fatalf("create project: %v", rpcErr)
	}
	var project proto.Project
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}

	listRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodLabelList,
		Params: mustJSON(proto.LabelListParams{
			ProjectID: project.ID,
			PageRequest: proto.PageRequest{Limit: 50},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("list labels: %v", rpcErr)
	}
	var page proto.PageResponse[proto.Label]
	if err := json.Unmarshal(listRaw, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("labels = %d, want 0", len(page.Items))
	}
}
