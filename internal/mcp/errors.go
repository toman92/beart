package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

const (
	MCPCodeParseError     = -32700
	MCPCodeMethodNotFound = -32601
	MCPCodeInternalError  = -32603
	MCPCodeInvalidParams  = -32602
)

var (
	errMethodNotFound = errors.New("method not found")
)

func mapDaemonError(method string, err error) *ToolResult {
	var ce *client.ClientError
	if !errors.As(err, &ce) {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil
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
