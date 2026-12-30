package mcp

import (
	"context"
	"crypto/rand"
	"encoding/binary"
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
	timeouts   mcpTimeouts
	procCtx    context.Context

	keepaliveMu      sync.Mutex
	keepaliveStop    chan struct{}
	keepaliveDone    chan struct{}
	keepaliveStarted bool
	closeOnce        sync.Once
}

func NewServer() *Server {
	return &Server{
		transport: NewTransport(),
		tools:     make(map[string]*RegisteredTool),
		timeouts:  loadTimeouts(),
		procCtx:   context.Background(),
	}
}

func (s *Server) Run() error {
	return s.RunContext(context.Background())
}

func (s *Server) RunContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.procCtx = ctx
	s.timeouts = loadTimeouts()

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

	s.startKeepalive()
	s.transport.Log("waiting for MCP requests (daemon connect is lazy)")

	for {
		if err := ctx.Err(); err != nil {
			s.transport.Log("shutdown requested, pid=%d", os.Getpid())
			return nil
		}

		req, err := s.transport.ReadRequestContext(ctx)
		if err != nil {
			if ctx.Err() != nil {
				s.transport.Log("shutdown requested, pid=%d", os.Getpid())
				return nil
			}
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

func (s *Server) ensureTimeouts() {
	if s.timeouts.request > 0 && s.timeouts.ping > 0 && s.timeouts.keepalive > 0 &&
		s.timeouts.connect > 0 && s.timeouts.connectBudget > 0 && s.timeouts.connectBackoff > 0 &&
		s.timeouts.connectAttempts > 0 {
		return
	}
	loaded := loadTimeouts()
	if s.timeouts.request <= 0 {
		s.timeouts.request = loaded.request
	}
	if s.timeouts.ping <= 0 {
		s.timeouts.ping = loaded.ping
	}
	if s.timeouts.keepalive <= 0 {
		s.timeouts.keepalive = loaded.keepalive
	}
	if s.timeouts.connect <= 0 {
		s.timeouts.connect = loaded.connect
	}
	if s.timeouts.connectBudget <= 0 {
		s.timeouts.connectBudget = loaded.connectBudget
	}
	if s.timeouts.connectBackoff <= 0 {
		s.timeouts.connectBackoff = loaded.connectBackoff
	}
	if s.timeouts.connectAttempts <= 0 {
		s.timeouts.connectAttempts = loaded.connectAttempts
	}
}

func (s *Server) requestContext() (context.Context, context.CancelFunc) {
	s.ensureTimeouts()
	parent := s.procCtx
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, s.timeouts.request)
}

func (s *Server) handleRequest(req *proto.Request) error {
	ctx, cancel := s.requestContext()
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

func (s *Server) writeUnavailable(req *proto.Request, err error) error {
	return s.transport.WriteError(req.ID, MCPCodeInternalError, unavailable(err).Error(), map[string]any{
		"name": "E_UNAVAILABLE",
	})
}

func (s *Server) handleToolsList(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		return s.writeUnavailable(req, err)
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
		return s.transport.WriteResult(req.ID, unavailableResult(err))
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

func (s *Server) connect(ctx context.Context) error {
	s.ensureTimeouts()
	cl, err := client.NewClientDialContext(ctx, s.dialCfg, s.token)
	if err != nil {
		target := s.socketPath
		if s.dialCfg.Network == client.NetworkTLS {
			return fmt.Errorf("failed to connect to beart-server at %s: %w\nCheck BEART_REMOTE and that the server is reachable", target, err)
		}
		return fmt.Errorf("failed to connect to local tracker daemon at %s: %w\nPlease ensure the daemon is running using 'beartd daemon' or 'systemctl --user start beart-daemon'", target, err)
	}

	s.clientMu.Lock()
	old := s.client
	s.client = cl
	s.clientMu.Unlock()

	if old != nil {
		_ = old.Close()
		s.transport.Log("reconnected to daemon at %s", s.socketPath)
	} else {
		s.transport.Log("connected to daemon at %s", s.socketPath)
	}
	return nil
}

func (s *Server) connectWithRetry(ctx context.Context) error {
	if ctx == nil {
		ctx = s.procCtx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.ensureTimeouts()
	budgetCtx, cancel := context.WithTimeout(ctx, s.timeouts.connectBudget)
	defer cancel()

	backoff := s.timeouts.connectBackoff
	var lastErr error
	for attempt := 1; attempt <= s.timeouts.connectAttempts; attempt++ {
		if err := budgetCtx.Err(); err != nil {
			if lastErr != nil {
				return unavailable(lastErr)
			}
			return unavailable(err)
		}
		dialCtx, dialCancel := context.WithTimeout(budgetCtx, s.timeouts.connect)
		err := s.connect(dialCtx)
		dialCancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == s.timeouts.connectAttempts {
			break
		}
		s.transport.Log("daemon connect attempt %d/%d failed: %v", attempt, s.timeouts.connectAttempts, lastErr)
		jitter := backoffJitter(backoff)
		select {
		case <-budgetCtx.Done():
			return unavailable(lastErr)
		case <-time.After(backoff + jitter):
		}
		if backoff < 800*time.Millisecond {
			backoff *= 2
		}
	}
	return unavailable(lastErr)
}

func (s *Server) reconnect(ctx context.Context) error {
	s.transport.Log("daemon connection lost, reconnecting...")
	s.dropClient()
	return s.connectWithRetry(ctx)
}

func (s *Server) dropClient() {
	s.clientMu.Lock()
	old := s.client
	s.client = nil
	s.clientMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
}

func (s *Server) startKeepalive() {
	s.ensureTimeouts()
	s.keepaliveMu.Lock()
	if s.keepaliveStarted {
		s.keepaliveMu.Unlock()
		return
	}
	s.keepaliveStarted = true
	stop := make(chan struct{})
	done := make(chan struct{})
	s.keepaliveStop = stop
	s.keepaliveDone = done
	procCtx := s.procCtx
	if procCtx == nil {
		procCtx = context.Background()
	}
	interval := s.timeouts.keepalive
	s.keepaliveMu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-procCtx.Done():
				return
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(procCtx, s.timeouts.ping)
				err := s.pingDaemon(ctx)
				cancel()
				if err == nil {
					continue
				}
				if !client.IsConnectionError(err) && !isUnavailable(err) {
					s.transport.Log("keepalive ping failed: %v", err)
					continue
				}
				reconnCtx, reconnCancel := context.WithTimeout(procCtx, s.timeouts.connectBudget)
				if reconnErr := s.reconnect(reconnCtx); reconnErr != nil {
					s.transport.Log("keepalive reconnect failed: %v", reconnErr)
				} else {
					s.transport.Log("keepalive reconnect ok")
				}
				reconnCancel()
			}
		}
	}()
}

func (s *Server) stopKeepalive() {
	s.keepaliveMu.Lock()
	stop := s.keepaliveStop
	done := s.keepaliveDone
	if stop == nil {
		s.keepaliveMu.Unlock()
		return
	}
	s.keepaliveStop = nil
	s.keepaliveMu.Unlock()

	close(stop)
	if done != nil {
		<-done
	}
}

func (s *Server) pingDaemon(ctx context.Context) error {
	return s.withClient(func(cl *client.Client) error {
		if cl.Dead() {
			return client.ErrClientDead
		}
		return cl.Call(ctx, proto.MethodSessionPing, nil, nil)
	})
}

// ensureDaemonConnection verifies the daemon socket is alive and reconnects if needed.
func (s *Server) ensureDaemonConnection(ctx context.Context) error {
	s.ensureTimeouts()
	s.clientMu.Lock()
	cl := s.client
	s.clientMu.Unlock()
	if cl == nil || cl.Dead() {
		return s.connectWithRetry(ctx)
	}

	pingCtx, cancel := context.WithTimeout(ctx, s.timeouts.ping)
	err := s.pingDaemon(pingCtx)
	cancel()
	if err == nil {
		return nil
	}
	if !client.IsConnectionError(err) {
		return err
	}
	if reconnErr := s.reconnect(ctx); reconnErr != nil {
		return reconnErr
	}
	pingCtx, cancel = context.WithTimeout(ctx, s.timeouts.ping)
	defer cancel()
	if err := s.pingDaemon(pingCtx); err != nil {
		return unavailable(err)
	}
	return nil
}

func (s *Server) withClient(fn func(*client.Client) error) error {
	s.clientMu.Lock()
	cl := s.client
	s.clientMu.Unlock()
	if cl == nil {
		return unavailable(errors.New("daemon client not connected"))
	}
	return fn(cl)
}

func (s *Server) handleResourcesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleList(ctx, req)
}

