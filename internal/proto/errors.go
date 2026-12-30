package proto

import "fmt"

const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32701
	CodeMethodNotFound = -32702
	CodeInvalidParams  = -32703
)

const (
	CodeInternal               = -32000
	CodeCapabilityDenied       = -32001
	CodeNotFound               = -32002
	CodeValidation             = -32003
	CodeCycleDetected          = -32004
	CodeBlockerPending         = -32005
	CodeStateTransitionInvalid = -32006
	CodeConflict               = -32007
	CodeAuditTamper            = -32008
	CodeRateLimited            = -32009
	CodeProtocolVersion        = -32010
	CodeDependencyDepth        = -32011
)

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message)
}

func NewError(code int, message string, data any) *RPCError {
	return &RPCError{Code: code, Message: message, Data: data}
}

func ErrInternal(data any) *RPCError {
	return NewError(CodeInternal, "internal error", data)
}

func ErrCapabilityDenied(method, actorID string) *RPCError {
	return NewError(CodeCapabilityDenied, "capability denied", map[string]any{
		"method":   method,
		"actor_id": actorID,
	})
}

func ErrNotFound(entity, id string) *RPCError {
	return NewError(CodeNotFound, "not found", map[string]any{
		"entity": entity,
		"id":     id,
	})
}

func ErrValidation(field, reason string) *RPCError {
	return NewError(CodeValidation, "validation error", map[string]any{
		"field":  field,
		"reason": reason,
	})
}

func ErrCycleDetected(blockingID, blockedID string) *RPCError {
	return NewError(CodeCycleDetected, "cycle detected", map[string]any{
		"blocking_issue_id": blockingID,
		"blocked_issue_id":  blockedID,
	})
}

func ErrBlockerPending(blockingIDs, blockingKeys []string) *RPCError {
	return NewError(CodeBlockerPending, "blockers not done", map[string]any{
		"blocking_issue_ids": blockingIDs,
		"blocking_keys":      blockingKeys,
	})
}

func ErrStateTransitionInvalid(from, to string) *RPCError {
	return NewError(CodeStateTransitionInvalid, "invalid state transition", map[string]any{
		"from": from,
		"to":   to,
	})
}

func ErrConflict(currentVersion int) *RPCError {
	return NewError(CodeConflict, "version conflict", map[string]any{
		"current_version": currentVersion,
	})
}

func ErrAuditTamper(brokenActivityID string) *RPCError {
	return NewError(CodeAuditTamper, "audit chain tamper detected", map[string]any{
		"first_broken_activity_id": brokenActivityID,
	})
}

func ErrRateLimited(retryAfterMs int) *RPCError {
	return NewError(CodeRateLimited, "rate limited", map[string]any{
		"retry_after_ms": retryAfterMs,
	})
}

func ErrProtocolVersion(supportedMin, supportedMax int) *RPCError {
	return NewError(CodeProtocolVersion, "unsupported protocol version", map[string]any{
		"supported": []int{supportedMin, supportedMax},
	})
}

func ErrDependencyDepth(depth, cap int) *RPCError {
	return NewError(CodeDependencyDepth, "dependency graph too deep", map[string]any{
		"depth": depth,
		"cap":   cap,
	})
}
