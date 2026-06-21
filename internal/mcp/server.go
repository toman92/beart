package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

type Server struct {
	transport  *Transport
	client     *client.Client
	tools      map[string]*RegisteredTool
	resources  *ResourcesHandler
	ready      bool
	token      string
	socketPath string
}

func NewServer() *Server {
	return &Server{
		transport: NewTransport(),
		tools:     make(map[string]*RegisteredTool),
	}
}

func (s *Server) Run() error {
	s.transport.Log("starting beart-mcp server")

	token := os.Getenv("BEART_AGENT_TOKEN")
	if token == "" {
		return fmt.Errorf("BEART_AGENT_TOKEN environment variable not set")
	}

	socketPath := os.Getenv("BEART_SOCKET_PATH")
	if socketPath == "" {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" {
			return fmt.Errorf("neither BEART_SOCKET_PATH nor XDG_RUNTIME_DIR is set")
		}
		socketPath = runtimeDir + "/local-tracker/core.sock"
	}

	s.token = token
	s.socketPath = socketPath

	if err := s.connect(); err != nil {
		return err
	}

	RegisterTools(s)
	s.resources = NewResourcesHandler(s)

	s.transport.Log("connected to daemon, waiting for MCP requests")

	for {
		req, err := s.transport.ReadRequest()
		if err != nil {
			if err == io.EOF {
				s.transport.Log("stdin closed, shutting down")
				return nil
			}
			return fmt.Errorf("read request: %w", err)
		}

		if req.IsNotification() {
			s.handleNotification(req)
			continue
		}

		if err := s.handleRequest(req); err != nil {
			s.transport.Log("handle request: %v", err)
		}
	}
}

func (s *Server) handleNotification(req *proto.Request) {
	switch req.Method {
	case "notifications/initialized":
		s.transport.Log("MCP initialized")
		s.ready = true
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

func (s *Server) handleInitialize(ctx context.Context, req *proto.Request) error {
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
	defs := make([]ToolDefinition, 0, len(s.tools))
	for _, t := range s.tools {
		defs = append(defs, t.Definition)
	}
	return s.transport.WriteResult(req.ID, ListToolsResult{Tools: defs})
}

func (s *Server) handleToolsCall(ctx context.Context, req *proto.Request) error {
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

	if params.Arguments == nil {
		params.Arguments = make(map[string]any)
	}

	result := tool.Handler(ctx, s, params.Arguments)
	if result == nil {
		return s.transport.WriteError(req.ID, MCPCodeInternalError, "Tool execution failed", nil)
	}

	return s.transport.WriteResult(req.ID, result)
}

func (s *Server) connect() error {
	cl, err := client.NewClient(s.socketPath, s.token)
	if err != nil {
		return fmt.Errorf("failed to connect to local tracker daemon at %s: %w\nPlease ensure the daemon is running using 'beartd daemon' or 'systemctl --user start beart-daemon'", s.socketPath, err)
	}
	s.client = cl
	return nil
}

func (s *Server) handleResourcesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleList(ctx, req)
}

func (s *Server) handleResourcesRead(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleRead(ctx, req)
}

func (s *Server) handleResourcesTemplatesList(ctx context.Context, req *proto.Request) error {
	return s.resources.HandleTemplates(ctx, req)
}

func (s *Server) Close() {
	if s.client != nil {
		s.client.Close()
	}
}

func (s *Server) CallDaemon(ctx context.Context, method string, params any, result any) error {
	err := s.client.Call(ctx, method, params, result)
	if err != nil {
		if err.Error() == "EOF" || err.Error() == "connection is shut down" || err.Error() == "client is closing" {
			s.transport.Log("daemon connection lost, reconnecting...")
			if reconnErr := s.connect(); reconnErr != nil {
				return fmt.Errorf("reconnect failed: %w", reconnErr)
			}
			return s.client.Call(ctx, method, params, result)
		}
	}
	return err
}

func (s *Server) Actor() proto.Actor {
	return s.client.Actor()
}
