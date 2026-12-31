package proto

import "testing"

// mcpToolMethods lists daemon RPC methods backing MCP tools (must stay in sync with internal/mcp/tools.go).
var mcpToolMethods = []string{
	MethodProjectCreate, MethodProjectList, MethodProjectGet, MethodProjectUpdate, MethodProjectDelete,
	MethodIssueCreate, MethodIssueUpdate, MethodIssueUpdateState, MethodIssueGet, MethodIssueGetTree,
	MethodIssueList, MethodSearchIssues, MethodDependencyAdd, MethodDependencyRemove, MethodDependencyList,
	MethodCommentAdd, MethodCommentUpdate, MethodCommentList, MethodLabelAssign, MethodLabelList,
	MethodLabelUpdate, MethodIterationList, MethodIterationGet, MethodIterationCreate, MethodIterationUpdate,
	MethodAuditListActivities, MethodLabelCreate, MethodLabelDelete, MethodIssueDelete,
	MethodIterationDelete, MethodCommentDelete,
}

func TestDefaultAgentCapabilities_AllMCPToolsAllowed(t *testing.T) {
	caps := DefaultAgentCapabilities()
	for _, method := range mcpToolMethods {
		if !caps.IsAllowed(method) {
			t.Errorf("default agent cannot call %s (MCP tool blocked)", method)
		}
	}
}

func TestDefaultAgentCapabilities_AdminOpsDenied(t *testing.T) {
	caps := DefaultAgentCapabilities()
	for _, method := range []string{
		MethodProjectRestore, MethodIssueRestore, MethodIssueReparent,
		MethodAgentAdd, MethodAgentUpdate, MethodAuditVerify,
		MethodDaemonStatus, MethodDaemonBackup,
		MethodUserAdd, MethodUserRevoke,
		MethodAgentRotateToken, MethodUserRotateToken,
	} {
		if caps.IsAllowed(method) {
			t.Errorf("default agent should not call %s", method)
		}
	}
}

func TestDefaultHumanCapabilities_RotateTokenAllowed(t *testing.T) {
	caps := DefaultHumanCapabilities()
	for _, method := range []string{MethodAgentRotateToken, MethodUserRotateToken} {
		if !caps.IsAllowed(method) {
			t.Errorf("default human cannot call %s", method)
		}
	}
}
