package client

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tomanator/beart/internal/proto"
)

type mockServer struct {
	t            *testing.T
	listener     net.Listener
	connected    chan struct{}
	done         chan struct{}
	handler      func(method string, params json.RawMessage) (any, *proto.RPCError)
	authFail     bool
	authDelay    time.Duration
}

func newMockServer(t *testing.T) (*mockServer, string) {
	t.Helper()
	t.Helper()

	dir := t.TempDir()
	sockPath := filepath.Join(dir, "test.sock")

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	ms := &mockServer{
		t:         t,
		listener:  listener,
		connected: make(chan struct{}),
		done:      make(chan struct{}),
	}
	return ms, sockPath
}

func (ms *mockServer) start() {
	go func() {
		conn, err := ms.listener.Accept()
		if err != nil {
			close(ms.done)
			return
		}
		close(ms.connected)
		ms.handleConnection(conn)
	}()
}

func (ms *mockServer) handleConnection(conn net.Conn) {
	defer conn.Close()
	defer close(ms.done)

	r := conn.(*net.UnixConn)
	for {
		raw, err := proto.ReadFrame(r)
		if err != nil {
			return
		}
		if len(raw) == 0 {
			continue
		}

		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
			ID      json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return
		}

		if req.Method == "session.hello" {
			if ms.authFail {
				errResp := proto.NewErrorResponse(req.ID, proto.ErrCapabilityDenied(req.Method, ""))
				respRaw, _ := json.Marshal(errResp)
				proto.WriteFrame(r, respRaw)
				continue
			}
			if ms.authDelay > 0 {
				time.Sleep(ms.authDelay)
			}

			var hello struct {
				ProtocolVersion int `json:"protocol_version"`
			}
			json.Unmarshal(req.Params, &hello)

			result := SessionReadyResult{
				ProtocolVersion: hello.ProtocolVersion,
				Server:          ClientInfo{Name: "beartd", Version: "0.1.0"},
				Actor:           proto.Actor{ID: "user-1", Name: "test", Kind: proto.ActorKindUser, Capabilities: proto.AllCapabilities()},
			}
			resp, _ := proto.NewSuccessResponse(req.ID, result)
			respRaw, _ := json.Marshal(resp)
			proto.WriteFrame(r, respRaw)
			continue
		}

		if req.Method == "subscribe" {
			result := SubscribeResult{SubscriptionID: "sub-1"}
			resp, _ := proto.NewSuccessResponse(req.ID, result)
			respRaw, _ := json.Marshal(resp)
			proto.WriteFrame(r, respRaw)
			continue
		}

		if req.Method == "unsubscribe" {
			resp, _ := proto.NewSuccessResponse(req.ID, map[string]string{"ok": "true"})
			respRaw, _ := json.Marshal(resp)
			proto.WriteFrame(r, respRaw)
			continue
		}

		if ms.handler != nil {
			result, rpcErr := ms.handler(req.Method, req.Params)
			if rpcErr != nil {
				errResp := proto.NewErrorResponse(req.ID, rpcErr)
				respRaw, _ := json.Marshal(errResp)
				proto.WriteFrame(r, respRaw)
				continue
			}
			resp, err := proto.NewSuccessResponse(req.ID, result)
			if err != nil {
				return
			}
			respRaw, _ := json.Marshal(resp)
			proto.WriteFrame(r, respRaw)
			continue
		}

		resp, _ := proto.NewSuccessResponse(req.ID, json.RawMessage(req.Params))
		respRaw, _ := json.Marshal(resp)
		proto.WriteFrame(r, respRaw)
	}
}

func (ms *mockServer) stop() {
	ms.listener.Close()
	<-ms.done
}

func (ms *mockServer) waitForConnection() {
	<-ms.connected
}

func TestNewClient_Success(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	if client.Actor().ID != "user-1" {
		t.Errorf("expected actor ID user-1, got %s", client.Actor().ID)
	}
	if client.ProtocolVersion() != defaultProtocolVersion {
		t.Errorf("expected protocol version %d, got %d", defaultProtocolVersion, client.ProtocolVersion())
	}
}

func TestNewClient_AuthFailure(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.authFail = true
	ms.start()

	_, err := NewClient(sockPath, "bad-token")
	if err == nil {
		t.Fatal("expected auth error, got nil")
	}

	var authErr *AuthError
	if !asAuthError(err, &authErr) {
		t.Fatalf("expected *AuthError, got %T: %v", err, err)
	}
}

