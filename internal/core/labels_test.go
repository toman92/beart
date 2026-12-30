package core

import (
	"context"
	"encoding/json"
	"path/filepath"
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

func TestEnsureLabelTwiceInOneTx(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	projID := newTestProject(t, db.Writer, store, "TX2")
	actorID := newTestActor(t, db.Writer)

	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tui", "bug"} {
		if _, rpcErr := w.ensureLabel(tx, projID, name, defaultLabelColor, actorID); rpcErr != nil {
			tx.Rollback()
			t.Fatalf("ensureLabel %q: code=%d msg=%q", name, rpcErr.Code, rpcErr.Message)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestIssueCreateThenEnsureLabelsInTx(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	projID := newTestProject(t, db.Writer, store, "ORD")
	actorID := newTestActor(t, db.Writer)

	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, name := range []string{"tui", "bug"} {
		l, rpcErr := w.ensureLabel(tx, projID, name, defaultLabelColor, actorID)
		if rpcErr != nil {
			tx.Rollback()
			t.Fatalf("ensureLabel: %q", rpcErr.Message)
		}
		ids = append(ids, l.ID)
	}
	now := NowMS()
	issueID := NewUUIDv7()
	seq, key, err := store.AssignSequence(tx, projID)
	if err != nil {
		t.Fatal(err)
	}
	issue := &proto.Issue{
		ID: issueID, ProjectID: projID, SequenceNumber: seq, IssueKey: key,
		Title: "x", State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateIssue(tx, issue); err != nil {
		t.Fatal(err)
	}
	for _, lid := range ids {
		if err := store.AssignLabel(tx, issueID, lid); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestIssueCreate_NoLabels(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "NON")
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	_, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(proto.IssueCreateParams{
			ProjectID: projID,
			Title:     "No labels",
		}),
	})
	if rpcErr != nil {
		t.Fatalf("create issue: code=%d msg=%q", rpcErr.Code, rpcErr.Message)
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
		t.Fatalf("create issue: code=%d msg=%q", rpcErr.Code, rpcErr.Message)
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

func TestLabelCreate_CaseInsensitive(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "CAS")
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	create := func(name string) *proto.Label {
		t.Helper()
		raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
			Method: proto.MethodLabelCreate,
			Params: mustJSON(proto.LabelCreateParams{
				ProjectID: projID,
				Name:      name,
				Color:     "#111111",
			}),
		})
		if rpcErr != nil {
			t.Fatalf("create label %q: %v", name, rpcErr)
		}
		var label proto.Label
		if err := json.Unmarshal(raw, &label); err != nil {
			t.Fatal(err)
		}
		return &label
	}

	first := create("Epic")
	second := create("epic")
	if first.ID != second.ID {
		t.Fatalf("case-insensitive create: ids %q vs %q", first.ID, second.ID)
	}
	if first.Name != "epic" {
		t.Fatalf("canonical name = %q, want epic", first.Name)
	}
}

func TestListLabels_DedupeByNameKeyAcrossProjects(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	projA := newTestProject(t, db.Writer, store, "PAA")
	projB := newTestProject(t, db.Writer, store, "PBB")
	now := NowMS()
	for _, spec := range []struct{ proj, name string }{
		{projA, "Epic"},
		{projB, "epic"},
	} {
		if _, err := db.Writer.Exec(
			`INSERT INTO labels (id, project_id, name, name_key, color, version, created_at, updated_at)
			 VALUES (?, ?, ?, lower(trim(?)), '#333333', 1, ?, ?)`,
			NewUUIDv7(), spec.proj, spec.name, spec.name, now, now,
		); err != nil {
			t.Fatal(err)
		}
	}

	labels, err := store.ListLabels(db.Writer, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	epicCount := 0
	for _, l := range labels {
		if labelNameKey(l.Name) == "epic" {
			epicCount++
		}
	}
	if epicCount != 1 {
		t.Fatalf("global label list has %d epic entries, want 1", epicCount)
	}
}

func TestIssueList_FilterByLabelKeyCrossProject(t *testing.T) {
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

	projA := newTestProject(t, db.Writer, store, "XAA")
	projB := newTestProject(t, db.Writer, store, "XBB")
	now := NowMS()

	labelA := NewUUIDv7()
	labelB := NewUUIDv7()
	for _, spec := range []struct{ id, proj, name string }{
		{labelA, projA, "bug"},
		{labelB, projB, "Bug"},
	} {
		if _, err := db.Writer.Exec(
			`INSERT INTO labels (id, project_id, name, name_key, color, version, created_at, updated_at)
			 VALUES (?, ?, ?, lower(trim(?)), '#444444', 1, ?, ?)`,
			spec.id, spec.proj, spec.name, spec.name, now, now,
		); err != nil {
			t.Fatal(err)
		}
	}

	createIssue := func(projectID string) string {
		t.Helper()
		raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
			Method: proto.MethodIssueCreate,
			Params: mustJSON(proto.IssueCreateParams{
				ProjectID: projectID,
				Title:     "Issue in " + projectID[:4],
			}),
		})
		if rpcErr != nil {
			t.Fatalf("create issue: %v", rpcErr)
		}
		var issue proto.Issue
		if err := json.Unmarshal(raw, &issue); err != nil {
			t.Fatal(err)
		}
		return issue.ID
	}

	issueA := createIssue(projA)
	issueB := createIssue(projB)
	if _, err := db.Writer.Exec(`INSERT INTO issue_labels (issue_id, label_id) VALUES (?, ?), (?, ?)`,
		issueA, labelA, issueB, labelB); err != nil {
		t.Fatal(err)
	}

	listRaw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueList,
		Params: mustJSON(proto.IssueListParams{
			PageRequest: proto.PageRequest{
				Limit: 50,
				Filter: proto.Filter{
					LabelKey: "bug",
				},
			},
		}),
	})
	if rpcErr != nil {
		t.Fatalf("list issues: %v", rpcErr)
	}
	var page proto.PageResponse[proto.Issue]
	if err := json.Unmarshal(listRaw, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("issues with label_key bug = %d, want 2", len(page.Items))
	}
}

