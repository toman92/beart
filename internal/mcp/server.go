package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

const (
	daemonKeepaliveInterval = 90 * time.Second
	daemonPingTimeout       = 10 * time.Second
	daemonConnectAttempts   = 5
	daemonConnectBackoff    = 200 * time.Millisecond
)

type Server struct {
	transport  *Transport
	client     *client.Client
	clientMu   sync.Mutex
	tools      map[string]*RegisteredTool
	resources  *ResourcesHandler
	ready      bool
	token      string
	socketPath string
	dialCfg    client.DialConfig

	keepaliveStop chan struct{}
	keepaliveDone chan struct{}
}

func NewServer() *Server {
	return &Server{
		transport: NewTransport(),
		tools:     make(map[string]*RegisteredTool),
	}
}

func (s *Server) Run() error {
	s.transport.Log("starting beart-mcp server version=%s pid=%d", ServerVersion, os.Getpid())
	defer s.Close()

	token := os.Getenv("BEART_AGENT_TOKEN")
	if token == "" {
		return fmt.Errorf("BEART_AGENT_TOKEN environment variable not set")
	}

	dialCfg, err := client.DialConfigFromEnv()
	if err != nil {
		return err
	}

	s.token = token
	s.dialCfg = dialCfg
	if dialCfg.Network == client.NetworkUnix {
		s.socketPath = dialCfg.Address
	} else {
		s.socketPath = dialCfg.Address // host:port for logging
	}

	RegisterTools(s)
	s.resources = NewResourcesHandler(s)

	s.transport.Log("waiting for MCP requests (daemon connect is lazy)")

	for {
		req, err := s.transport.ReadRequest()
		if err != nil {
			if err == io.EOF {
				s.transport.Log("stdin closed, shutting down pid=%d", os.Getpid())
				return nil
			}
			var parseErr *ParseRequestError
			if errors.As(err, &parseErr) {
				s.transport.Log("invalid JSON-RPC request: %v", parseErr.Err)
				if len(parseErr.ID) > 0 && string(parseErr.ID) != "null" {
					if werr := s.transport.WriteError(parseErr.ID, MCPCodeParseError, "Parse error", nil); werr != nil {
						s.transport.Log("write parse error response: %v", werr)
					}
				}
				continue
			}
			var skipErr *SkipLineError
			if errors.As(err, &skipErr) {
				s.transport.Log("skipped oversized stdin line: %v", skipErr.Err)
				continue
			}
			return fmt.Errorf("read request: %w", err)
		}

		if req.IsNotification() {
			s.transport.Log("notification: %s", req.Method)
			s.handleNotification(req)
			continue
		}

		s.transport.Log("request: %s id=%s", req.Method, string(req.ID))
		if err := s.handleRequest(req); err != nil {
			s.transport.Log("handle request %s: %v", req.Method, err)
		}
	}
}

func (s *Server) handleNotification(req *proto.Request) {
	switch req.Method {
	case "notifications/initialized":
		s.transport.Log("MCP initialized")
		s.ready = true
	case "notifications/cancelled":
		// Host cancelled an in-flight request; no response required.
		s.transport.Log("request cancelled by host")
	case "notifications/progress":
		// Progress updates from host; ignore.
	default:
		s.transport.Log("unknown notification: %s", req.Method)
	}
}

func (s *Server) handleRequest(req *proto.Request) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	switch req.Method {
	case "initialize":
		return s.handleInitialize(ctx, req)
	case "ping":
		return s.handlePing(ctx, req)
	case "tools/list":
		return s.handleToolsList(ctx, req)
	case "tools/call":
		return s.handleToolsCall(ctx, req)
	case "resources/list":
		return s.handleResourcesList(ctx, req)
	case "resources/read":
		return s.handleResourcesRead(ctx, req)
	case "resources/templates/list":
		return s.handleResourcesTemplatesList(ctx, req)
	default:
		s.transport.Log("unknown method: %s", req.Method)
		return s.transport.WriteError(req.ID, MCPCodeMethodNotFound, fmt.Sprintf("Method not found: %s", req.Method), nil)
	}
}

func (s *Server) handlePing(ctx context.Context, req *proto.Request) error {
	return s.transport.WriteResult(req.ID, map[string]any{})
}

