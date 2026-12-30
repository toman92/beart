package client

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/toman92/beart/internal/proto"
)

// silentAfterHello accepts connections, completes session.hello, then never
// answers later frames. The socket stays open so the client sees a blackhole.
type silentServer struct {
	listener net.Listener
	hold     chan struct{}
}

func startSilentServer(t *testing.T) (*silentServer, string) {
	t.Helper()
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "silent.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ss := &silentServer{listener: ln, hold: make(chan struct{})}
	go ss.serve()
	t.Cleanup(func() {
		close(ss.hold)
		_ = ln.Close()
	})
	return ss, sockPath
}

func (ss *silentServer) serve() {
	for {
		conn, err := ss.listener.Accept()
		if err != nil {
			return
		}
		go ss.handle(conn)
	}
}

func (ss *silentServer) handle(conn net.Conn) {
	defer conn.Close()
	raw, err := proto.ReadFrame(conn)
	if err != nil {
		return
	}
	var req proto.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	result := SessionReadyResult{
		ProtocolVersion: 1,
		Server:          ClientInfo{Name: "beartd", Version: "0.1.0"},
		Actor:           proto.Actor{ID: "user-1", Name: "test", Kind: proto.ActorKindUser, Capabilities: proto.AllCapabilities()},
	}
	resp, _ := proto.NewSuccessResponse(req.ID, result)
	respRaw, _ := json.Marshal(resp)
	_ = proto.WriteFrame(conn, respRaw)
	<-ss.hold
}

func TestCall_SilentServerTimeoutMarksDead(t *testing.T) {
	_, sockPath := startSilentServer(t)

	cl, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = cl.Call(ctx, proto.MethodSessionPing, nil, nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected timeout from silent server")
	}
	if !IsConnectionError(err) {
		t.Fatalf("timeout should be a connection error, got %v", err)
	}
	if !cl.Dead() {
		t.Fatal("client should be marked dead after a timeout")
	}
	if elapsed > time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}

	err = cl.Call(context.Background(), proto.MethodSessionPing, nil, nil)
	if err == nil {
		t.Fatal("expected dead client to reject later calls")
	}
	if !errors.Is(err, ErrClientDead) && !IsConnectionError(err) {
		t.Fatalf("later call: %v", err)
	}
}

func TestCloseUnblocksReadFrame(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "block.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		accepted <- conn
	}()

	c, err := dial(sockPath, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	var serverConn net.Conn
	select {
	case serverConn = <-accepted:
	case <-time.After(time.Second):
		t.Fatal("accept timeout")
	}
	defer serverConn.Close()

	done := make(chan error, 1)
	go func() {
		_, err := c.ReadFrame()
		done <- err
	}()

	time.Sleep(20 * time.Millisecond)
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ReadFrame should fail after Close")
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not unblock ReadFrame")
	}
}

func TestCloseFailsPendingCall(t *testing.T) {
	_, sockPath := startSilentServer(t)

	cl, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- cl.Call(context.Background(), proto.MethodSessionPing, nil, nil)
	}()

	time.Sleep(30 * time.Millisecond)
	if err := cl.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("pending call should fail when the client closes")
		}
		if !IsConnectionError(err) {
			t.Fatalf("pending call error should be a connection error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not fail the pending call")
	}
	if !cl.Dead() {
		t.Fatal("client should be dead after Close")
	}
}

func TestReadLoopExitFailsPendingAndMarksDead(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "drop.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	drop := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		raw, err := proto.ReadFrame(conn)
		if err != nil {
			return
		}
		var req proto.Request
		_ = json.Unmarshal(raw, &req)
		result := SessionReadyResult{
			ProtocolVersion: 1,
			Server:          ClientInfo{Name: "beartd", Version: "0.1.0"},
			Actor:           proto.Actor{ID: "user-1", Name: "test", Kind: proto.ActorKindUser, Capabilities: proto.AllCapabilities()},
		}
		resp, _ := proto.NewSuccessResponse(req.ID, result)
		respRaw, _ := json.Marshal(resp)
		_ = proto.WriteFrame(conn, respRaw)
		<-drop
	}()

	cl, err := NewClient(sockPath, "test-token")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer cl.Close()

	errCh := make(chan error, 1)
	go func() {
		errCh <- cl.Call(context.Background(), proto.MethodSessionPing, nil, nil)
	}()
	time.Sleep(30 * time.Millisecond)
	close(drop)

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected pending call to fail when the read loop exits")
		}
	case <-time.After(time.Second):
		t.Fatal("read loop exit did not fail the pending call")
	}

	deadline := time.Now().Add(time.Second)
	for !cl.Dead() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !cl.Dead() {
		t.Fatal("client should be marked dead after the read loop exits")
	}
}