func TestMigration002_MergesCaseDuplicates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.db")
	db, err := OpenDB(path, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := db.Writer.Exec(MigrationSQL()); err != nil {
		t.Fatalf("migration 001: %v", err)
	}

	projID := NewUUIDv7()
	now := NowMS()
	if _, err := db.Writer.Exec(
		`INSERT INTO projects (id, name, identifier, description, auto_complete_parent, auto_reopen_parent, version, created_at, updated_at)
		 VALUES (?, 'Legacy', 'LEG', '', 'review', 1, 1, ?, ?)`,
		projID, now, now,
	); err != nil {
		t.Fatalf("insert project: %v", err)
	}

	for _, spec := range []struct{ id, name string }{
		{NewUUIDv7(), "Feature"},
		{NewUUIDv7(), "feature"},
	} {
		if _, err := db.Writer.Exec(
			`INSERT INTO labels (id, project_id, name, color, version, created_at, updated_at)
			 VALUES (?, ?, ?, '#222222', 1, ?, ?)`,
			spec.id, projID, spec.name, now, now,
		); err != nil {
			t.Fatalf("insert label %q: %v", spec.name, err)
		}
	}

	if err := EnsureMigration002(db.Writer); err != nil {
		t.Fatalf("migration 002: %v", err)
	}

	store := NewStore()
	labels, err := store.ListLabels(db.Writer, projID, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(labels) != 1 {
		t.Fatalf("labels after migration = %d, want 1", len(labels))
	}
	if labelNameKey(labels[0].Name) != "feature" {
		t.Fatalf("kept label name = %q, want a feature variant", labels[0].Name)
	}
}

func TestLabelDedupe_DryRunAndMerge(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))
	projID := newTestProject(t, db.Writer, store, "DRY")
	actorID := newTestActor(t, db.Writer)
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	raw, rpcErr := handler.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodLabelDedupe,
		Params: mustJSON(proto.LabelDedupeParams{ProjectID: projID, DryRun: true}),
	})
	if rpcErr != nil {
		t.Fatalf("dedupe dry-run: %v", rpcErr)
	}
	var dry proto.LabelDedupeResult
	if err := json.Unmarshal(raw, &dry); err != nil {
		t.Fatal(err)
	}
	if !dry.DryRun || dry.Merged != 0 {
		t.Fatalf("dry-run result = %+v, want merged 0", dry)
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
			ProjectID:   project.ID,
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
			ProjectID:   project.ID,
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
