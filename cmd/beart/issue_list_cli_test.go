package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/ipc"
	"github.com/toman92/beart/internal/proto"
)

type cliTestDaemon struct {
	socketPath string
	token      string
	configHome string
	client     *client.Client
	projectID  string
	userID     string
}

func startCLITestDaemon(t *testing.T) *cliTestDaemon {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data.db")
	socketPath := filepath.Join(dir, "core.sock")
	configHome := filepath.Join(dir, "config")
	configDir := filepath.Join(configHome, "local-tracker")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}

	hmacKey := make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		t.Fatal(err)
	}
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		t.Fatal(err)
	}
	token := "bt_" + hex.EncodeToString(tokenBytes)

	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.RunMigrations(db.Writer); err != nil {
		t.Fatal(err)
	}

	tokenHash := sha256.Sum256([]byte(token))
	userID := core.NewUUIDv7()
	now := core.NowMS()
	capsJSON, _ := json.Marshal(proto.AllCapabilities())
	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'user', ?, ?, 1, ?, ?)`,
		userID, "user", hex.EncodeToString(tokenHash[:]), string(capsJSON), now, now,
	); err != nil {
		t.Fatal(err)
	}
	if err := core.CreateGenesis(tx, hmacKey, core.NewUUIDv7()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	store := core.NewStore()
	search := core.NewSearchEngine()
	rollup := core.NewRollupEngine(core.RollupConfig{MaxNestingDepth: 10})
	writer := core.NewWriter(db.Writer, store, rollup, hmacKey)
	writer.Start()
	handler := core.NewCoreHandler(db, store, search, writer, hmacKey)

	tv := func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		actor, err := store.GetActorByToken(db.Readers[0], tokenHash)
		if err != nil {
			return proto.Actor{}, err
		}
		return *actor, nil
	}
	srv, err := ipc.NewServer(socketPath, handler, tv, ipc.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	writer.SetNotifier(srv)
	go func() { srv.Serve() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
		db.Close()
	})

	cfg := fmt.Sprintf("[daemon]\nsocket_path = %q\ndata_dir = %q\n\n[security]\nuser_token = %q\nhmac_key = %q\ninstall_id = %q\n",
		socketPath, dir, token, hex.EncodeToString(hmacKey), core.NewUUIDv7())
	if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	cl, err := client.NewClient(socketPath, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var project proto.Project
	if err := cl.Call(ctx, proto.MethodProjectCreate, proto.ProjectCreateParams{Name: "CLI", Identifier: "CLI"}, &project); err != nil {
		t.Fatalf("project.create: %v", err)
	}

	return &cliTestDaemon{
		socketPath: socketPath,
		token:      token,
		configHome: configHome,
		client:     cl,
		projectID:  project.ID,
		userID:     userID,
	}
}

func (d *cliTestDaemon) createIssue(t *testing.T, title string) proto.Issue {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var issue proto.Issue
	if err := d.client.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID: d.projectID,
		Title:     title,
	}, &issue); err != nil {
		t.Fatalf("issue.create: %v", err)
	}
	return issue
}

func buildBeartCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "beart")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runBeart(t *testing.T, bin, configHome string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(),
		"XDG_CONFIG_HOME="+configHome,
		"BEART_REMOTE=",
	)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run beart: %v", err)
		}
	}
	return outBuf.String(), errBuf.String(), code
}

func TestCLIIssueList_CursorSortAndErrors(t *testing.T) {
	d := startCLITestDaemon(t)
	for i := 0; i < 3; i++ {
		d.createIssue(t, fmt.Sprintf("cli issue %d", i))
	}
	bin := buildBeartCLI(t)

	stdout, stderr, code := runBeart(t, bin, d.configHome, "--json", "issue", "list", "--project", d.projectID, "--limit", "2")
	if code != 0 {
		t.Fatalf("list page1 exit %d stderr=%s", code, stderr)
	}
	var page1 issueListPageJSON
	if err := json.Unmarshal([]byte(stdout), &page1); err != nil {
		t.Fatalf("page1 json: %v\n%s", err, stdout)
	}
	if len(page1.Items) != 2 {
		t.Fatalf("page1 items = %d, want 2", len(page1.Items))
	}
	if page1.NextCursor == nil || *page1.NextCursor == "" {
		t.Fatal("page1 next_cursor missing")
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--limit", "2", "--cursor", *page1.NextCursor)
	if code != 0 {
		t.Fatalf("list page2 exit %d stderr=%s", code, stderr)
	}
	var page2 issueListPageJSON
	if err := json.Unmarshal([]byte(stdout), &page2); err != nil {
		t.Fatalf("page2 json: %v\n%s", err, stdout)
	}
	if len(page2.Items) != 1 {
		t.Fatalf("page2 items = %d, want 1", len(page2.Items))
	}
	if page2.NextCursor != nil {
		t.Fatalf("last page next_cursor = %v, want null", *page2.NextCursor)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--sort", "sequence_number", "--order", "asc")
	if code != 0 {
		t.Fatalf("sorted list exit %d stderr=%s", code, stderr)
	}
	var sorted issueListPageJSON
	if err := json.Unmarshal([]byte(stdout), &sorted); err != nil {
		t.Fatal(err)
	}
	if len(sorted.Items) != 3 {
		t.Fatalf("sorted items = %d, want 3", len(sorted.Items))
	}
	if sorted.Items[0].SequenceNumber > sorted.Items[1].SequenceNumber {
		t.Fatalf("sequence_number asc: %d then %d", sorted.Items[0].SequenceNumber, sorted.Items[1].SequenceNumber)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "list", "--sort", "title")
	if code != 2 {
		t.Fatalf("unknown sort exit %d, want 2; stderr=%s", code, stderr)
	}
	if !bytes.Contains([]byte(stderr), []byte("unknown --sort")) {
		t.Fatalf("unknown sort stderr = %q", stderr)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "list", "--order", "up")
	if code != 2 {
		t.Fatalf("unknown order exit %d, want 2; stderr=%s", code, stderr)
	}
	if !bytes.Contains([]byte(stderr), []byte("unknown --order")) {
		t.Fatalf("unknown order stderr = %q", stderr)
	}
}

func TestCLIIssueList_QuickFilters(t *testing.T) {
	d := startCLITestDaemon(t)
	bin := buildBeartCLI(t)

	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	dueSoon := today.AddDate(0, 0, 2).Format("2006-01-02")
	overdue := today.AddDate(0, 0, -2).Format("2006-01-02")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var iter proto.Iteration
	if err := d.client.Call(ctx, proto.MethodIterationCreate, proto.IterationCreateParams{
		ProjectID: d.projectID,
		Name:      "Sprint",
		StartDate: today.Format("2006-01-02"),
		EndDate:   today.AddDate(0, 0, 14).Format("2006-01-02"),
	}, &iter); err != nil {
		t.Fatalf("iteration.create: %v", err)
	}

	for i := 0; i < 3; i++ {
		d.createIssue(t, fmt.Sprintf("noise %d", i))
	}

	var match proto.Issue
	if err := d.client.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID:   d.projectID,
		Title:       "match",
		Priority:    proto.PriorityHigh,
		AssigneeID:  &d.userID,
		IterationID: &iter.ID,
		DueDate:     &dueSoon,
		LabelNames:  []string{"bug"},
		State:       proto.StateTodo,
	}, &match); err != nil {
		t.Fatalf("create match: %v", err)
	}
	var overdueIssue proto.Issue
	if err := d.client.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
		ProjectID: d.projectID,
		Title:     "overdue",
		DueDate:   &overdue,
	}, &overdueIssue); err != nil {
		t.Fatalf("create overdue: %v", err)
	}
	var blocker, blocked proto.Issue
	if err := d.client.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{ProjectID: d.projectID, Title: "blocker"}, &blocker); err != nil {
		t.Fatal(err)
	}
	if err := d.client.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{ProjectID: d.projectID, Title: "blocked"}, &blocked); err != nil {
		t.Fatal(err)
	}
	if err := d.client.Call(ctx, proto.MethodDependencyAdd, proto.DependencyAddParams{
		BlockingIssueID: blocker.ID,
		BlockedIssueID:  blocked.ID,
	}, nil); err != nil {
		t.Fatalf("dependency.add: %v", err)
	}

	stdout, stderr, code := runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--state", "todo", "--assignee", d.userID,
		"--label", "bug", "--priority", "high", "--iteration", iter.ID,
		"--sort", "sequence_number", "--order", "asc", "--limit", "1")
	if code != 0 {
		t.Fatalf("combined filters exit %d stderr=%s", code, stderr)
	}
	var page issueListPageJSON
	if err := json.Unmarshal([]byte(stdout), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != match.ID {
		t.Fatalf("combined filters items = %+v, want %s", page.Items, match.ID)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--due-soon")
	if code != 0 {
		t.Fatalf("due-soon exit %d stderr=%s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &page); err != nil {
		t.Fatal(err)
	}
	if !cliPageHas(page, match.ID) || cliPageHas(page, overdueIssue.ID) {
		t.Fatalf("due-soon items = %+v", page.Items)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--overdue")
	if code != 0 {
		t.Fatalf("overdue exit %d stderr=%s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &page); err != nil {
		t.Fatal(err)
	}
	if !cliPageHas(page, overdueIssue.ID) || cliPageHas(page, match.ID) {
		t.Fatalf("overdue items = %+v", page.Items)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--blocked")
	if code != 0 {
		t.Fatalf("blocked exit %d stderr=%s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != blocked.ID {
		t.Fatalf("blocked items = %+v, want %s", page.Items, blocked.ID)
	}

	stdout, stderr, code = runBeart(t, bin, d.configHome, "--json", "issue", "list",
		"--project", d.projectID, "--mine", "--cursor", "")
	if code != 0 {
		t.Fatalf("mine exit %d stderr=%s", code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != match.ID {
		t.Fatalf("mine items = %+v, want %s", page.Items, match.ID)
	}

	_, stderr, code = runBeart(t, bin, d.configHome, "issue", "list", "--priority", "asap")
	if code != 2 {
		t.Fatalf("unknown priority exit %d, want 2; stderr=%s", code, stderr)
	}
}

func cliPageHas(page issueListPageJSON, id string) bool {
	for _, item := range page.Items {
		if item.ID == id {
			return true
		}
	}
	return false
}
