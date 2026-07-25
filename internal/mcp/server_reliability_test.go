package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func TestHandlePing(t *testing.T) {
	var stdout bytes.Buffer
	s := &Server{
		transport: &Transport{
			writer: &stdout,
			logger: log.New(io.Discard, "", 0),
		},
		tools: make(map[string]*RegisteredTool),
	}

	req := &proto.Request{
		JSONRPC: "2.0",
		Method:  "ping",
		ID:      json.RawMessage(`1`),
	}
	if err := s.handleRequest(req); err != nil {
		t.Fatalf("handleRequest: %v", err)
	}

	var resp proto.Response
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v (%q)", err, stdout.String())
	}
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if string(resp.ID) != "1" {
		t.Fatalf("id = %q", resp.ID)
	}
}

// TestReadLoopContinuesAfterParseError mirrors Run's stdin handling: bad frames must
// not terminate the session; a subsequent valid ping request must succeed.
func TestReadLoopContinuesAfterParseError(t *testing.T) {
	stdin := strings.NewReader("{bad json}\n" + `{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
	var stdout bytes.Buffer
	scanner := bufio.NewScanner(stdin)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, maxMCPMessageSize)

	s := &Server{
		transport: &Transport{
			reader: scanner,
			writer: &stdout,
			logger: log.New(io.Discard, "", 0),
		},
		tools: make(map[string]*RegisteredTool),
	}

	for step := 0; step < 2; step++ {
		req, err := s.transport.ReadRequest()
		if err != nil {
			var parseErr *ParseRequestError
			if errors.As(err, &parseErr) {
				if len(parseErr.ID) > 0 && string(parseErr.ID) != "null" {
					if werr := s.transport.WriteError(parseErr.ID, MCPCodeParseError, "Parse error", nil); werr != nil {
						t.Fatalf("WriteError: %v", werr)
					}
				}
				continue
			}
			var skipErr *SkipLineError
			if errors.As(err, &skipErr) {
				continue
			}
			t.Fatalf("ReadRequest step %d: %v", step, err)
		}
		if err := s.handleRequest(req); err != nil {
			t.Fatalf("handleRequest step %d: %v", step, err)
		}
	}

	out := strings.TrimSpace(stdout.String())
	if !strings.Contains(out, `"result"`) {
		t.Fatalf("expected ping result in stdout, got %q", out)
	}
}

// TestInitializeWithoutDaemon verifies initialize returns success even when the
// daemon socket is unavailable, so the host stdio session stays alive for retries.
func TestInitializeWithoutDaemon(t *testing.T) {
	var stdout bytes.Buffer
	s := &Server{
		transport: &Transport{
			writer: &stdout,
			logger: log.New(io.Discard, "", 0),
		},
		tools:      make(map[string]*RegisteredTool),
		token:      "bt_test",
		socketPath: "/nonexistent/beart.sock",
		dialCfg:    client.DefaultUnixDialConfig("/nonexistent/beart.sock"),
	}

	req := &proto.Request{
		JSONRPC: "2.0",
		Method:  "initialize",
		ID:      json.RawMessage(`1`),
		Params:  json.RawMessage(`{"protocolVersion":"2024-11-05"}`),
	}
	if err := s.handleRequest(req); err != nil {
		t.Fatalf("handleRequest: %v", err)
	}

	var resp proto.Response
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v (%q)", err, stdout.String())
	}
	if resp.Error != nil {
		t.Fatalf("initialize should succeed without daemon: %+v", resp.Error)
	}
	if resp.Result == nil {
		t.Fatal("expected initialize result")
	}
}