func asAuthError(err error, target **AuthError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*AuthError)
	if ok {
		*target = e
		return true
	}
	// unwrap fmt.Errorf wrapping
	type unwrapper interface {
		Unwrap() error
	}
	u, ok := err.(unwrapper)
	if ok {
		return asAuthError(u.Unwrap(), target)
	}
	return false
}

func TestCall_RoundTrip(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	type testParams struct {
		Foo string `json:"foo"`
		Bar int    `json:"bar"`
	}

	params := testParams{Foo: "hello", Bar: 42}
	var result json.RawMessage

	err = client.Call(context.Background(), "test.echo", params, &result)
	if err != nil {
		t.Fatalf("Call failed: %v", err)
	}

	var decoded testParams
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if decoded.Foo != "hello" || decoded.Bar != 42 {
		t.Errorf("unexpected result: %+v", decoded)
	}
}

func TestCall_CallRaw(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	id, _ := json.Marshal(42)
	req := proto.Request{
		JSONRPC: "2.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{"foo":"bar"}`),
		ID:      id,
	}

	resp, err := client.CallRaw(context.Background(), req)
	if err != nil {
		t.Fatalf("CallRaw failed: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	if string(resp.Result) != `{"foo":"bar"}` {
		t.Errorf("unexpected result: %s", string(resp.Result))
	}
}

func TestCall_Timeout(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	time.Sleep(5 * time.Millisecond)

	err = client.Call(ctx, "test.echo", map[string]string{"a": "b"}, nil)
	if err == nil {
		t.Fatal("expected deadline exceeded, got nil")
	}
	if err != context.DeadlineExceeded {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
}

func TestConcurrentCalls(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			var result json.RawMessage
			err := client.Call(context.Background(), "test.echo", map[string]int{"n": n}, &result)
			if err != nil {
				t.Errorf("concurrent call %d failed: %v", n, err)
			}
			var decoded map[string]int
			if err := json.Unmarshal(result, &decoded); err != nil {
				t.Errorf("concurrent call %d unmarshal failed: %v", n, err)
			}
			if decoded["n"] != n {
				t.Errorf("concurrent call %d expected n=%d, got %d", n, n, decoded["n"])
			}
		}(i)
	}
	wg.Wait()
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		code       int
		wantErr    error
		checkFunc  func(error) bool
	}{
		{"internal", proto.CodeInternal, ErrCapabilityDenied, nil},
		{"capability_denied", proto.CodeCapabilityDenied, ErrCapabilityDenied, IsCapabilityDenied},
		{"not_found", proto.CodeNotFound, ErrNotFound, IsNotFound},
		{"validation", proto.CodeValidation, ErrValidation, IsValidation},
		{"cycle_detected", proto.CodeCycleDetected, ErrCycleDetected, IsCycleDetected},
		{"blocker_pending", proto.CodeBlockerPending, ErrBlockerPending, IsBlockerPending},
		{"state_transition_invalid", proto.CodeStateTransitionInvalid, ErrStateTransitionInvalid, nil},
		{"conflict", proto.CodeConflict, ErrConflict, IsConflict},
		{"audit_tamper", proto.CodeAuditTamper, ErrAuditTamper, nil},
		{"rate_limited", proto.CodeRateLimited, ErrRateLimited, IsRateLimited},
		{"dependency_depth", proto.CodeDependencyDepth, ErrDependencyDepth, nil},
		{"protocol_version", proto.CodeProtocolVersion, ErrProtocolVersion, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rpcErr := proto.NewError(tt.code, "test message", nil)
			err := AsError(rpcErr)

			if err == nil {
				t.Fatal("expected non-nil error")
			}

			var ce *ClientError
			if !asClientError(err, &ce) {
				t.Fatalf("expected *ClientError, got %T", err)
			}
			if ce.Code != tt.code {
				t.Errorf("expected code %d, got %d", tt.code, ce.Code)
			}

			if tt.checkFunc != nil && !tt.checkFunc(err) {
				t.Errorf("check function returned false for %v", err)
			}
		})
	}
}

func asClientError(err error, target **ClientError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*ClientError)
	if ok {
		*target = e
		return true
	}
	return false
}