func (s *Server) handleInitialize(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		// Do not fail initialize — keep the stdio session alive so the host can retry.
		s.transport.Log("daemon unavailable at initialize: %v", err)
	}

	var params InitializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return s.transport.WriteError(req.ID, MCPCodeInvalidParams, "Invalid initialize params", nil)
		}
	}

	ver := params.ProtocolVersion
	if ver == "" {
		ver = MCPProtocolVersion
	}

	result := InitializeResult{
		ProtocolVersion: ver,
		Capabilities: ServerCaps{
			Tools:     &ToolsCap{},
			Resources: &ResourcesCap{},
		},
		ServerInfo: ServerInfo{
			Name:    ServerName,
			Version: ServerVersion,
		},
	}

	return s.transport.WriteResult(req.ID, result)
}

func (s *Server) handleToolsList(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		return s.transport.WriteError(req.ID, MCPCodeInternalError, fmt.Sprintf("daemon unavailable: %v", err), nil)
	}

	// List every registered tool. Capability enforcement happens on tools/call and in
	// the daemon — hosts like Cursor cache tools/list and may not refresh after cap
	// upgrades, so hiding tools here causes stale 27-tool snapshots.
	defs := make([]ToolDefinition, 0, len(s.tools))
	for _, t := range s.tools {
		defs = append(defs, t.Definition)
	}

	actor := s.Actor()
	callable := 0
	for _, t := range s.tools {
		if t.CapabilityMethod == "" || actor.Capabilities.IsAllowed(t.CapabilityMethod) {
			callable++
		}
	}
	s.transport.Log("tools/list count=%d callable=%d actor=%s", len(defs), callable, actor.Name)

	return s.transport.WriteResult(req.ID, ListToolsResult{Tools: defs})
}

func (s *Server) handleToolsCall(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		return s.transport.WriteError(req.ID, MCPCodeInternalError, fmt.Sprintf("daemon unavailable: %v", err), nil)
	}

	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return s.transport.WriteError(req.ID, MCPCodeInvalidParams, "Invalid tools/call params", nil)
	}

	tool, ok := s.tools[params.Name]
	if !ok {
		return s.transport.WriteError(req.ID, MCPCodeMethodNotFound, fmt.Sprintf("Tool not found: %s", params.Name), nil)
	}

	if tool.CapabilityMethod != "" && !s.Actor().Capabilities.IsAllowed(tool.CapabilityMethod) {
		return s.transport.WriteError(req.ID, MCPCodeMethodNotFound, fmt.Sprintf("Tool not found: %s", params.Name), nil)
	}

	if params.Arguments == nil {
		params.Arguments = make(map[string]any)
	}

	start := time.Now()
	result := tool.Handler(ctx, s, params.Arguments)
	elapsed := time.Since(start)

	if result == nil {
		s.transport.Log("tool %s failed (nil result) duration=%s", params.Name, elapsed)
		return s.transport.WriteError(req.ID, MCPCodeInternalError, "Tool execution failed", nil)
	}
	if result.IsError {
		s.transport.Log("tool %s business_error duration=%s", params.Name, elapsed)
	} else {
		s.transport.Log("tool %s ok duration=%s", params.Name, elapsed)
	}

	return s.transport.WriteResult(req.ID, result)
}

func (s *Server) connect() error {
	cl, err := client.NewClientDial(s.dialCfg, s.token)
	if err != nil {
		target := s.socketPath
		if s.dialCfg.Network == client.NetworkTLS {
			return fmt.Errorf("failed to connect to beart-server at %s: %w\nCheck BEART_REMOTE and that the server is reachable", target, err)
		}
		return fmt.Errorf("failed to connect to local tracker daemon at %s: %w\nPlease ensure the daemon is running using 'beartd daemon' or 'systemctl --user start beart-daemon'", target, err)
	}

	hadClient := false
	s.clientMu.Lock()
	old := s.client
	hadClient = old != nil
	s.client = cl
	s.clientMu.Unlock()

	if old != nil {
		_ = old.Close()
		s.transport.Log("reconnected to daemon at %s", s.socketPath)
	} else {
		s.transport.Log("connected to daemon at %s", s.socketPath)
	}
	if !hadClient {
		s.startKeepalive()
	}
	return nil
}

