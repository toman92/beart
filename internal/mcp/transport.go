package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/toman92/beart/internal/proto"
)

type Transport struct {
	reader *bufio.Scanner
	writer io.Writer
	logger *log.Logger
}

func NewTransport() *Transport {
	writers := []io.Writer{os.Stderr}
	if path := os.Getenv("BEART_MCP_LOG"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[beart-mcp] warning: cannot open BEART_MCP_LOG %q: %v\n", path, err)
		} else {
			writers = append(writers, f)
			fmt.Fprintf(os.Stderr, "[beart-mcp] logging to %s (and stderr)\n", path)
		}
	}
	return &Transport{
		reader: bufio.NewScanner(os.Stdin),
		writer: os.Stdout,
		logger: log.New(io.MultiWriter(writers...), "[beart-mcp] ", log.LstdFlags),
	}
}

func (t *Transport) ReadRequest() (*proto.Request, error) {
	if !t.reader.Scan() {
		if err := t.reader.Err(); err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return nil, io.EOF
	}

	line := t.reader.Bytes()
	req := &proto.Request{}
	if err := json.Unmarshal(line, req); err != nil {
		return nil, fmt.Errorf("unmarshal request: %w", err)
	}
	return req, nil
}

func (t *Transport) WriteResponse(resp proto.Response) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshal response: %w", err)
	}
	data = append(data, '\n')
	if _, err := t.writer.Write(data); err != nil {
		return fmt.Errorf("write response: %w", err)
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
