package proto

import "encoding/json"

type WriteResult struct {
	Data  json.RawMessage
	Error *RPCError
}

func NewWriteRequest(method string, params json.RawMessage, actorID string) WriteRequest {
	return WriteRequest{
		Method:  method,
		Params:  params,
		ActorID: actorID,
		Result:  make(chan writeResult, 1),
	}
}

func NewWriteResult(data json.RawMessage, rpcErr *RPCError) writeResult {
	return writeResult{Data: data, Error: rpcErr}
}
