package core

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func newTestDB(t *testing.T) *DB {
	return newTestDBWithKey(t, nil)
}

func newTestDBWithKey(t *testing.T, key []byte) *DB {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := OpenDB(path, 2)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	migrations, err := loadMigrations("migrations")
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	for _, m := range migrations {
		if err := applyMigrationFromDir(db.Writer, m); err != nil {
			t.Fatalf("apply migration %d: %v", m.Version, err)
		}
		if _, err := db.Writer.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			t.Fatalf("set version: %v", err)
		}
	}
	hmacKey := key
	if hmacKey == nil {
		hmacKey = make([]byte, 32)
		rand.Read(hmacKey)
	}
	installID := NewUUIDv7()

	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatalf("begin txn: %v", err)
	}
	if err := CreateGenesis(tx, hmacKey, installID); err != nil {
		tx.Rollback()
		t.Fatalf("CreateGenesis: %v", err)
	}
	tx.Commit()

	return db
}

func TestUUIDv7(t *testing.T) {
	ids := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := NewUUIDv7()
		if len(id) != 36 {
			t.Fatalf("expected 36 chars, got %d: %s", len(id), id)
		}
		parts := strings.Split(id, "-")
		if len(parts) != 5 {
			t.Fatalf("expected 5 parts, got %d: %s", len(parts), id)
		}
		if id[14] != '7' {
			t.Fatalf("expected version 7, got %c in %s", id[14], id)
		}
		if ids[id] {
			t.Fatalf("duplicate id: %s", id)
		}
		ids[id] = true
	}
}

func TestNowMS(t *testing.T) {
	ts := NowMS()
	if !strings.HasSuffix(ts, "Z") {
		t.Fatalf("expected Z suffix, got %s", ts)
	}
	if len(ts) != 24 {
		t.Fatalf("expected 24 chars (ISO-8601 ms), got %d: %s", len(ts), ts)
	}
}

func TestStateMachine(t *testing.T) {
	states := []string{proto.StateBacklog, proto.StateTodo, proto.StateInProgress, proto.StateReview, proto.StateDone}
	for _, from := range states {
		for _, to := range states {
			rpcErr := ValidateStateTransition(from, to, true)

			if from == to {
				if rpcErr != nil {
					t.Errorf("expected nil for %s->%s, got %v", from, to, rpcErr)
				}
				continue
			}
			if from == proto.StateDone && to == proto.StateBacklog {
				if rpcErr == nil {
					t.Errorf("expected error for done->backlog (forbidden)")
				}
				continue
			}
			if rpcErr != nil {
				t.Errorf("unexpected error for %s->%s: %v", from, to, rpcErr)
			}
		}
	}

	rpcErr := ValidateStateTransition(proto.StateDone, proto.StateBacklog, false)
	if rpcErr != nil {
		t.Errorf("expected nil for done->backlog when not forbidden, got %v", rpcErr)
	}

	rpcErr = ValidateStateTransition("invalid", proto.StateDone, true)
	if rpcErr == nil {
		t.Errorf("expected error for invalid from state")
	}

	rpcErr = ValidateStateTransition(proto.StateBacklog, "invalid", true)
	if rpcErr == nil {
		t.Errorf("expected error for invalid to state")
	}
}

