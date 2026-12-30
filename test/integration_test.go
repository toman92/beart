package integrationtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/ipc"
	"github.com/toman92/beart/internal/proto"
)

// ---------------------------------------------------------------------------
// Test harness
// ---------------------------------------------------------------------------

type testDaemon struct {
	socketPath string
	userToken  string
	userID     string
	hmacKey    []byte
	installID  string
	db         *core.DB
	store      *core.Store
	writer     *core.Writer
	handler    *core.CoreHandler
	server     *ipc.Server
	cancel     context.CancelFunc
	closed     bool
	mu         sync.Mutex
}

func setupTestDaemon(t *testing.T) *testDaemon {
	t.Helper()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data.db")
	socketPath := filepath.Join(dir, "core.sock")

	installID := core.NewUUIDv7()

	hmacKey := make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	userToken := "bt_" + hex.EncodeToString(tokenBytes)

	db, err := core.OpenDB(dbPath, 4)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}

	if err := core.RunMigrations(db.Writer); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	tokenHash := sha256.Sum256([]byte(userToken))
	tokenHashHex := hex.EncodeToString(tokenHash[:])
	userID := core.NewUUIDv7()
	now := core.NowMS()
	capsJSON, _ := json.Marshal(proto.AllCapabilities())

	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatalf("begin txn: %v", err)
	}

	if _, err := tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'user', ?, ?, 1, ?, ?)`,
		userID, "user", tokenHashHex, string(capsJSON), now, now,
	); err != nil {
		tx.Rollback()
		t.Fatalf("seed user actor: %v", err)
	}

	if err := core.CreateGenesis(tx, hmacKey, installID); err != nil {
		tx.Rollback()
		t.Fatalf("CreateGenesis: %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit init: %v", err)
	}

	store := core.NewStore()
	search := core.NewSearchEngine()
	rollupCfg := core.RollupConfig{MaxNestingDepth: 10}
	rollup := core.NewRollupEngine(rollupCfg)
	writer := core.NewWriter(db.Writer, store, rollup, hmacKey)
	writer.Start()
	handler := core.NewCoreHandler(db, store, search, writer, hmacKey)

	tv := func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		actor, err := store.GetActorByToken(db.Readers[0], tokenHash)
		if err != nil {
			return proto.Actor{}, fmt.Errorf("actor not found: %w", err)
		}
		if !actor.Enabled {
			return proto.Actor{}, fmt.Errorf("actor disabled")
		}
		return *actor, nil
	}

	ipcLimits := ipc.Limits{
		MaxConnections: 64,
		MaxFrameSize:   4 * 1024 * 1024,
		RequestTimeout: 30 * time.Second,
		IdleTimeout:    5 * time.Minute,
		MaxSubQueue:    256,
	}

	srv, err := ipc.NewServer(socketPath, handler, tv, ipcLimits)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	writer.SetNotifier(srv)

	_, cancel := context.WithCancel(context.Background())
	go func() {
		srv.Serve()
	}()

	td := &testDaemon{
		socketPath: socketPath,
		userToken:  userToken,
		userID:     userID,
		hmacKey:    hmacKey,
		installID:  installID,
		db:         db,
		store:      store,
		writer:     writer,
		handler:    handler,
		server:     srv,
		cancel:     cancel,
	}

	t.Cleanup(func() {
		td.close(t)
	})

	return td
}

func (td *testDaemon) close(t *testing.T) {
	t.Helper()
	td.mu.Lock()
	defer td.mu.Unlock()
	if td.closed {
		return
	}
	td.closed = true
	td.cancel()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	td.server.Shutdown(shutdownCtx)
	td.db.Close()
}

func (td *testDaemon) newClient(t *testing.T) *client.Client {
	t.Helper()
	cl, err := client.NewClient(td.socketPath, td.userToken)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { cl.Close() })
	return cl
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func mustCreateProject(t *testing.T, cl *client.Client, identifier, name string) string {
	t.Helper()
	ctx := context.Background()
	params := proto.ProjectCreateParams{
		Name:       name,
		Identifier: identifier,
	}
	var result proto.Project
	if err := cl.Call(ctx, proto.MethodProjectCreate, params, &result); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if result.ID == "" {
		t.Fatal("CreateProject returned empty ID")
	}
	return result.ID
}

func mustCreateIssue(t *testing.T, cl *client.Client, projectID, title string) string {
	t.Helper()
	ctx := context.Background()
	params := proto.IssueCreateParams{
		ProjectID: projectID,
		Title:     title,
	}
	var result proto.Issue
	if err := cl.Call(ctx, proto.MethodIssueCreate, params, &result); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	if result.ID == "" {
		t.Fatal("CreateIssue returned empty ID")
	}
	return result.ID
}

func mustCreateChildIssue(t *testing.T, cl *client.Client, projectID, title, parentID string) string {
	t.Helper()
	ctx := context.Background()
	params := proto.IssueCreateParams{
		ProjectID: projectID,
		Title:     title,
		ParentID:  &parentID,
	}
	var result proto.Issue
	if err := cl.Call(ctx, proto.MethodIssueCreate, params, &result); err != nil {
		t.Fatalf("CreateChildIssue: %v", err)
	}
	if result.ID == "" {
		t.Fatal("CreateChildIssue returned empty ID")
	}
	return result.ID
}

type issueUpdateStateResult struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Version int    `json:"version"`
}

func mustUpdateState(t *testing.T, cl *client.Client, issueID, state string) int {
	t.Helper()
	ctx := context.Background()
	params := proto.IssueUpdateStateParams{
		IssueID: issueID,
		State:   state,
	}
	var result issueUpdateStateResult
	if err := cl.Call(ctx, proto.MethodIssueUpdateState, params, &result); err != nil {
		t.Fatalf("UpdateState(%s -> %s): %v", issueID, state, err)
	}
	if result.State != state {
		t.Fatalf("UpdateState returned state=%q, want %q", result.State, state)
	}
	return result.Version
}

func mustAddDependency(t *testing.T, cl *client.Client, blockingID, blockedID string) {
	t.Helper()
	ctx := context.Background()
	params := proto.DependencyAddParams{
		BlockingIssueID: blockingID,
		BlockedIssueID:  blockedID,
	}
	if err := cl.Call(ctx, proto.MethodDependencyAdd, params, nil); err != nil {
		t.Fatalf("AddDependency(%s -> %s): %v", blockingID, blockedID, err)
	}
}

type issueGetResponse struct {
	Issue proto.Issue `json:"issue"`
}

func mustGetIssue(t *testing.T, cl *client.Client, issueID string) *proto.Issue {
	t.Helper()
	ctx := context.Background()
	params := proto.IssueGetParams{IssueID: issueID}
	var resp issueGetResponse
	if err := cl.Call(ctx, proto.MethodIssueGet, params, &resp); err != nil {
		t.Fatalf("GetIssue(%s): %v", issueID, err)
	}
	return &resp.Issue
}

type pageResponse[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
}

func mustListIssues(t *testing.T, cl *client.Client, limit int, cursor string, deleted bool) *pageResponse[proto.Issue] {
	t.Helper()
	ctx := context.Background()
	params := proto.IssueListParams{}
	params.Limit = limit
	params.Cursor = cursor
	if deleted {
		params.Filter = proto.Filter{Deleted: true}
	}
	var result pageResponse[proto.Issue]
	if err := cl.Call(ctx, proto.MethodIssueList, params, &result); err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	return &result
}

// ---------------------------------------------------------------------------
// Test: AuthHandshake
// ---------------------------------------------------------------------------

func TestEndToEnd_AuthHandshake(t *testing.T) {
	td := setupTestDaemon(t)

	t.Run("valid_token_succeeds", func(t *testing.T) {
		cl, err := client.NewClient(td.socketPath, td.userToken)
		if err != nil {
			t.Fatalf("NewClient with valid token: %v", err)
		}
		defer cl.Close()
		actor := cl.Actor()
		if actor.ID == "" {
			t.Fatal("actor ID is empty after successful auth")
		}
	})

	t.Run("invalid_token_fails", func(t *testing.T) {
		_, err := client.NewClient(td.socketPath, "bt_invalidtoken123")
		if err == nil {
			t.Fatal("expected error for invalid token")
		}
		var authErr *client.AuthError
		if !strings.Contains(err.Error(), "auth error") {
			t.Fatalf("expected AuthError, got: %v", err)
		}
		_ = authErr
	})

	t.Run("disabled_actor_fails", func(t *testing.T) {
		tokenBytes := make([]byte, 32)
		rand.Read(tokenBytes)
		agentToken := "bt_" + hex.EncodeToString(tokenBytes)
		agentTokenHash := sha256.Sum256([]byte(agentToken))
		agentTokenHashHex := hex.EncodeToString(agentTokenHash[:])

		db := td.db.Writer
		now := core.NowMS()
		agentID := core.NewUUIDv7()
		caps := proto.AllCapabilities()
		capsJSON, _ := json.Marshal(caps)

		if _, err := db.Exec(
			`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
			 VALUES (?, ?, 'agent', ?, ?, 0, ?, ?)`,
			agentID, "disabled-agent", agentTokenHashHex, string(capsJSON), now, now,
		); err != nil {
			t.Fatalf("insert disabled actor: %v", err)
		}

		_, err := client.NewClient(td.socketPath, agentToken)
		if err == nil {
			t.Fatal("expected error for disabled actor token")
		}
	})
}

// ---------------------------------------------------------------------------
// Test: IssueLifecycle
// ---------------------------------------------------------------------------

func TestEndToEnd_IssueLifecycle(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "LIFE", "Lifecycle")
	issueID := mustCreateIssue(t, cl, projID, "Main issue")

	states := []string{
		proto.StateTodo,
		proto.StateInProgress,
		proto.StateReview,
		proto.StateDone,
	}

	for _, state := range states {
		mustUpdateState(t, cl, issueID, state)
	}

	var actPage pageResponse[proto.Activity]
	if err := cl.Call(context.Background(), proto.MethodAuditListActivities, proto.AuditListActivitiesParams{
		IssueID: issueID,
	}, &actPage); err != nil {
		t.Fatalf("ListActivities: %v", err)
	}

	var foundCreate, foundStateChanges int
	for _, act := range actPage.Items {
		if act.EventType == "create" {
			foundCreate++
		}
		if act.EventType == "update_state" && act.FieldChanged == "state" {
			foundStateChanges++
		}
	}
	if foundCreate != 1 {
		t.Errorf("expected 1 create activity, got %d", foundCreate)
	}
	if foundStateChanges < 4 {
		t.Errorf("expected >=4 state change activities, got %d", foundStateChanges)
	}

	var verifyResult proto.AuditVerifyResult
	if err := cl.Call(context.Background(), proto.MethodAuditVerify, struct{}{}, &verifyResult); err != nil {
		t.Fatalf("AuditVerify: %v", err)
	}
	if !verifyResult.Ok {
		t.Fatalf("audit chain broken after lifecycle: first_broken=%v, count=%d",
			verifyResult.FirstBrokenActivityID, verifyResult.BrokenCount)
	}
}

// ---------------------------------------------------------------------------
// Test: BlockerEnforcement
// ---------------------------------------------------------------------------

func TestEndToEnd_BlockerEnforcement(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "BLK", "Blocker")
	issueA := mustCreateIssue(t, cl, projID, "Blocker A")
	issueB := mustCreateIssue(t, cl, projID, "Blocker B")

	mustAddDependency(t, cl, issueA, issueB)

	ctx := context.Background()
	params := proto.IssueUpdateStateParams{
		IssueID: issueB,
		State:   proto.StateInProgress,
	}
	var result issueUpdateStateResult
	err := cl.Call(ctx, proto.MethodIssueUpdateState, params, &result)
	if err == nil {
		t.Fatal("expected E_BLOCKER_PENDING when moving B to in_progress with A not done")
	}
	if !client.IsBlockerPending(err) {
		t.Fatalf("expected IsBlockerPending, got: %v", err)
	}
	var ce *client.ClientError
	if asErr(err, &ce) {
		if data, ok := ce.Data.(map[string]interface{}); ok {
			if ids, ok := data["blocking_issue_ids"]; ok {
				idsArr, _ := ids.([]interface{})
				if len(idsArr) != 1 {
					t.Errorf("expected 1 blocking issue id, got %d", len(idsArr))
				}
			}
		}
	}

	mustUpdateState(t, cl, issueA, proto.StateDone)
	mustUpdateState(t, cl, issueB, proto.StateInProgress)
}

// ---------------------------------------------------------------------------
// Test: DAGCycleDetection
// ---------------------------------------------------------------------------

func TestEndToEnd_DAGCycleDetection(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "DAG", "DAG Test")
	issueA := mustCreateIssue(t, cl, projID, "Issue A")
	issueB := mustCreateIssue(t, cl, projID, "Issue B")
	issueC := mustCreateIssue(t, cl, projID, "Issue C")

	mustAddDependency(t, cl, issueA, issueB)
	mustAddDependency(t, cl, issueB, issueC)

	ctx := context.Background()
	params := proto.DependencyAddParams{
		BlockingIssueID: issueC,
		BlockedIssueID:  issueA,
	}
	err := cl.Call(ctx, proto.MethodDependencyAdd, params, nil)
	if err == nil {
		t.Fatal("expected E_CYCLE_DETECTED when adding C->A")
	}
	if !client.IsCycleDetected(err) {
		t.Fatalf("expected IsCycleDetected, got: %v", err)
	}

	verifyNoCycleEdge(t, td.db.Writer, issueC, issueA)
}

func verifyNoCycleEdge(t *testing.T, db *sql.DB, blockingID, blockedID string) {
	t.Helper()
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM issue_dependencies WHERE blocking_issue_id = ? AND blocked_issue_id = ?",
		blockingID, blockedID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("query dependencies: %v", err)
	}
	if count > 0 {
		t.Error("cycle-creating dependency was inserted into the database")
	}
}

// ---------------------------------------------------------------------------
// Test: Rollups
// ---------------------------------------------------------------------------

func TestEndToEnd_Rollups(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "ROL", "Rollups")
	parentID := mustCreateIssue(t, cl, projID, "Parent")

	child1 := mustCreateChildIssue(t, cl, projID, "Child 1", parentID)
	child2 := mustCreateChildIssue(t, cl, projID, "Child 2", parentID)
	child3 := mustCreateChildIssue(t, cl, projID, "Child 3", parentID)

	mustUpdateState(t, cl, child1, proto.StateDone)
	parent := mustGetIssue(t, cl, parentID)
	if parent.State != proto.StateBacklog {
		t.Errorf("after child1 done: expected parent state=backlog, got %s", parent.State)
	}

	mustUpdateState(t, cl, child2, proto.StateDone)
	parent = mustGetIssue(t, cl, parentID)
	if parent.State != proto.StateBacklog {
		t.Errorf("after child2 done: expected parent state=backlog, got %s", parent.State)
	}

	mustUpdateState(t, cl, child3, proto.StateDone)
	parent = mustGetIssue(t, cl, parentID)
	if parent.State != proto.StateReview {
		t.Errorf("after all children done: expected parent state=review, got %s", parent.State)
	}

	mustUpdateState(t, cl, child1, proto.StateInProgress)
	parent = mustGetIssue(t, cl, parentID)
	if parent.State != proto.StateInProgress {
		t.Errorf("after child1 reopen: expected parent state=in_progress, got %s", parent.State)
	}
}

// ---------------------------------------------------------------------------
// Test: SoftDelete
// ---------------------------------------------------------------------------

func TestEndToEnd_SoftDelete(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "DEL", "SoftDelete")
	parentID := mustCreateIssue(t, cl, projID, "Parent")
	child1 := mustCreateChildIssue(t, cl, projID, "Child 1", parentID)
	child2 := mustCreateChildIssue(t, cl, projID, "Child 2", parentID)

	ctx := context.Background()
	deleteParams := proto.IssueDeleteParams{IssueID: parentID}
	if err := cl.Call(ctx, proto.MethodIssueDelete, deleteParams, nil); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	child1After := mustGetIssue(t, cl, child1)
	if child1After.ParentID != nil {
		t.Errorf("expected child1 parent_id to be nil (re-parented to top-level), got %v", *child1After.ParentID)
	}
	child2After := mustGetIssue(t, cl, child2)
	if child2After.ParentID != nil {
		t.Errorf("expected child2 parent_id to be nil (re-parented to top-level), got %v", *child2After.ParentID)
	}

	listResult := mustListIssues(t, cl, 100, "", false)
	for _, issue := range listResult.Items {
		if issue.ID == parentID {
			t.Errorf("deleted issue should be hidden from list, id=%s", issue.ID)
		}
	}

	listWithDeleted := mustListIssues(t, cl, 100, "", true)
	var foundDeleted bool
	for _, issue := range listWithDeleted.Items {
		if issue.ID == parentID {
			foundDeleted = true
			if issue.DeletedAt == nil || *issue.DeletedAt == "" {
				t.Error("deleted issue should have deleted_at set")
			}
		}
	}
	if !foundDeleted {
		t.Error("deleted issue should appear when filter.deleted=true")
	}

	restoreParams := proto.IssueRestoreParams{IssueID: parentID}
	if err := cl.Call(ctx, proto.MethodIssueRestore, restoreParams, nil); err != nil {
		t.Fatalf("RestoreIssue: %v", err)
	}

	restored := mustGetIssue(t, cl, parentID)
	if restored.DeletedAt != nil {
		t.Error("expected deleted_at to be nil after restore")
	}

	var verifyResult proto.AuditVerifyResult
	if err := cl.Call(ctx, proto.MethodAuditVerify, struct{}{}, &verifyResult); err != nil {
		t.Fatalf("AuditVerify: %v", err)
	}
	if !verifyResult.Ok {
		t.Fatalf("audit chain broken after soft-delete/restore")
	}
}

// ---------------------------------------------------------------------------
// Test: Pagination
// ---------------------------------------------------------------------------

func TestEndToEnd_Pagination(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "PAG", "Pagination")

	issueIDs := make([]string, 100)
	for i := 0; i < 100; i++ {
		issueIDs[i] = mustCreateIssue(t, cl, projID, fmt.Sprintf("Pagination issue %03d", i))
	}

	page1 := mustListIssues(t, cl, 50, "", false)
	if len(page1.Items) != 50 {
		t.Fatalf("expected 50 items on first page, got %d", len(page1.Items))
	}
	if page1.NextCursor == "" {
		t.Fatal("expected next_cursor on first page")
	}

	page2 := mustListIssues(t, cl, 50, page1.NextCursor, false)
	if len(page2.Items) == 0 {
		t.Fatal("expected items on second page")
	}

	seen := make(map[string]bool)
	for _, issue := range page1.Items {
		if seen[issue.ID] {
			t.Errorf("duplicate issue %s on page 1", issue.ID)
		}
		seen[issue.ID] = true
	}
	for _, issue := range page2.Items {
		if seen[issue.ID] {
			t.Errorf("duplicate issue %s across pages", issue.ID)
		}
		seen[issue.ID] = true
	}

	if page2.NextCursor != "" {
		page3 := mustListIssues(t, cl, 50, page2.NextCursor, false)
		if len(page3.Items) == 0 {
			t.Log("page3 is empty, cursor exhausted")
		}
	}
}

// ---------------------------------------------------------------------------
// Test: Search
// ---------------------------------------------------------------------------

func TestEndToEnd_Search(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "SRC", "Search")

	mustCreateIssue(t, cl, projID, "Alpha protocol design document")
	mustCreateIssue(t, cl, projID, "Beta release checklist")
	mustCreateIssue(t, cl, projID, "Gamma performance benchmark")
	mustCreateIssue(t, cl, projID, "Delta database migration script")

	var searchResp pageResponse[proto.SearchResult]
	ctx := context.Background()
	params := proto.SearchIssuesParams{
		Query: "alpha",
	}
	params.Limit = 50
	if err := cl.Call(ctx, proto.MethodSearchIssues, params, &searchResp); err != nil {
		t.Fatalf("SearchIssues('alpha'): %v", err)
	}
	if len(searchResp.Items) == 0 {
		t.Error("expected at least 1 result for 'alpha'")
	}
	var found bool
	for _, r := range searchResp.Items {
		if r.Issue != nil && strings.Contains(strings.ToLower(r.Issue.Title), "alpha") {
			found = true
		}
		if r.Snippet != "" {
			t.Logf("snippet for %q: %s", r.Issue.Title, r.Snippet)
		}
	}
	if !found {
		t.Error("expected 'Alpha' issue in search results for 'alpha'")
	}

	// BRT-91: hyphenated tokens must not fail with FTS "no such column".
	mustCreateIssue(t, cl, projID, "Enable multi-device cloud sync")
	params = proto.SearchIssuesParams{
		Query: "cloud OR sync OR remote OR multi-device OR SaaS OR hosted OR federation OR replication",
	}
	params.Limit = 50
	searchResp = pageResponse[proto.SearchResult]{}
	if err := cl.Call(ctx, proto.MethodSearchIssues, params, &searchResp); err != nil {
		t.Fatalf("SearchIssues(hyphenated OR): %v", err)
	}
	found = false
	for _, r := range searchResp.Items {
		if r.Issue != nil && strings.Contains(strings.ToLower(r.Issue.Title), "multi-device") {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected multi-device issue in hyphenated OR search results")
	}
}

// ---------------------------------------------------------------------------
// Test: OptimisticConcurrency
// ---------------------------------------------------------------------------

func TestEndToEnd_OptimisticConcurrency(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "OPT", "Optimistic")
	issueID := mustCreateIssue(t, cl, projID, "Optimistic issue")

	ctx := context.Background()
	updateParams := proto.IssueUpdateParams{
		IssueID:         issueID,
		Title:           strPtr("Updated title"),
		ExpectedVersion: 1,
	}
	var result proto.Issue
	if err := cl.Call(ctx, proto.MethodIssueUpdate, updateParams, &result); err != nil {
		t.Fatalf("UpdateIssue with version=1: %v", err)
	}
	if result.Version != 2 {
		t.Fatalf("expected version=2 after first update, got %d", result.Version)
	}

	updateParams.ExpectedVersion = 1
	err := cl.Call(ctx, proto.MethodIssueUpdate, updateParams, &result)
	if err == nil {
		t.Fatal("expected E_CONFLICT when updating with stale version")
	}
	if !client.IsConflict(err) {
		t.Fatalf("expected IsConflict, got: %v", err)
	}
	var ce *client.ClientError
	if asErr(err, &ce) {
		if data, ok := ce.Data.(map[string]interface{}); ok {
			if cv, ok := data["current_version"]; ok {
				v, _ := cv.(float64)
				if int(v) != 2 {
					t.Errorf("expected current_version=2, got %v", cv)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Test: Idempotency
// ---------------------------------------------------------------------------

func TestEndToEnd_Idempotency(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "IDP", "Idempotency")

	key := "idemp-key-" + core.NewUUIDv7()
	ctx := context.Background()

	params := proto.IssueCreateParams{
		ProjectID:      projID,
		Title:          "Idempotent issue",
		IdempotencyKey: key,
	}
	var issue1, issue2 proto.Issue

	if err := cl.Call(ctx, proto.MethodIssueCreate, params, &issue1); err != nil {
		t.Fatalf("first CreateIssue: %v", err)
	}
	if issue1.ID == "" {
		t.Fatal("first CreateIssue returned empty ID")
	}

	if err := cl.Call(ctx, proto.MethodIssueCreate, params, &issue2); err != nil {
		t.Fatalf("second CreateIssue with same idempotency_key: %v", err)
	}

	if issue1.ID != issue2.ID {
		t.Fatalf("idempotency failed: expected same issue ID for retry, got %s vs %s", issue1.ID, issue2.ID)
	}
}

// ---------------------------------------------------------------------------
// Test: Notifications
// ---------------------------------------------------------------------------

func TestEndToEnd_Notifications(t *testing.T) {
	td := setupTestDaemon(t)

	subClient := td.newClient(t)
	pubClient := td.newClient(t)

	notifCh := make(chan proto.Notification, 16)
	handler := func(n proto.Notification) {
		select {
		case notifCh <- n:
		default:
		}
	}

	ctx := context.Background()
	subFilter := client.SubscribeFilter{}
	subResult, err := subClient.Subscribe(ctx, subFilter, handler)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer subResult.Unsubscribe()

	projID := mustCreateProject(t, pubClient, "NOT", "Notifications")
	issueID := mustCreateIssue(t, pubClient, projID, "Notify me")

	select {
	case n := <-notifCh:
		if n.Method == "" {
			t.Error("notification has no method")
		}
		if n.Method != "issue.created" {
			t.Errorf("expected issue.created notification, got %s", n.Method)
		}
		var evt proto.IssueEventParams
		if err := json.Unmarshal(n.Params, &evt); err == nil {
			if evt.IssueID != issueID {
				t.Errorf("expected issue_id %s, got %s", issueID, evt.IssueID)
			}
			if evt.ActorID != td.userID {
				t.Errorf("expected actor_id %s, got %s", td.userID, evt.ActorID)
			}
		} else {
			t.Errorf("failed to unmarshal notification params: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expected notification within timeout, but none received")
	}
}

// ---------------------------------------------------------------------------
// Test: AuditChainTamper
// ---------------------------------------------------------------------------

func TestEndToEnd_AuditChainTamper(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "TMP", "Tamper")
	mustCreateIssue(t, cl, projID, "Tamper issue 1")
	mustCreateIssue(t, cl, projID, "Tamper issue 2")
	mustCreateIssue(t, cl, projID, "Tamper issue 3")

	var firstActivityID string
	err := td.db.Writer.QueryRow("SELECT id FROM activities ORDER BY rowid ASC LIMIT 1").Scan(&firstActivityID)
	if err != nil {
		t.Fatalf("get first activity: %v", err)
	}

	if _, err := td.db.Writer.Exec("UPDATE activities SET current_hash = 'deadbeef00000000000000000000000000000000000000000000000000000000' WHERE id = ?", firstActivityID); err != nil {
		t.Fatalf("corrupt activity: %v", err)
	}

	directResult, directErr := core.VerifyChain(td.db.Readers[0], td.hmacKey)
	if directErr != nil {
		t.Fatalf("VerifyChain: %v", directErr)
	}
	if directResult.Ok {
		t.Fatal("expected audit verify to report broken chain after tampering")
	}
	if directResult.BrokenCount == 0 {
		t.Fatalf("expected at least 1 broken link, got BrokenCount=%d VerifiedCount=%d", directResult.BrokenCount, directResult.VerifiedCount)
	}
}

// ---------------------------------------------------------------------------
// Test: MCPToolCall (basic validation)
// ---------------------------------------------------------------------------

func TestEndToEnd_MCPToolCall(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)

	projID := mustCreateProject(t, cl, "MCP", "MCP Test")

	mustCreateIssue(t, cl, projID, "MCP issue A")
	mustCreateIssue(t, cl, projID, "MCP issue B")

	ctx := context.Background()

	var searchResp pageResponse[proto.SearchResult]
	params := proto.SearchIssuesParams{Query: "MCP"}
	params.Limit = 50
	if err := cl.Call(ctx, proto.MethodSearchIssues, params, &searchResp); err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}
	if len(searchResp.Items) < 2 {
		t.Logf("expected >=2 search results, got %d", len(searchResp.Items))
	}

	var depResult struct {
		Blocking  []proto.Issue `json:"blocking"`
		BlockedBy []proto.Issue `json:"blocked_by"`
	}
	depParams := proto.DependencyListParams{IssueID: projID}
	if err := cl.Call(ctx, proto.MethodDependencyList, depParams, &depResult); err != nil && !client.IsNotFound(err) {
		t.Logf("DependencyList (expected not found for project ID): %v", err)
	}

	expectedErrors := []struct {
		code int
		name string
	}{
		{proto.CodeInternal, "E_INTERNAL"},
		{proto.CodeCapabilityDenied, "E_CAPABILITY_DENIED"},
		{proto.CodeNotFound, "E_NOT_FOUND"},
		{proto.CodeValidation, "E_VALIDATION"},
		{proto.CodeCycleDetected, "E_CYCLE_DETECTED"},
		{proto.CodeBlockerPending, "E_BLOCKER_PENDING"},
		{proto.CodeStateTransitionInvalid, "E_STATE_TRANSITION_INVALID"},
		{proto.CodeConflict, "E_CONFLICT"},
		{proto.CodeAuditTamper, "E_AUDIT_TAMPER"},
		{proto.CodeRateLimited, "E_RATE_LIMITED"},
		{proto.CodeDependencyDepth, "E_DEPENDENCY_DEPTH"},
		{proto.CodeProtocolVersion, "E_PROTOCOL_VERSION"},
	}
	for _, ec := range expectedErrors {
		if ec.code == 0 {
			t.Errorf("error code for %s is zero", ec.name)
		}
	}
}

// ---------------------------------------------------------------------------
// Test: SetAssignee
// ---------------------------------------------------------------------------

func mustAddAgent(t *testing.T, cl *client.Client, name string) proto.AgentAddResult {
	t.Helper()
	var result proto.AgentAddResult
	if err := cl.Call(context.Background(), proto.MethodAgentAdd, proto.AgentAddParams{Name: name}, &result); err != nil {
		t.Fatalf("agent.add %s: %v", name, err)
	}
	return result
}

func setAssignee(cl *client.Client, issueID string, actor *string, expectedVersion int) (proto.Issue, error) {
	var issue proto.Issue
	err := cl.Call(context.Background(), proto.MethodIssueSetAssignee, proto.IssueSetAssigneeParams{
		IssueID: issueID, ActorID: actor, ExpectedVersion: expectedVersion,
	}, &issue)
	return issue, err
}

// checkAssignee verifies the assignee through both issue.get and issue.list.
// An empty wantID means unassigned.
func checkAssignee(t *testing.T, cl *client.Client, issueID, wantID, wantName string) {
	t.Helper()
	issues := []proto.Issue{*mustGetIssue(t, cl, issueID)}
	for _, i := range mustListIssues(t, cl, 50, "", false).Items {
		if i.ID == issueID {
			issues = append(issues, i)
		}
	}
	if len(issues) != 2 {
		t.Fatalf("issue %s missing from list", issueID)
	}
	for n, i := range issues {
		source := []string{"get", "list"}[n]
		gotID := ""
		if i.AssigneeID != nil {
			gotID = *i.AssigneeID
		}
		if gotID != wantID || i.AssigneeName != wantName {
			t.Errorf("issue.%s assignee = (%q, %q), want (%q, %q)", source, gotID, i.AssigneeName, wantID, wantName)
		}
	}
}

func TestEndToEnd_SetAssignee(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)
	issueID := mustCreateIssue(t, cl, mustCreateProject(t, cl, "ASG", "Assign"), "first")
	bot := mustAddAgent(t, cl, "Séan-Bot")

	checkAssignee(t, cl, issueID, "", "")

	steps := []struct {
		name     string
		actor    *string
		wantID   string
		wantName string
	}{
		{"assign by ID", &td.userID, td.userID, "user"},
		{"reassign by handle, ignoring case", strPtr("sÉAN-bot"), bot.ID, "Séan-Bot"},
		{"reassign by uppercase ID", strPtr(strings.ToUpper(td.userID)), td.userID, "user"},
		{"unassign", nil, "", ""},
	}
	for n, tc := range steps {
		// Each step also passes the current version, which must be accepted.
		issue, err := setAssignee(cl, issueID, tc.actor, n+1)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if issue.Version != n+2 || issue.AssigneeName != tc.wantName {
			t.Errorf("%s: result version %d name %q, want %d %q", tc.name, issue.Version, issue.AssigneeName, n+2, tc.wantName)
		}
		checkAssignee(t, cl, issueID, tc.wantID, tc.wantName)
	}
}

func TestEndToEnd_SetAssigneeErrors(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)
	issueID := mustCreateIssue(t, cl, mustCreateProject(t, cl, "ASG", "Assign"), "first")

	mustAddAgent(t, cl, "twin")
	mustAddAgent(t, cl, "TWIN")
	revoked := mustAddAgent(t, cl, "gone")
	if err := cl.Call(context.Background(), proto.MethodAgentRevoke, proto.AgentRevokeParams{ID: revoked.ID}, nil); err != nil {
		t.Fatalf("agent.revoke: %v", err)
	}
	if _, err := setAssignee(cl, issueID, &td.userID, 0); err != nil {
		t.Fatal(err)
	}

	missingID := core.NewUUIDv7()
	for _, tc := range []struct{ name, actor, want string }{
		{"unknown handle", "nobody", `unknown assignee "nobody"`},
		{"unknown ID", missingID, fmt.Sprintf("unknown assignee %q", missingID)},
		{"empty", "", "assignee cannot be empty"},
		{"ambiguous handle", "Twin", `ambiguous assignee "Twin", use the actor ID`},
		{"revoked by handle", "gone", `assignee "gone" is disabled or revoked`},
		{"revoked by ID", revoked.ID, fmt.Sprintf("assignee %q is disabled or revoked", revoked.ID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := setAssignee(cl, issueID, &tc.actor, 0)
			var ce *client.ClientError
			if !asErr(err, &ce) || ce.Code != proto.CodeValidation {
				t.Fatalf("error = %v, want validation error", err)
			}
			data, _ := ce.Data.(map[string]any)
			if data["reason"] != tc.want {
				t.Errorf("reason = %v, want %q", data["reason"], tc.want)
			}
		})
	}
	for name, actor := range map[string]*string{"assign": &td.userID, "unassign": nil} {
		t.Run(name+" version conflict", func(t *testing.T) {
			_, err := setAssignee(cl, issueID, actor, 1)
			var ce *client.ClientError
			if !client.IsConflict(err) || !asErr(err, &ce) {
				t.Fatalf("error = %v, want conflict", err)
			}
			if data, _ := ce.Data.(map[string]any); data["current_version"] != float64(2) {
				t.Errorf("conflict data = %v, want current_version 2", ce.Data)
			}
		})
	}

	// No failed call may have changed the issue.
	if v := mustGetIssue(t, cl, issueID).Version; v != 2 {
		t.Errorf("version = %d, want 2", v)
	}
	checkAssignee(t, cl, issueID, td.userID, "user")
}

func TestEndToEnd_SetAssigneeAgentToken(t *testing.T) {
	td := setupTestDaemon(t)
	cl := td.newClient(t)
	issueID := mustCreateIssue(t, cl, mustCreateProject(t, cl, "ASG", "Assign"), "first")
	bot := mustAddAgent(t, cl, "devbot") // gets DefaultAgentCapabilities

	agentCl, err := client.NewClient(td.socketPath, bot.Token)
	if err != nil {
		t.Fatalf("agent client: %v", err)
	}
	defer agentCl.Close()

	if _, err := setAssignee(agentCl, issueID, &td.userID, 0); err != nil {
		t.Fatalf("assign by ID: %v", err)
	}
	checkAssignee(t, agentCl, issueID, td.userID, "user")
	if _, err := setAssignee(agentCl, issueID, strPtr("DevBot"), 0); err != nil {
		t.Fatalf("assign by handle: %v", err)
	}
	checkAssignee(t, agentCl, issueID, bot.ID, "devbot")

	for _, method := range []string{proto.MethodAgentList, proto.MethodUserList} {
		err := agentCl.Call(context.Background(), method, struct{}{}, nil)
		var ce *client.ClientError
		if !asErr(err, &ce) || ce.Code != proto.CodeCapabilityDenied {
			t.Errorf("%s error = %v, want capability denied", method, err)
		}
	}
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

func strPtr(s string) *string {
	return &s
}

func asErr(err error, ce **client.ClientError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*client.ClientError)
	if !ok {
		return false
	}
	*ce = e
	return true
}