func (s *Server) handleResourcesRead(ctx context.Context, req *proto.Request) error {
	if err := s.ensureDaemonConnection(ctx); err != nil {
		return s.writeUnavailable(req, err)
	}
	return s.resources.HandleRead(ctx, req)
}

func (s *Server) handleResourcesTemplatesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleTemplates(ctx, req)
}

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.dropClient()
		s.stopKeepalive()
	})
}

func (s *Server) CallDaemon(ctx context.Context, method string, params any, result any) error {
	s.ensureTimeouts()
	params = prepareCallParams(method, params)

	err := s.withClient(func(cl *client.Client) error {
		return cl.Call(ctx, method, params, result)
	})
	if err == nil {
		return nil
	}
	if !client.IsConnectionError(err) {
		s.transport.Log("daemon call %s failed: %v", method, err)
		return err
	}

	s.transport.Log("daemon call %s connection error, reconnecting: %v", method, err)
	if reconnErr := s.reconnect(ctx); reconnErr != nil {
		return reconnErr
	}
	if !methodSafeToRetry(method) {
		return unavailable(err)
	}

	s.transport.Log("daemon call %s retrying after reconnect", method)
	if retryErr := s.withClient(func(cl *client.Client) error {
		return cl.Call(ctx, method, params, result)
	}); retryErr != nil {
		if client.IsConnectionError(retryErr) {
			return unavailable(retryErr)
		}
		return retryErr
	}
	return nil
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

func backoffJitter(backoff time.Duration) time.Duration {
	span := backoff/2 + 1
	if span <= 1 {
		return 0
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0
	}
	return time.Duration(binary.LittleEndian.Uint64(buf[:]) % uint64(span))
}
