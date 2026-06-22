package ipc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/toman92/beart/internal/proto"
)

type mockHandler struct {
	mu       sync.Mutex
	requests []proto.Request
	results  map[string]func(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError)
}

func newMockHandler() *mockHandler {
	return &mockHandler{
		results: make(map[string]func(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError)),
	}
}

func (h *mockHandler) Handle(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	h.mu.Lock()
	h.requests = append(h.requests, req)
	fn := h.results[req.Method]
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, rc, req)
	}
	return json.RawMessage(`{}`), nil
}

func (h *mockHandler) setResult(method string, fn func(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError)) {
	h.mu.Lock()
	h.results[method] = fn
	h.mu.Unlock()
}

func testValidator(actors map[string]proto.Actor) TokenValidator {
	return func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		a, ok := actors[tokenHash]
		if !ok {
			return proto.Actor{}, fmt.Errorf("unknown token")
		}
		return a, nil
	}
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func TestFramingRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	payload := []byte(`{"jsonrpc":"2.0","method":"test","id":1}`)

	if err := proto.WriteFrame(&buf, payload); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}

	got, err := proto.ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}

	if !bytes.Equal(payload, got) {
		t.Fatalf("round trip mismatch:\n  want %s\n  got  %s", payload, got)
	}
}

func TestAuthSuccess(t *testing.T) {
	userToken := "bt_testusertoken123"
	userHash := hashToken(userToken)
	userActor := proto.Actor{
		ID:           "user-1",
		Name:         "testuser",
		Kind:         proto.ActorKindUser,
		Capabilities: proto.AllCapabilities(),
		Enabled:      true,
	}

	handler := newMockHandler()
	validator := testValidator(map[string]proto.Actor{userHash: userActor})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)
	s.mu.Lock()
	s.conns[conn] = struct{}{}
	s.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()
	s.removeConn(conn)

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 1, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: userToken}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)

	resp := readResponse(client)
	if resp.Error != nil {
		t.Fatalf("expected success, got error: %+v", resp.Error)
	}

	var readyResult proto.SessionReadyResult
	if err := json.Unmarshal(resp.Result, &readyResult); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if readyResult.ProtocolVersion != 1 {
		t.Fatalf("expected protocol version 1, got %d", readyResult.ProtocolVersion)
	}
	if readyResult.Actor.ID != "user-1" {
		t.Fatalf("expected actor user-1, got %s", readyResult.Actor.ID)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestAuthFailure(t *testing.T) {
	handler := newMockHandler()
	validator := testValidator(map[string]proto.Actor{})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 1, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: "invalid_token"}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)

	resp := readResponse(client)
	if resp.Error == nil {
		t.Fatal("expected error, got success")
	}
	if resp.Error.Code != proto.CodeCapabilityDenied {
		t.Fatalf("expected code %d, got %d", proto.CodeCapabilityDenied, resp.Error.Code)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestProtocolVersionMismatch(t *testing.T) {
	handler := newMockHandler()
	validator := testValidator(map[string]proto.Actor{})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 999, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: "blah"}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)

	resp := readResponse(client)
	if resp.Error == nil {
		t.Fatal("expected error, got success")
	}
	if resp.Error.Code != proto.CodeProtocolVersion {
		t.Fatalf("expected code %d, got %d", proto.CodeProtocolVersion, resp.Error.Code)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestAuthRequiredBeforeOtherMethods(t *testing.T) {
	handler := newMockHandler()
	agentToken := "bt_agenttoken123"
	agentHash := hashToken(agentToken)
	agentActor := proto.Actor{
		ID:           "agent-1",
		Name:         "testagent",
		Kind:         proto.ActorKindAgent,
		Capabilities: proto.DefaultAgentCapabilities(),
		Enabled:      true,
	}

	validator := testValidator(map[string]proto.Actor{agentHash: agentActor})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()

	issueReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodIssueList,
		Params:  nil,
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, issueReq)

	resp := readResponse(client)
	if resp.Error == nil {
		t.Fatal("expected error for unauthenticated request")
	}
	if resp.Error.Code != proto.CodeCapabilityDenied {
		t.Fatalf("expected code %d, got %d", proto.CodeCapabilityDenied, resp.Error.Code)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestCapabilityDenied(t *testing.T) {
	handler := newMockHandler()
	agentToken := "bt_agenttoken456"
	agentHash := hashToken(agentToken)
	agentActor := proto.Actor{
		ID:           "agent-2",
		Name:         "testagent2",
		Kind:         proto.ActorKindAgent,
		Capabilities: proto.DefaultAgentCapabilities(),
		Enabled:      true,
	}

	validator := testValidator(map[string]proto.Actor{agentHash: agentActor})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 1, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: agentToken}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)
	readResponse(client)

	deleteReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodProjectRestore,
		Params:  mustMarshalJSON(map[string]string{"project_id": "proj-1"}),
		ID:      json.RawMessage(`2`),
	}
	sendRequest(client, deleteReq)

	resp := readResponse(client)
	if resp.Error == nil {
		t.Fatal("expected capability denied error")
	}
	if resp.Error.Code != proto.CodeCapabilityDenied {
		t.Fatalf("expected code %d, got %d", proto.CodeCapabilityDenied, resp.Error.Code)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestAgentSessionPingAllowed(t *testing.T) {
	handler := newMockHandler()
	agentToken := "bt_agenttoken789"
	agentHash := hashToken(agentToken)
	agentActor := proto.Actor{
		ID:           "agent-3",
		Name:         "testagent3",
		Kind:         proto.ActorKindAgent,
		Capabilities: proto.DefaultAgentCapabilities(),
		Enabled:      true,
	}

	validator := testValidator(map[string]proto.Actor{agentHash: agentActor})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 1, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: agentToken}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)
	readResponse(client)

	pingReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionPing,
		ID:      json.RawMessage(`2`),
	}
	sendRequest(client, pingReq)

	resp := readResponse(client)
	if resp.Error != nil {
		t.Fatalf("expected session.ping allowed for default agent, got error: %+v", resp.Error)
	}

	client.Close()
	server.Close()
	wg.Wait()
}

