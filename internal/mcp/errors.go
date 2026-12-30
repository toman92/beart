package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

const (
	MCPCodeParseError     = -32700
	MCPCodeMethodNotFound = -32601
	MCPCodeInternalError  = -32603
	MCPCodeInvalidParams  = -32602
)

// ErrUnavailable is returned when the writer cannot be reached after reconnect.
var ErrUnavailable = errors.New("E_UNAVAILABLE")

// UnavailableError is a structured writer-down error for MCP callers.
type UnavailableError struct {
	Err error
}

func (e *UnavailableError) Error() string {
	if e == nil || e.Err == nil {
		return "E_UNAVAILABLE: writer unavailable"
	}
	return fmt.Sprintf("E_UNAVAILABLE: writer unavailable: %v", e.Err)
}

func (e *UnavailableError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func unavailable(err error) error {
	if err == nil {
		return &UnavailableError{}
	}
	var existing *UnavailableError
	if errors.As(err, &existing) {
		return err
	}
	return &UnavailableError{Err: err}
}

func isUnavailable(err error) bool {
	if err == nil {
		return false
	}
	var u *UnavailableError
	return errors.As(err, &u) || errors.Is(err, ErrUnavailable) || client.IsConnectionError(err)
}

func unavailableResult(err error) *ToolResult {
	msg := "writer unavailable"
	if err != nil {
		msg = err.Error()
		msg = strings.TrimPrefix(msg, "E_UNAVAILABLE: ")
	}
	payload := map[string]any{
		"code":    proto.CodeInternal,
		"name":    "E_UNAVAILABLE",
		"message": msg,
	}
	payloadJSON, _ := json.Marshal(payload)
	return &ToolResult{
		Content: []ContentBlock{
			{
				Type: "text",
				Text: fmt.Sprintf("E_UNAVAILABLE: %s\n%s", msg, string(payloadJSON)),
			},
		},
		IsError: true,
	}
}

func mapDaemonError(method string, err error) *ToolResult {
	if isUnavailable(err) {
		return unavailableResult(err)
	}
	var ce *client.ClientError
	if !errors.As(err, &ce) {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return unavailableResult(err)
		}
		return nil
	}

	switch ce.Code {
	case proto.CodeProtocolVersion:
		return nil
	default:
		return businessErrorResult(ce)
	}
}

func businessErrorResult(ce *client.ClientError) *ToolResult {
	name := errorName(ce.Code)
	payload := map[string]any{
		"code":    ce.Code,
		"name":    name,
		"message": ce.Message,
		"data":    ce.Data,
	}
	payloadJSON, _ := json.Marshal(payload)
	return &ToolResult{
		Content: []ContentBlock{
			{
				Type: "text",
				Text: fmt.Sprintf("%s: %s\n%s", name, ce.Message, string(payloadJSON)),
			},
		},
		IsError: true,
	}
}

func errorName(code int) string {
	switch code {
	case proto.CodeValidation:
		return "E_VALIDATION"
	case proto.CodeNotFound:
		return "E_NOT_FOUND"
	case proto.CodeCapabilityDenied:
		return "E_CAPABILITY_DENIED"
	case proto.CodeCycleDetected:
		return "E_CYCLE_DETECTED"
	case proto.CodeBlockerPending:
		return "E_BLOCKER_PENDING"
	case proto.CodeStateTransitionInvalid:
		return "E_STATE_TRANSITION_INVALID"
	case proto.CodeConflict:
		return "E_CONFLICT"
	case proto.CodeDependencyDepth:
		return "E_DEPENDENCY_DEPTH"
	case proto.CodeAuditTamper:
		return "E_AUDIT_TAMPER"
	case proto.CodeRateLimited:
		return "E_RATE_LIMITED"
	case proto.CodeInternal:
		return "E_INTERNAL"
	default:
		return "E_UNKNOWN"
	}
}
