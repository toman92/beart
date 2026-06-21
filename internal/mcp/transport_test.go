package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"strings"
	"testing"
)

func TestReadRequest_ValidRequest(t *testing.T) {
	tr := &Transport{
		reader: bufio.NewScanner(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")),
		writer: io.Discard,
		logger: log.New(io.Discard, "", 0),
	}
	req, err := tr.ReadRequest()
	if err != nil {
		t.Fatalf("ReadRequest: %v", err)
	}
	if req.Method != "ping" {
		t.Fatalf("method = %q", req.Method)
	}
}

func TestReadRequest_ParseErrorExtractsID(t *testing.T) {
	tr := &Transport{
		reader: bufio.NewScanner(strings.NewReader(`{not-json}` + "\n")),
		writer: io.Discard,
		logger: log.New(io.Discard, "", 0),
	}
	_, err := tr.ReadRequest()
	var parseErr *ParseRequestError
	if !errorsAsParse(err, &parseErr) {
		t.Fatalf("expected ParseRequestError, got %T: %v", err, err)
	}
}

func TestReadRequest_SkipOversizedLine(t *testing.T) {
	scanner := bufio.NewScanner(strings.NewReader(strings.Repeat("x", 1024) + "\n"))
	scanner.Buffer(make([]byte, 16), 32)
	tr := &Transport{
		reader: scanner,
		writer: io.Discard,
		logger: log.New(io.Discard, "", 0),
	}
	_, err := tr.ReadRequest()
	var skipErr *SkipLineError
	if !errorsAsSkip(err, &skipErr) {
		t.Fatalf("expected SkipLineError, got %T: %v", err, err)
	}
}

func TestTransport_SurvivesInvalidThenValidLine(t *testing.T) {
	stdin := strings.NewReader("{bad json}\n" + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n")
	var stdout bytes.Buffer
	scanner := bufio.NewScanner(stdin)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, maxMCPMessageSize)
	tr := &Transport{
		reader: scanner,
		writer: &stdout,
		logger: log.New(io.Discard, "", 0),
	}

	_, err := tr.ReadRequest()
	var parseErr *ParseRequestError
	if !errorsAsParse(err, &parseErr) {
		t.Fatalf("first read: expected ParseRequestError, got %v", err)
	}
	if werr := tr.WriteError(parseErr.ID, MCPCodeParseError, "Parse error", nil); werr != nil {
		t.Fatalf("WriteError: %v", werr)
	}

	req, err := tr.ReadRequest()
	if err != nil || req.Method != "ping" {
		t.Fatalf("second read: req=%v err=%v", req, err)
	}
	if werr := tr.WriteResult(req.ID, map[string]any{}); werr != nil {
		t.Fatalf("WriteResult: %v", werr)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected 2 stdout lines, got %q", stdout.String())
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &resp); err != nil {
		t.Fatalf("stdout JSON: %v (%q)", err, lines[len(lines)-1])
	}
	if resp["error"] != nil {
		t.Fatalf("unexpected error response: %v", resp["error"])
	}
}

func errorsAsParse(err error, target **ParseRequestError) bool {
	if err == nil {
		return false
	}
	pe, ok := err.(*ParseRequestError)
	if ok {
		*target = pe
		return true
	}
	return false
}

func errorsAsSkip(err error, target **SkipLineError) bool {
	if err == nil {
		return false
	}
	se, ok := err.(*SkipLineError)
	if ok {
		*target = se
		return true
	}
	return false
}
