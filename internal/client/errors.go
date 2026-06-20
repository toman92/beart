package client

import (
	"errors"
	"fmt"

	"github.com/tomanator/beart/internal/proto"
)

var (
	ErrCapabilityDenied       = errors.New("capability denied")
	ErrNotFound               = errors.New("not found")
	ErrValidation             = errors.New("validation error")
	ErrCycleDetected          = errors.New("cycle detected")
	ErrBlockerPending         = errors.New("blockers not done")
	ErrConflict               = errors.New("version conflict")
	ErrAuditTamper            = errors.New("audit chain tamper detected")
	ErrRateLimited            = errors.New("rate limited")
	ErrStateTransitionInvalid = errors.New("invalid state transition")
	ErrDependencyDepth        = errors.New("dependency graph too deep")
	ErrProtocolVersion        = errors.New("unsupported protocol version")
)

type ClientError struct {
	Code    int
	Message string
	Data    any
}

func (e *ClientError) Error() string {
	return fmt.Sprintf("client error %d: %s", e.Code, e.Message)
}

func AsError(rpcErr *proto.RPCError) error {
	if rpcErr == nil {
		return nil
	}
	switch rpcErr.Code {
	case proto.CodeCapabilityDenied:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeNotFound:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeValidation:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeCycleDetected:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeBlockerPending:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeStateTransitionInvalid:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeConflict:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeAuditTamper:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeRateLimited:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeDependencyDepth:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case proto.CodeProtocolVersion:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	default:
		return &ClientError{Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	}
}

func IsNotFound(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeNotFound
	}
	return false
}

func IsConflict(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeConflict
	}
	return false
}

func IsCapabilityDenied(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeCapabilityDenied
	}
	return false
}

func IsValidation(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeValidation
	}
	return false
}

func IsBlockerPending(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeBlockerPending
	}
	return false
}

func IsRateLimited(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeRateLimited
	}
	return false
}

func IsCycleDetected(err error) bool {
	var ce *ClientError
	if errors.As(err, &ce) {
		return ce.Code == proto.CodeCycleDetected
	}
	return false
}
