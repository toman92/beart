package ipc

import (
	"context"
	"encoding/json"

	"github.com/toman92/beart/internal/proto"
)

var readMethods = map[string]bool{
	proto.MethodSessionHello:         true,
	proto.MethodSessionBye:           true,
	proto.MethodSessionPing:          true,
	proto.MethodDaemonStatus:         true,
	proto.MethodSubscribe:            true,
	proto.MethodUnsubscribe:          true,
	proto.MethodProjectGet:           true,
	proto.MethodProjectList:          true,
	proto.MethodIssueGet:             true,
	proto.MethodIssueGetTree:         true,
	proto.MethodIssueList:            true,
	proto.MethodDependencyList:       true,
	proto.MethodCommentList:          true,
	proto.MethodCommentGet:           true,
	proto.MethodSearchIssues:         true,
	proto.MethodAuditVerify:          true,
	proto.MethodAuditListActivities:  true,
	proto.MethodLabelGet:             true,
	proto.MethodLabelList:            true,
	proto.MethodIterationGet:         true,
	proto.MethodIterationList:        true,
	proto.MethodAgentList:            true,
	proto.MethodUserList:             true,
}

func isReadMethod(method string) bool {
	return readMethods[method]
}

func (c *connection) dispatch(req proto.Request) {
	defer func() {
		if r := recover(); r != nil {
			if !req.IsNotification() {
				errResp := proto.NewErrorResponse(req.ID, proto.ErrInternal(nil))
				c.sendResponse(errResp)
			}
		}
	}()

	ctx, cancel := context.WithTimeout(c.ctx, c.server.limits.RequestTimeout)
	defer cancel()

	rc := proto.RequestContext{
		Actor:           c.getActor(),
		ProtocolVersion: c.getVersion(),
	}

	result, rpcErr := c.server.handler.Handle(ctx, rc, req)

	if req.IsNotification() {
		return
	}

	if rpcErr != nil {
		resp := proto.NewErrorResponse(req.ID, rpcErr)
		c.sendResponse(resp)
		return
	}

	resp := proto.Response{
		JSONRPC: "2.0",
		Result:  result,
		ID:      req.ID,
	}
	if resp.Result == nil {
		resp.Result = json.RawMessage(`null`)
	}
	c.sendResponse(resp)
}