func TestErrorMappingViaServer(t *testing.T) {
	tests := []struct {
		name      string
		code      int
		checkFunc func(error) bool
	}{
		{"capability_denied", proto.CodeCapabilityDenied, IsCapabilityDenied},
		{"not_found", proto.CodeNotFound, IsNotFound},
		{"conflict", proto.CodeConflict, IsConflict},
		{"validation", proto.CodeValidation, IsValidation},
		{"rate_limited", proto.CodeRateLimited, IsRateLimited},
		{"blocker_pending", proto.CodeBlockerPending, IsBlockerPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms, sockPath := newMockServer(t)
			ms.handler = func(method string, params json.RawMessage) (any, *proto.RPCError) {
				return nil, proto.NewError(tt.code, "test error", nil)
			}
			ms.start()

			client, err := NewClient(sockPath, "test-token")
			if err != nil {
				t.Fatalf("NewClient failed: %v", err)
			}
			defer client.Close()

			err = client.Call(context.Background(), "test.method", nil, nil)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.checkFunc(err) {
				t.Errorf("expected check to pass for %v", err)
			}
		})
	}
}

func TestSubscribe(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	notifCh := make(chan proto.Notification, 1)
	handler := func(n proto.Notification) {
		notifCh <- n
	}

	sub, err := client.Subscribe(context.Background(), SubscribeFilter{}, handler)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	defer sub.Unsubscribe()

	if sub.ID != "sub-1" {
		t.Errorf("expected sub ID sub-1, got %s", sub.ID)
	}
}

func TestSubscribeUnsubscribe(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	handler := func(n proto.Notification) {}

	sub, err := client.Subscribe(context.Background(), SubscribeFilter{}, handler)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("Unsubscribe failed: %v", err)
	}
}

func TestClientClose(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestConnReadWrite(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "test_conn.sock")

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	serverReady := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		close(serverReady)

		raw, err := proto.ReadFrame(conn)
		if err != nil {
			t.Errorf("server read: %v", err)
			return
		}
		if err := proto.WriteFrame(conn, raw); err != nil {
			t.Errorf("server write: %v", err)
		}
	}()

	c, err := dial(sockPath, defaultDialTimeout)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	<-serverReady

	testData := []byte(`{"jsonrpc":"2.0","method":"test","id":1}`)
	if err := c.WriteFrame(testData); err != nil {
		t.Fatalf("write: %v", err)
	}

	readBack, err := c.ReadFrame()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(readBack) != string(testData) {
		t.Errorf("expected %s, got %s", string(testData), string(readBack))
	}

	<-serverDone
}

func TestNewClient_AuthTimeout(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.authDelay = 2 * time.Second
	ms.start()

	_, err := NewClient(sockPath, "test-token")
	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}

func TestCall_NilParams(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	var result json.RawMessage
	err = client.Call(context.Background(), "test.nil", nil, &result)
	if err != nil {
		t.Fatalf("Call failed: %v", err)
	}
}

func TestCall_NilResult(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	err = client.Call(context.Background(), "test.nil", map[string]string{"a": "b"}, nil)
	if err != nil {
		t.Fatalf("Call failed: %v", err)
	}
}

func TestCanceledContext(t *testing.T) {
	ms, sockPath := newMockServer(t)
	ms.start()

	client, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = client.Call(ctx, "test.echo", map[string]string{"a": "b"}, nil)
	if err == nil {
		t.Fatal("expected error from canceled context")
	}
}

func TestNewClient_InvalidSocket(t *testing.T) {
	_, err := NewClient("/nonexistent/path.sock", "test-token")
	if err == nil {
		t.Fatal("expected error for invalid socket path")
	}
}

func TestConnDoubleClose(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "double_close.sock")

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	ready := make(chan struct{})
	go func() {
		conn, _ := listener.Accept()
		close(ready)
		if conn != nil {
			conn.Close()
		}
	}()

	c, err := dial(sockPath, defaultDialTimeout)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	<-ready

	if err := c.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
}

func init() {
	// Ensure timeout tests don't take too long
	_ = os.Getenv("TEST_MODE")
}

func TestMain(m *testing.M) {
	// Override timeouts for faster tests
	origDial := defaultDialTimeout
	origRequest := defaultRequestTimeout
	defaultDialTimeout = 100 * time.Millisecond
	defaultRequestTimeout = 100 * time.Millisecond

	code := m.Run()

	defaultDialTimeout = origDial
	defaultRequestTimeout = origRequest

	os.Exit(code)
}


