package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/toman92/beart/internal/proto"
)

const (
	// maxMCPMessageSize is the maximum JSON-RPC line size read from stdin.
	maxMCPMessageSize = 16 * 1024 * 1024
)

// ParseRequestError is returned when a stdin line is not valid JSON-RPC.
type ParseRequestError struct {
	ID  json.RawMessage
	Err error
}

func (e *ParseRequestError) Error() string {
	return fmt.Sprintf("parse request: %v", e.Err)
}

// SkipLineError is returned when a stdin line exceeds the max read size.
type SkipLineError struct {
	Err error
}

func (e *SkipLineError) Error() string {
	return fmt.Sprintf("skip line: %v", e.Err)
}

type Transport struct {
	reader *bufio.Scanner
	writer io.Writer
	logger *log.Logger
	lines  chan readEvent
}

type readEvent struct {
	req *proto.Request
	err error
}

func NewTransport() *Transport {
	writers := []io.Writer{os.Stderr}
	if path := os.Getenv("BEART_MCP_LOG"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600) // #nosec G703,G304 -- path is chosen by the local operator or process config
		if err != nil {
			fmt.Fprintf(os.Stderr, "[beart-mcp] warning: cannot open BEART_MCP_LOG %q: %v\n", path, err)
		} else {
			writers = append(writers, f)
			fmt.Fprintf(os.Stderr, "[beart-mcp] logging to %s (and stderr)\n", path)
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, maxMCPMessageSize)
	t := &Transport{
		reader: scanner,
		writer: os.Stdout,
		logger: log.New(io.MultiWriter(writers...), "[beart-mcp] ", log.LstdFlags),
		lines:  make(chan readEvent, 1),
	}
	go t.readLoop()
	return t
}

func (t *Transport) readLoop() {
	for {
		req, err := t.scanRequest()
		t.lines <- readEvent{req: req, err: err}
		if err == io.EOF {
			return
		}
		var parseErr *ParseRequestError
		var skipErr *SkipLineError
		if err != nil && !errors.As(err, &parseErr) && !errors.As(err, &skipErr) {
			return
		}
	}
}

func (t *Transport) scanRequest() (*proto.Request, error) {
	if !t.reader.Scan() {
		if err := t.reader.Err(); err != nil {
			if errors.Is(err, bufio.ErrTooLong) {
				return nil, &SkipLineError{Err: err}
			}
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return nil, io.EOF
	}

	line := t.reader.Bytes()
	req := &proto.Request{}
	if err := json.Unmarshal(line, req); err != nil {
		var partial struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(line, &partial)
		return nil, &ParseRequestError{ID: partial.ID, Err: err}
	}
	return req, nil
}

func (t *Transport) ReadRequest() (*proto.Request, error) {
	return t.ReadRequestContext(context.Background())
}

func (t *Transport) ReadRequestContext(ctx context.Context) (*proto.Request, error) {
	if t.lines == nil {
		return t.scanRequest()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ev := <-t.lines:
		return ev.req, ev.err
	}
}

func (t *Transport) WriteResponse(resp proto.Response) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshal response: %w", err)
	}
	data = append(data, '\n')
	if _, err := t.writer.Write(data); err != nil {
		return fmt.Errorf("write response (host may have disconnected): %w", err)
	}
	return nil
}

func (t *Transport) WriteResult(id json.RawMessage, result any) error {
	resp, err := proto.NewSuccessResponse(id, result)
	if err != nil {
		return err
	}
	return t.WriteResponse(resp)
}

func (t *Transport) WriteError(id json.RawMessage, code int, message string, data any) error {
	rpcErr := proto.NewError(code, message, data)
	resp := proto.NewErrorResponse(id, rpcErr)
	return t.WriteResponse(resp)
}

func (t *Transport) Log(format string, args ...any) {
	t.logger.Printf(format, args...)
}
