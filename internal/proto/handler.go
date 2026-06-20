package proto

import (
	"context"
	"encoding/json"
)

type RequestContext struct {
	Actor           Actor
	ProtocolVersion int
}

type Handler interface {
	Handle(ctx context.Context, rc RequestContext, req Request) (json.RawMessage, *RPCError)
}

type Notifier interface {
	Notify(event Notification)
}

type WriteRequest struct {
	Method  string
	Params  json.RawMessage
	ActorID string
	Result  chan writeResult
}

type writeResult struct {
	Data  json.RawMessage
	Error *RPCError
}
