package mcp

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("BEART_MCP_REQUEST_TIMEOUT", "2s")
	_ = os.Setenv("BEART_MCP_PING_TIMEOUT", "150ms")
	_ = os.Setenv("BEART_MCP_CONNECT_TIMEOUT", "400ms")
	_ = os.Setenv("BEART_MCP_CONNECT_BUDGET", "800ms")
	_ = os.Setenv("BEART_MCP_CONNECT_BACKOFF", "20ms")
	_ = os.Setenv("BEART_MCP_KEEPALIVE_INTERVAL", "30s")
	os.Exit(m.Run())
}

type mockWriter struct {
	ln      net.Listener
	mu      sync.Mutex
	silent  atomic.Bool
	calls   []recordedCall
	accepts atomic.Int32
}

type recordedCall struct {
	Method         string
	IdempotencyKey string
}

func startMockWriter(t *testing.T) (*mockWriter, string) {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, "writer.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	w := &mockWriter{ln: ln}
	go w.serve()
	t.Cleanup(func() {
		_ = ln.Close()
	})
	return w, sock
}

func (w *mockWriter) serve() {
	for {
		conn, err := w.ln.Accept()
		if err != nil {
			return
		}
		w.accepts.Add(1)
		go w.handle(conn)
	}
}

func (w *mockWriter) handle(conn net.Conn) {
	defer conn.Close()
	for {
		raw, err := proto.ReadFrame(conn)
		if err != nil {
			return
		}
		var req proto.Request
		if err := json.Unmarshal(raw, &req); err != nil {
			return
		}
		var payload map[string]any
		_ = json.Unmarshal(req.Params, &payload)
		key, _ := payload["idempotency_key"].(string)
		w.mu.Lock()
		w.calls = append(w.calls, recordedCall{Method: req.Method, IdempotencyKey: key})
		w.mu.Unlock()

		if req.Method == proto.MethodSessionHello {
			result := client.SessionReadyResult{
				ProtocolVersion: 1,
				Server:          client.ClientInfo{Name: "beartd", Version: "0.1.0"},
				Actor:           proto.Actor{ID: "agent-1", Name: "mcp", Kind: proto.ActorKindAgent, Capabilities: proto.AllCapabilities()},
			}
			resp, _ := proto.NewSuccessResponse(req.ID, result)
			respRaw, _ := json.Marshal(resp)
			_ = proto.WriteFrame(conn, respRaw)
			continue
		}
		if w.silent.Load() {
			continue
		}
		var result any
		switch req.Method {
		case proto.MethodSessionPing:
			result = map[string]any{"ok": true}
		case proto.MethodProjectList:
			result = proto.PageResponse[proto.Project]{Items: []proto.Project{{ID: "p1", Name: "Demo", Identifier: "DEM"}}}
		case proto.MethodIssueCreate:
			result = proto.Issue{ID: "i1", Title: "created", IssueKey: "DEM-1"}
		case proto.MethodLabelAssign:
			result = map[string]any{"ok": true}
		default:
			result = map[string]any{"ok": true}
		}
		resp, _ := proto.NewSuccessResponse(req.ID, result)
		respRaw, _ := json.Marshal(resp)
		_ = proto.WriteFrame(conn, respRaw)
	}
}

func (w *mockWriter) snapshot() []recordedCall {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]recordedCall, len(w.calls))
	copy(out, w.calls)
	return out
}

func newTestServer(t *testing.T, sock string) *Server {
	t.Helper()
	s := &Server{
		transport: &Transport{
			writer: io.Discard,
			logger: log.New(io.Discard, "", 0),
		},
		tools:      make(map[string]*RegisteredTool),
		token:      "bt_test",
		socketPath: sock,
		dialCfg:    client.DefaultUnixDialConfig(sock),
		timeouts:   loadTimeouts(),
		procCtx:    context.Background(),
	}
	t.Cleanup(s.Close)
	return s
}

func TestPrepareCallParamsMintsIdempotencyKey(t *testing.T) {
	got := prepareCallParams(proto.MethodIssueCreate, proto.IssueCreateParams{ProjectID: "p1", Title: "x"})
	payload, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("expected map payload, got %T", got)
	}
	key, _ := payload["idempotency_key"].(string)
	if key == "" {
		t.Fatal("expected minted idempotency_key")
	}

	kept := prepareCallParams(proto.MethodIssueCreate, proto.IssueCreateParams{ProjectID: "p1", Title: "x", IdempotencyKey: "keep-me"})
	keptMap := kept.(map[string]any)
	if keptMap["idempotency_key"] != "keep-me" {
		t.Fatalf("existing key overwritten: %v", keptMap["idempotency_key"])
	}

	assign := prepareCallParams(proto.MethodLabelAssign, proto.LabelAssignParams{IssueID: "i1"})
	if _, ok := assign.(proto.LabelAssignParams); !ok {
		t.Fatalf("label.assign should pass through unchanged, got %T", assign)
	}
}