func (s *Server) connectWithRetry(ctx context.Context) error {
	backoff := daemonConnectBackoff
	var lastErr error
	for attempt := 1; attempt <= daemonConnectAttempts; attempt++ {
		if err := s.connect(); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == daemonConnectAttempts {
			break
		}
		s.transport.Log("daemon connect attempt %d/%d failed: %v", attempt, daemonConnectAttempts, lastErr)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 2*time.Second {
			backoff *= 2
		}
	}
	return lastErr
}

func (s *Server) reconnect() error {
	s.transport.Log("daemon connection lost, reconnecting...")
	return s.connectWithRetry(context.Background())
}

func (s *Server) startKeepalive() {
	s.stopKeepalive()

	stop := make(chan struct{})
	done := make(chan struct{})
	s.keepaliveStop = stop
	s.keepaliveDone = done

	go func() {
		defer close(done)
		ticker := time.NewTicker(daemonKeepaliveInterval)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), daemonPingTimeout)
				err := s.pingDaemon(ctx)
				cancel()
				if err == nil {
					continue
				}
				if !client.IsConnectionError(err) {
					s.transport.Log("keepalive ping failed: %v", err)
					continue
				}
				if reconnErr := s.reconnect(); reconnErr != nil {
					s.transport.Log("keepalive reconnect failed: %v", reconnErr)
				} else {
					s.transport.Log("keepalive reconnect ok")
				}
			}
		}
	}()
}

func (s *Server) stopKeepalive() {
	if s.keepaliveStop == nil {
		return
	}
	close(s.keepaliveStop)
	<-s.keepaliveDone
	s.keepaliveStop = nil
	s.keepaliveDone = nil
}

func (s *Server) pingDaemon(ctx context.Context) error {
	return s.withClient(func(cl *client.Client) error {
		return cl.Call(ctx, proto.MethodSessionPing, nil, nil)
	})
}

// ensureDaemonConnection verifies the daemon socket is alive and reconnects if needed.
func (s *Server) ensureDaemonConnection(ctx context.Context) error {
	s.clientMu.Lock()
	hasClient := s.client != nil
	s.clientMu.Unlock()
	if !hasClient {
		return s.connectWithRetry(ctx)
	}

	err := s.pingDaemon(ctx)
	if err == nil {
		return nil
	}
	if !client.IsConnectionError(err) {
		return err
	}
	if reconnErr := s.reconnect(); reconnErr != nil {
		return reconnErr
	}
	return s.pingDaemon(ctx)
}

func (s *Server) withClient(fn func(*client.Client) error) error {
	s.clientMu.Lock()
	cl := s.client
	s.clientMu.Unlock()
	if cl == nil {
		return errors.New("daemon client not connected")
	}
	return fn(cl)
}

func (s *Server) handleResourcesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleList(ctx, req)
}

func (s *Server) handleResourcesRead(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		return s.transport.WriteError(req.ID, MCPCodeInternalError, fmt.Sprintf("daemon unavailable: %v", err), nil)
	}
	return s.resources.HandleRead(ctx, req)
}

func (s *Server) handleResourcesTemplatesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleTemplates(ctx, req)
}

func (s *Server) Close() {
	s.stopKeepalive()
	s.clientMu.Lock()
	if s.client != nil {
		_ = s.client.Close()
		s.client = nil
	}
	s.clientMu.Unlock()
}

func (s *Server) CallDaemon(ctx context.Context, method string, params any, result any) error {
	err := s.withClient(func(cl *client.Client) error {
		return cl.Call(ctx, method, params, result)
	})
	if err == nil || !client.IsConnectionError(err) {
		if err != nil {
			s.transport.Log("daemon call %s failed: %v", method, err)
		}
		return err
	}

	s.transport.Log("daemon call %s connection error, retrying after reconnect: %v", method, err)
	if reconnErr := s.reconnect(); reconnErr != nil {
		return fmt.Errorf("reconnect failed: %w", reconnErr)
	}

	return s.withClient(func(cl *client.Client) error {
		return cl.Call(ctx, method, params, result)
	})
}

func (s *Server) Actor() proto.Actor {
	s.clientMu.Lock()
	cl := s.client
	s.clientMu.Unlock()
	if cl == nil {
		return proto.Actor{}
	}
	return cl.Actor()
}