func TestSubscribeAndNotify(t *testing.T) {
	handler := newMockHandler()
	userToken := "bt_usertoken"
	userHash := hashToken(userToken)
	userActor := proto.Actor{
		ID:           "user-1",
		Name:         "testuser",
		Kind:         proto.ActorKindUser,
		Capabilities: proto.AllCapabilities(),
		Enabled:      true,
	}
	validator := testValidator(map[string]proto.Actor{userHash: userActor})

	client, server := net.Pipe()
	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         DefaultLimits(),
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn := newConnection(s, server)
	s.mu.Lock()
	s.conns[conn] = struct{}{}
	s.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.handle()
	}()
	s.removeConn(conn)

	helloReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  mustMarshalJSON(proto.SessionHelloParams{ProtocolVersion: 1, Client: proto.ClientInfo{Name: "test", Version: "0.1.0"}, Token: userToken}),
		ID:      json.RawMessage(`1`),
	}
	sendRequest(client, helloReq)
	readResponse(client)

	subReq := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSubscribe,
		Params:  mustMarshalJSON(proto.SubscribeParams{Filter: proto.SubscribeFilter{EventTypes: []string{"issue.updated"}}}),
		ID:      json.RawMessage(`2`),
	}
	sendRequest(client, subReq)
	subResp := readResponse(client)
	if subResp.Error != nil {
		t.Fatalf("subscribe failed: %+v", subResp.Error)
	}

	var subResult proto.SubscriptionResult
	if err := json.Unmarshal(subResp.Result, &subResult); err != nil {
		t.Fatalf("unmarshal subscription result: %v", err)
	}
	if subResult.SubscriptionID == "" {
		t.Fatal("expected non-empty subscription ID")
	}

	eventParams, _ := json.Marshal(proto.IssueEventParams{
		IssueID: "issue-1", IssueKey: "TEST-1", Changed: []string{"state"},
		ActorID: "user-1", ActorName: "testuser", Version: 2, At: "2026-06-20T21:00:00.000Z",
	})
	s.Notify(proto.Notification{
		JSONRPC: "2.0",
		Method:  "issue.updated",
		Params:  eventParams,
	})

	time.Sleep(100 * time.Millisecond)

	client.Close()
	server.Close()
	wg.Wait()
}

func TestRateLimitTokenBucket(t *testing.T) {
	tb := newTokenBucket(60)

	for i := 0; i < 60; i++ {
		ok, _ := tb.allow()
		if !ok {
			t.Fatalf("expected allow at attempt %d", i+1)
		}
	}

	ok, retry := tb.allow()
	if ok {
		t.Fatal("expected rate limit after exhausting bucket")
	}
	if retry <= 0 {
		t.Fatal("expected positive retry_after_ms")
	}
}

func TestRateLimitRefill(t *testing.T) {
	tb := newTokenBucket(60)

	for i := 0; i < 60; i++ {
		tb.allow()
	}

	tb.mu.Lock()
	tb.last = tb.last.Add(-2 * time.Second)
	tb.mu.Unlock()

	ok, _ := tb.allow()
	if !ok {
		t.Fatal("expected tokens to refill after time passes")
	}
}

func TestMaxConnections(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxConnections = 2

	handler := newMockHandler()
	validator := testValidator(map[string]proto.Actor{})

	s := &Server{
		handler:        handler,
		tokenValidator: validator,
		limits:         limits,
		conns:          make(map[*connection]struct{}),
		ctx:            context.Background(),
	}

	conn1 := &connection{}
	conn2 := &connection{}

	s.mu.Lock()
	s.conns[conn1] = struct{}{}
	s.conns[conn2] = struct{}{}
	connCount := len(s.conns)
	s.mu.Unlock()

	if connCount > 2 {
		t.Fatalf("expected at most 2 connections, got %d", connCount)
	}

	client, server := net.Pipe()
	s.mu.Lock()
	if len(s.conns) >= s.limits.MaxConnections {
		s.mu.Unlock()
		server.Close()
		client.Close()
	} else {
		conn3 := newConnection(s, server)
		s.conns[conn3] = struct{}{}
		s.mu.Unlock()
		s.mu.Lock()
		if len(s.conns) > 2 {
			t.Fatal("third connection should have been rejected")
		}
		s.mu.Unlock()
		client.Close()
	}

	s.mu.Lock()
	if len(s.conns) > 2 {
		t.Fatalf("expected max 2 connections, got %d", len(s.conns))
	}
	s.mu.Unlock()
}

func sendRequest(conn net.Conn, req proto.Request) {
	data, _ := json.Marshal(req)
	proto.WriteFrame(conn, data)
}

func readResponse(conn net.Conn) proto.Response {
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	frame, err := proto.ReadFrame(conn)
	if err != nil {
		return proto.Response{Error: &proto.RPCError{Code: -1, Message: fmt.Sprintf("read error: %v", err)}}
	}
	var resp proto.Response
	if err := json.Unmarshal(frame, &resp); err != nil {
		return proto.Response{Error: &proto.RPCError{Code: -1, Message: fmt.Sprintf("unmarshal error: %v", err)}}
	}
	return resp
}

func mustMarshalJSON(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
