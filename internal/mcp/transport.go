package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/tomanator/beart/internal/proto"
)

type Transport struct {
	reader *bufio.Scanner
	writer io.Writer
	logger *log.Logger
}

func NewTransport() *Transport {
	return &Transport{
		reader: bufio.NewScanner(os.Stdin),
		writer: os.Stdout,
		logger: log.New(os.Stderr, "[beart-mcp] ", log.LstdFlags),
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
