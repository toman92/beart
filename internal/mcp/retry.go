package mcp

import (
	"encoding/json"

	"github.com/google/uuid"
	"github.com/toman92/beart/internal/proto"
)

// safeRetryMethods are read-only daemon calls. A single replay after reconnect
// cannot duplicate a write.
var safeRetryMethods = map[string]bool{
	proto.MethodSessionPing:         true,
	proto.MethodSessionHello:        true,
	proto.MethodDaemonStatus:        true,
	proto.MethodProjectList:         true,
	proto.MethodProjectGet:          true,
	proto.MethodIssueList:           true,
	proto.MethodIssueGet:            true,
	proto.MethodIssueGetTree:        true,
	proto.MethodSearchIssues:        true,
	proto.MethodCommentList:         true,
	proto.MethodCommentGet:          true,
	proto.MethodLabelList:           true,
	proto.MethodLabelGet:            true,
	proto.MethodIterationList:       true,
	proto.MethodIterationGet:        true,
	proto.MethodDependencyList:      true,
	proto.MethodAuditListActivities: true,
	proto.MethodSubscribe:           true,
	proto.MethodUnsubscribe:         true,
}

// idempotentWriteMethods accept idempotency_key. The daemon returns the cached
// response for a repeated (actor_id, key), so a retry after reconnect is safe
// once a key is present.
var idempotentWriteMethods = map[string]bool{
	proto.MethodProjectCreate:        true,
	proto.MethodProjectUpdate:        true,
	proto.MethodProjectDelete:        true,
	proto.MethodIssueCreate:          true,
	proto.MethodIssueUpdate:          true,
	proto.MethodIssueUpdateState:     true,
	proto.MethodIssueDelete:          true,
	proto.MethodIssueReparent:        true,
	proto.MethodIssueSetAssignee:     true,
	proto.MethodIssueSetPriority:     true,
	proto.MethodIssueSetDue:          true,
	proto.MethodIssueChangeIteration: true,
	proto.MethodDependencyAdd:        true,
	proto.MethodDependencyRemove:     true,
	proto.MethodCommentAdd:           true,
	proto.MethodCommentUpdate:        true,
	proto.MethodCommentDelete:        true,
	proto.MethodLabelCreate:          true,
	proto.MethodLabelUpdate:          true,
	proto.MethodLabelDelete:          true,
	proto.MethodIterationCreate:      true,
	proto.MethodIterationUpdate:      true,
	proto.MethodIterationDelete:      true,
}

func methodSafeToRetry(method string) bool {
	return safeRetryMethods[method] || idempotentWriteMethods[method]
}

// prepareCallParams mints an idempotency_key for writes that support one and
// arrived without a key. The minted key is used on the first attempt so a
// later retry cannot create a duplicate.
func prepareCallParams(method string, params any) any {
	if !idempotentWriteMethods[method] {
		return params
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return params
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return params
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if key, _ := payload["idempotency_key"].(string); key == "" {
		payload["idempotency_key"] = uuid.NewString()
	}
	return payload
}