func TestNeedsBlockerCheck(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{proto.StateBacklog, proto.StateBacklog, false},
		{proto.StateBacklog, proto.StateTodo, false},
		{proto.StateBacklog, proto.StateInProgress, true},
		{proto.StateBacklog, proto.StateReview, true},
		{proto.StateBacklog, proto.StateDone, true},
		{proto.StateTodo, proto.StateBacklog, false},
		{proto.StateInProgress, proto.StateDone, true},
		{proto.StateReview, proto.StateDone, true},
		{proto.StateDone, proto.StateInProgress, false},
		{proto.StateDone, proto.StateBacklog, false},
	}
	for _, c := range cases {
		got := NeedsBlockerCheck(c.from, c.to)
		if got != c.want {
			t.Errorf("NeedsBlockerCheck(%s, %s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestCycleDetection(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()

	projID := newTestProject(t, db.Writer, store, "TST")

	issue1 := createTestIssue(t, db.Writer, store, projID, "TST-1", "Issue 1")
	issue2 := createTestIssue(t, db.Writer, store, projID, "TST-2", "Issue 2")
	issue3 := createTestIssue(t, db.Writer, store, projID, "TST-3", "Issue 3")

	store.AddDependency(db.Writer, issue1, issue2)
	store.AddDependency(db.Writer, issue2, issue3)

	wouldCycle, _, err := CheckCycle(db.Writer, issue3, issue1, DefaultDepthCap)
	if err != nil {
		t.Fatalf("CheckCycle: %v", err)
	}
	if !wouldCycle {
		t.Error("expected cycle detected (issue3->issue1)")
	}

	wouldCycle, _, err = CheckCycle(db.Writer, issue1, issue3, DefaultDepthCap)
	if err != nil {
		t.Fatalf("CheckCycle: %v", err)
	}
	if wouldCycle {
		t.Error("expected no cycle (issue1->issue3)")
	}

	store.RemoveDependency(db.Writer, issue1, issue2)

	wouldCycle, _, err = CheckCycle(db.Writer, issue3, issue1, DefaultDepthCap)
	if err != nil {
		t.Fatalf("CheckCycle: %v", err)
	}
	if wouldCycle {
		t.Error("expected no cycle after removing edge")
	}
}

func TestCycleDepthCap(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")

	numIssues := 10
	issues := make([]string, numIssues)
	for i := 0; i < numIssues; i++ {
		id := NewUUIDv7()
		issues[i] = id
		seq := i + 1
		issue := &proto.Issue{
			ID: id, ProjectID: projID, SequenceNumber: seq,
			IssueKey: fmt.Sprintf("TST-%d", seq), Title: fmt.Sprintf("Issue %d", i),
			State: proto.StateBacklog, Priority: proto.PriorityMedium,
			Version: 1, CreatedAt: NowMS(), UpdatedAt: NowMS(),
		}
		store.CreateIssue(db.Writer, issue)
	}

	for i := 0; i < numIssues-1; i++ {
		store.AddDependency(db.Writer, issues[i], issues[i+1])
	}

	wouldCycle, d, err := CheckCycle(db.Writer, issues[9], issues[0], 5)
	if err == nil {
		t.Error("expected depth cap error")
	}
	if d >= 5 {
		t.Logf("depth cap triggered at depth %d", d)
	}
	_ = wouldCycle
}

func TestAuditChain(t *testing.T) {
	hmacKey := make([]byte, 32)
	rand.Read(hmacKey)
	db := newTestDBWithKey(t, hmacKey)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")
	actorID := newTestActor(t, db.Writer)

	tx, _ := db.Writer.Begin()
	now2 := NowMS()
	issueID := NewUUIDv7()
	issue := &proto.Issue{
		ID: issueID, ProjectID: projID, SequenceNumber: 1,
		IssueKey: "TST-1", Title: "Test Issue",
		State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now2, UpdatedAt: now2,
	}
	store.CreateIssue(tx, issue)

	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &issueID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "create",
		CreatedAt: now2,
	}
	_, err := AppendActivity(tx, hmacKey, act)
	if err != nil {
		tx.Rollback()
		t.Fatalf("AppendActivity: %v", err)
	}
	tx.Commit()

	ch, _ := store.GetChainHead(db.Writer)
	if ch.LastHash == "" {
		t.Fatal("expected chain head to update after append")
	}

	result, err := VerifyChain(db.Writer, hmacKey)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !result.Ok {
		t.Fatalf("expected clean chain, got broken: first_broken=%v, count=%d",
			result.FirstBrokenActivityID, result.BrokenCount)
	}
	if result.VerifiedCount < 2 {
		t.Fatalf("expected at least 2 activities (genesis + create), got %d", result.VerifiedCount)
	}

	db.Writer.Exec("UPDATE activities SET current_hash = 'tampered' WHERE id NOT IN (SELECT last_activity_id FROM chain_meta)")

	result, err = VerifyChain(db.Writer, hmacKey)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if result.Ok {
		t.Fatal("expected broken chain after tampering")
	}
	if result.BrokenCount == 0 {
		t.Fatal("expected at least 1 broken link")
	}
}

func TestSequenceAllocation(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")

	prevSeq := 0
	for i := 0; i < 5; i++ {
		seq, key, err := store.AssignSequence(db.Writer, projID)
		if err != nil {
			t.Fatalf("AssignSequence: %v", err)
		}
		if seq <= prevSeq {
			t.Fatalf("sequence went backward: %d <= %d", seq, prevSeq)
		}
		if key != fmt.Sprintf("TST-%d", seq) {
			t.Fatalf("unexpected key: %s, want TST-%d", key, seq)
		}
		issue := &proto.Issue{
			ID: NewUUIDv7(), ProjectID: projID, SequenceNumber: seq,
			IssueKey: key, Title: fmt.Sprintf("Issue %d", i),
			State: proto.StateBacklog, Priority: proto.PriorityMedium,
			Version: 1, CreatedAt: NowMS(), UpdatedAt: NowMS(),
		}
		store.CreateIssue(db.Writer, issue)
		prevSeq = seq
	}

	store.SoftDeleteIssue(db.Writer, "nonexistent", "test")

	seq, _, err := store.AssignSequence(db.Writer, projID)
	if err != nil {
		t.Fatalf("AssignSequence after soft-delete: %v", err)
	}
	if seq <= prevSeq {
		t.Fatalf("expected gap-tolerant, got %d (should be > %d)", seq, prevSeq)
	}
}

func TestRollups(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()

	store := NewStore()
	projID := newTestProject(t, db.Writer, store, "TST")

	now2 := NowMS()
	parentID := NewUUIDv7()
	parent := &proto.Issue{
		ID: parentID, ProjectID: projID, SequenceNumber: 1,
		IssueKey: "TST-1", Title: "Parent Issue",
		State: proto.StateTodo, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now2, UpdatedAt: now2,
	}
	store.CreateIssue(db.Writer, parent)

	child1ID := NewUUIDv7()
	child1 := &proto.Issue{
		ID: child1ID, ProjectID: projID, ParentID: &parentID,
		SequenceNumber: 2, IssueKey: "TST-2", Title: "Child 1",
		State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now2, UpdatedAt: now2,
	}
	store.CreateIssue(db.Writer, child1)

	child2ID := NewUUIDv7()
	child2 := &proto.Issue{
		ID: child2ID, ProjectID: projID, ParentID: &parentID,
		SequenceNumber: 3, IssueKey: "TST-3", Title: "Child 2",
		State: proto.StateDone, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now2, UpdatedAt: now2,
	}
	store.CreateIssue(db.Writer, child2)

	actorID := newTestActor(t, db.Writer)
	tx, _ := db.Writer.Begin()
	hmacKey := make([]byte, 32)
	rand.Read(hmacKey)
	engine := NewRollupEngine(RollupConfig{MaxNestingDepth: 10})

	store.UpdateIssueState(tx, child1ID, proto.StateDone, 0)
	if err := engine.UpwardRollup(tx, child1ID, actorID, store, hmacKey); err != nil {
		tx.Rollback()
		t.Fatalf("UpwardRollup: %v", err)
	}

	parentState, _ := store.GetIssueState(tx, parentID)
	if parentState != proto.StateReview {
		t.Fatalf("expected parent to be review, got %s", parentState)
	}

	tx.Rollback()

	tx, _ = db.Writer.Begin()
	store.UpdateIssueState(tx, parentID, proto.StateDone, 0)
	store.UpdateIssueState(tx, child2ID, proto.StateBacklog, 0)
	if err := engine.DownwardReopen(tx, child2ID, actorID, store, hmacKey); err != nil {
		tx.Rollback()
		t.Fatalf("DownwardReopen: %v", err)
	}
	parentState, _ = store.GetIssueState(tx, parentID)
	if parentState != proto.StateInProgress {
		t.Fatalf("expected parent to be in_progress after reopen, got %s", parentState)
	}
	tx.Rollback()

	tx, _ = db.Writer.Begin()
	child3ID := NewUUIDv7()
	child3 := &proto.Issue{
		ID: child3ID, ProjectID: projID, ParentID: &parentID,
		SequenceNumber: 4, IssueKey: "TST-4", Title: "Child 3",
		State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: NowMS(), UpdatedAt: NowMS(),
	}
	store.CreateIssue(tx, child3)

	store.UpdateIssueState(tx, parentID, proto.StateInProgress, 0)
	if err := engine.DownwardStart(tx, parentID, actorID, store, hmacKey); err != nil {
		tx.Rollback()
		t.Fatalf("DownwardStart: %v", err)
	}
	childState, _ := store.GetIssueState(tx, child3ID)
	if childState != proto.StateInProgress {
		t.Fatalf("expected backlog child to become in_progress, got %s", childState)
	}
	tx.Rollback()
}

func createTestIssue(t *testing.T, db *sql.DB, store *Store, projectID, key, title string) string {
	t.Helper()
	id := NewUUIDv7()
	now := NowMS()
	seq, _, _ := store.AssignSequence(db, projectID)
	issue := &proto.Issue{
		ID: id, ProjectID: projectID, SequenceNumber: seq,
		IssueKey: key, Title: title,
		State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateIssue(db, issue); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	return id
}

func TestCanonicalJSON(t *testing.T) {
	now := NowMS()
	oldVal := "backlog"
	newVal := "in_progress"
	act := &canonicalActivity{
		ID:           "01916d52-3e8a-7e2a-bc4f-9a2b1c3d4e5f",
		IssueID:      strPtr("01916d52-3e8a-7e2a-bc4f-9a2b1c3d4e5f"),
		ActorID:      "actor-1",
		Scope:        "issue",
		EventType:    "update_state",
		FieldChanged: "state",
		OldValue:     &oldVal,
		NewValue:     &newVal,
		CreatedAt:    now,
	}
	canon, err := canonicalJSON(act)
	if err != nil {
		t.Fatalf("canonicalJSON: %v", err)
	}
	if !strings.Contains(canon, `"id":"01916d52-3e8a-7e2a-bc4f-9a2b1c3d4e5f"`) {
		t.Errorf("canonical JSON missing id field: %s", canon)
	}
	if strings.Contains(canon, " ") {
		t.Errorf("canonical JSON should have no whitespace: %s", canon)
	}
	if strings.Contains(canon, "\n") {
		t.Errorf("canonical JSON should have no newlines: %s", canon)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(canon), &result); err != nil {
		t.Fatalf("canonical JSON not valid JSON: %v", err)
	}
}

func TestHMACDeterminism(t *testing.T) {
	key := []byte("test-key-32-bytes-long-for-testing")
	prevHash := "abc123"
	canon := `{"id":"test","issue_id":null,"actor_id":"a","scope":"issue","event_type":"create","field_changed":"","old_value":null,"new_value":null,"created_at":"2026-06-20T19:21:54.123Z"}`

	h1 := computeHMAC(key, prevHash, canon)
	h2 := computeHMAC(key, prevHash, canon)
	if h1 != h2 {
		t.Fatal("HMAC not deterministic")
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(h1))
	}
}

func TestIssueGetResult(t *testing.T) {
	r := proto.IssueGetResult{
		Issue: &proto.Issue{
			ID: "i1", ProjectID: "p1", SequenceNumber: 1,
			IssueKey: "TST-1", Title: "test",
			State: "backlog", Version: 1,
			CreatedAt: "now", UpdatedAt: "now",
		},
		Refs: proto.IssueRefs{
			Children:   []*proto.Issue{},
			ChildCount: 0,
		},
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("Marshal IssueGetResult: %v", err)
	}
	var unmarshalled proto.IssueGetResult
	if err := json.Unmarshal(data, &unmarshalled); err != nil {
		t.Fatalf("Unmarshal IssueGetResult: %v", err)
	}
	if unmarshalled.Issue.ID != "i1" {
		t.Fatalf("expected i1, got %s", unmarshalled.Issue.ID)
	}
}

func TestHMACKeyGeneration(t *testing.T) {
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	rand.Read(key1)
	rand.Read(key2)

	h1 := sha256.Sum256(key1)
	h2 := sha256.Sum256(key2)

	if string(h1[:]) == string(h2[:]) {
		t.Fatal("two random keys should produce different hashes")
	}
}

func newTestProject(t *testing.T, db *sql.DB, store *Store, identifier string) string {
	t.Helper()
	id := NewUUIDv7()
	now := NowMS()
	project := &proto.Project{
		ID:                 id,
		Name:               "Test " + identifier,
		Identifier:         identifier,
		Description:        "",
		AutoCompleteParent: "review",
		AutoReopenParent:   true,
		Version:            1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := store.CreateProject(db, project); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	return id
}

func newTestActor(t *testing.T, db *sql.DB) string {
	t.Helper()
	id := NewUUIDv7()
	now := NowMS()
	tokenHash := fmt.Sprintf("%x", sha256.Sum256([]byte(id)))
	_, err := db.Exec(
		"INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at) VALUES (?, ?, 'user', ?, '{}', 1, ?, ?)",
		id, "test-actor", tokenHash, now, now,
	)
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	return id
}

func TestListActivitiesNullPrevHash(t *testing.T) {
	db := newTestDB(t)
	store := NewStore()
	actorID := newTestActor(t, db.Writer)
	now := NowMS()

	// Push chain_genesis (NULL prev_hash) off page 1.
	for i := 0; i < 55; i++ {
		id := NewUUIDv7()
		_, err := db.Writer.Exec(
			`INSERT INTO activities (id, issue_id, actor_id, scope, event_type, field_changed, created_at, prev_hash, current_hash)
			 VALUES (?, NULL, ?, 'system', 'create_label', '', ?, 'prev', 'hash')`,
			id, actorID, timeAdd(now, i+1),
		)
		if err != nil {
			t.Fatalf("insert activity %d: %v", i, err)
		}
	}

	page1, err := store.ListActivities(db.Writer, "", 50, "")
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) < 51 {
		t.Fatalf("page1 len=%d, want limit+1", len(page1))
	}
	cursor := page1[49].ID

	page2, err := store.ListActivities(db.Writer, "", 50, cursor)
	if err != nil {
		t.Fatalf("page2 (includes genesis NULL prev_hash): %v", err)
	}
	if len(page2) == 0 {
		t.Fatal("page2 empty")
	}
}
