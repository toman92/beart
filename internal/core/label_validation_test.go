package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestIssueCreate_InvalidLabelID(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	rollup := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})
	w := NewWriter(db.Writer, store, rollup, make([]byte, 32))
	w.Start()

	handler := NewCoreHandler(db, store, NewSearchEngine(), w, make([]byte, 32))

	projID := newTestProject(t, db.Writer, store, "TST")
	actorID := newTestActor(t, db.Writer)

	params, err := json.Marshal(proto.IssueCreateParams{
		ProjectID: projID,
		Title:     "Test issue",
		Labels:    []string{"tui", "not-a-uuid"},
	})
	if err != nil {
		t.Fatal(err)
	}

	req := proto.Request{
		Method: proto.MethodIssueCreate,
		Params: params,
	}
	rc := proto.RequestContext{
		Actor: proto.Actor{
			ID:           actorID,
			Capabilities: proto.DefaultAgentCapabilities(),
		},
	}

	_, rpcErr := handler.Handle(context.Background(), rc, req)
	if rpcErr == nil {
		t.Fatal("expected validation error")
	}
	if rpcErr.Code != proto.CodeValidation {
		t.Fatalf("code = %d, want validation (%d): %v", rpcErr.Code, proto.CodeValidation, rpcErr)
	}
}