func TestMethodSafeToRetry(t *testing.T) {
	if !methodSafeToRetry(proto.MethodProjectList) {
		t.Fatal("project.list should be retryable")
	}
	if !methodSafeToRetry(proto.MethodIssueCreate) {
		t.Fatal("issue.create should be retryable once a key is minted")
	}
	if methodSafeToRetry(proto.MethodLabelAssign) {
		t.Fatal("label.assign must not be retried")
	}
	if methodSafeToRetry(proto.MethodLabelUnassign) {
		t.Fatal("label.unassign must not be retried")
	}
}

func TestCallDaemonReconnectsAfterSilentTimeout(t *testing.T) {
	w, sock := startMockWriter(t)
	s := newTestServer(t, sock)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	var projects proto.PageResponse[proto.Project]
	if err := s.CallDaemon(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &projects); err != nil {
		t.Fatalf("baseline list: %v", err)
	}

	w.silent.Store(true)
	start := time.Now()
	err := s.ensureDaemonConnection(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected failure while writer is silent")
	}
	if !isUnavailable(err) {
		t.Fatalf("expected E_UNAVAILABLE, got %v", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("silent writer hung too long: %s", elapsed)
	}

	w.silent.Store(false)
	if err := s.ensureDaemonConnection(ctx); err != nil {
		t.Fatalf("reconnect after writer recovered: %v", err)
	}
	if err := s.CallDaemon(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &projects); err != nil {
		t.Fatalf("list after writer recovered: %v", err)
	}
	if w.accepts.Load() < 2 {
		t.Fatalf("expected a redial after timeout, accepts=%d", w.accepts.Load())
	}
}

func TestCallDaemonRetriesSafeReadOnce(t *testing.T) {
	w, sock := startMockWriter(t)
	s := newTestServer(t, sock)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	s.clientMu.Lock()
	_ = s.client.Close()
	s.clientMu.Unlock()

	var projects proto.PageResponse[proto.Project]
	if err := s.CallDaemon(ctx, proto.MethodProjectList, proto.ProjectListParams{}, &projects); err != nil {
		t.Fatalf("retry after close: %v", err)
	}
	if len(projects.Items) != 1 {
		t.Fatalf("projects=%d", len(projects.Items))
	}
	_ = w
}

func TestCallDaemonMintsKeyAndRetriesCreate(t *testing.T) {
	w, sock := startMockWriter(t)
	s := newTestServer(t, sock)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	s.clientMu.Lock()
	_ = s.client.Close()
	s.clientMu.Unlock()

	var issue proto.Issue
	if err := s.CallDaemon(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{ProjectID: "p1", Title: "n"}, &issue); err != nil {
		t.Fatalf("create after close: %v", err)
	}

	var keys []string
	for _, c := range w.snapshot() {
		if c.Method == proto.MethodIssueCreate {
			if c.IdempotencyKey == "" {
				t.Fatal("issue.create was sent without an idempotency_key")
			}
			keys = append(keys, c.IdempotencyKey)
		}
	}
	if len(keys) == 0 {
		t.Fatal("expected issue.create to reach the writer")
	}
	for _, k := range keys[1:] {
		if k != keys[0] {
			t.Fatalf("retry used a different idempotency_key: %v", keys)
		}
	}
}

func TestCallDaemonDoesNotRetryLabelAssign(t *testing.T) {
	w, sock := startMockWriter(t)
	s := newTestServer(t, sock)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	s.clientMu.Lock()
	_ = s.client.Close()
	s.clientMu.Unlock()

	err := s.CallDaemon(ctx, proto.MethodLabelAssign, proto.LabelAssignParams{IssueID: "i1", LabelIDs: []string{"l1"}}, nil)
	if err == nil {
		t.Fatal("expected unavailable error for non-idempotent mutation")
	}
	if !isUnavailable(err) {
		t.Fatalf("expected E_UNAVAILABLE, got %v", err)
	}
	for _, c := range w.snapshot() {
		if c.Method == proto.MethodLabelAssign {
			t.Fatal("label.assign must not be replayed after reconnect")
		}
	}
}

func TestEnsureDaemonConnectionUnavailableWhenDown(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "missing.sock"))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	err := s.ensureDaemonConnection(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected unavailable error")
	}
	if !isUnavailable(err) {
		t.Fatalf("expected E_UNAVAILABLE, got %v", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("down writer hung too long: %s", elapsed)
	}
}

func TestReconnectHonorsCanceledContext(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "missing.sock"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	err := s.reconnect(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected reconnect to fail on canceled context")
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("canceled reconnect hung: %s", elapsed)
	}
}
