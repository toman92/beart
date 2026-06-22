package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func TestRegisterTools_AllTools(t *testing.T) {
	s := NewServer()
	RegisterTools(s)

	expectedTools := []string{
		"create_project",
		"list_projects",
		"get_project",
		"update_project",
		"create_issue",
		"update_issue",
		"update_issue_state",
		"get_issue",
		"get_issue_tree",
		"list_issues",
		"search_issues",
		"add_dependency",
		"remove_dependency",
		"list_dependencies",
		"add_comment",
		"update_comment",
		"list_comments",
		"manage_labels",
		"list_labels",
		"update_label",
		"list_iterations",
		"get_iteration",
		"create_iteration",
		"update_iteration",
		"list_activities",
		"create_label",
		"delete_label",
		"delete_project",
		"delete_issue",
		"delete_iteration",
		"delete_comment",
	}

	if len(s.tools) != len(expectedTools) {
		t.Errorf("expected %d tools, got %d", len(expectedTools), len(s.tools))
	}

	for _, name := range expectedTools {
		tool, ok := s.tools[name]
		if !ok {
			t.Errorf("missing tool: %s", name)
			continue
		}
		if tool.Definition.Name != name {
			t.Errorf("tool name mismatch: expected %s, got %s", name, tool.Definition.Name)
		}
		if tool.Definition.Description == "" {
			t.Errorf("tool %s has empty description", name)
		}
		if tool.Definition.InputSchema == nil {
			t.Errorf("tool %s has nil inputSchema", name)
		}
		if tool.Definition.InputSchema["type"] != "object" {
			t.Errorf("tool %s inputSchema.type should be 'object'", name)
		}
		if tool.Handler == nil {
			t.Errorf("tool %s has nil handler", name)
		}
	}
}

func TestToolSchemas_RequiredFields(t *testing.T) {
	s := NewServer()
	RegisterTools(s)

	tests := []struct {
		name          string
		required      []string
		expectedProps []string
	}{
		{
			name:     "create_project",
			required: []string{"name", "identifier"},
		},
		{
			name:     "create_issue",
			required: []string{"project_id", "title"},
		},
		{
			name:     "update_issue",
			required: []string{"issue_id"},
		},
		{
			name:     "update_issue_state",
			required: []string{"issue_id", "state"},
		},
		{
			name:     "get_issue",
			required: []string{"issue_id"},
		},
		{
			name:     "get_issue_tree",
			required: []string{"issue_id"},
		},
		{
			name:     "search_issues",
			required: []string{"query"},
		},
		{
			name:     "add_dependency",
			required: []string{"blocking_issue_id", "blocked_issue_id"},
		},
		{
			name:     "remove_dependency",
			required: []string{"blocking_issue_id", "blocked_issue_id"},
		},
		{
			name:     "list_dependencies",
			required: []string{"issue_id"},
		},
		{
			name:     "add_comment",
			required: []string{"issue_id", "body"},
		},
		{
			name:     "update_comment",
			required: []string{"comment_id", "body"},
		},
		{
			name:     "list_comments",
			required: []string{"issue_id"},
		},
		{
			name:     "manage_labels",
			required: []string{"issue_id"},
		},
		{
			name:     "list_iterations",
			required: []string{"project_id"},
		},
		{
			name:     "create_iteration",
			required: []string{"project_id", "name", "start_date", "end_date"},
		},
		{
			name:     "get_project",
			required: []string{"project_id"},
		},
		{
			name:     "create_label",
			required: []string{"project_id", "name", "color"},
		},
		{
			name:     "delete_label",
			required: []string{"label_id"},
		},
		{
			name:     "delete_project",
			required: []string{"project_id"},
		},
		{
			name:     "delete_issue",
			required: []string{"issue_id"},
		},
		{
			name:     "delete_iteration",
			required: []string{"iteration_id"},
		},
		{
			name:     "delete_comment",
			required: []string{"comment_id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool, ok := s.tools[tt.name]
			if !ok {
				t.Fatalf("tool %s not found", tt.name)
			}

			schema := tool.Definition.InputSchema
			if schema == nil {
				t.Fatal("nil inputSchema")
			}

			var reqFields []string
			switch r := schema["required"].(type) {
			case []string:
				reqFields = r
			case []any:
				for _, v := range r {
					if s, ok := v.(string); ok {
						reqFields = append(reqFields, s)
					}
				}
			}
			if len(reqFields) != len(tt.required) {
				t.Errorf("expected %d required fields, got %d: %v", len(tt.required), len(reqFields), reqFields)
			}

			requiredSet := make(map[string]bool)
			for _, r := range reqFields {
				requiredSet[r] = true
			}
			for _, r := range tt.required {
				if !requiredSet[r] {
					t.Errorf("missing required field: %s", r)
				}
			}
		})
	}
}

func TestErrorMapping_NoCursorOnNonListTools(t *testing.T) {
	s := NewServer()
	RegisterTools(s)

	detailTools := []string{"get_issue", "get_project", "get_issue_tree"}
	for _, name := range detailTools {
		tool, ok := s.tools[name]
		if !ok {
			continue
		}
		schema := tool.Definition.InputSchema
		if schema == nil {
			continue
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			continue
		}
		if _, hasCursor := props["cursor"]; hasCursor {
			t.Errorf("detail tool %s should not have cursor parameter", name)
		}
	}
}

func TestErrorMapping_BusinessErrorsToIsError(t *testing.T) {
	tests := []struct {
		name    string
		code    int
		message string
		data    any
	}{
		{"validation", proto.CodeValidation, "title too long", map[string]any{"field": "title", "reason": "exceeds 512 chars"}},
		{"not_found", proto.CodeNotFound, "issue not found", map[string]any{"entity": "issue", "id": "abc"}},
		{"capability_denied", proto.CodeCapabilityDenied, "not allowed", map[string]any{"method": "issue.delete", "actor_id": "agent-1"}},
		{"cycle_detected", proto.CodeCycleDetected, "cycle detected", map[string]any{"blocking_issue_id": "a", "blocked_issue_id": "b"}},
		{"blocker_pending", proto.CodeBlockerPending, "blockers not done", map[string]any{"blocking_issue_ids": []string{"x"}, "blocking_keys": []string{"ENG-103"}}},
		{"state_transition_invalid", proto.CodeStateTransitionInvalid, "invalid transition", map[string]any{"from": "done", "to": "backlog"}},
		{"conflict", proto.CodeConflict, "version conflict", map[string]any{"current_version": 5}},
		{"dependency_depth", proto.CodeDependencyDepth, "graph too deep", map[string]any{"depth": 1001, "cap": 1000}},
		{"audit_tamper", proto.CodeAuditTamper, "tamper detected", map[string]any{"first_broken_activity_id": "act-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ce := &client.ClientError{
				Code:    tt.code,
				Message: tt.message,
				Data:    tt.data,
			}

			result := businessErrorResult(ce)
			if result == nil {
				t.Fatal("expected non-nil result")
			}
			if !result.IsError {
				t.Error("expected IsError=true")
			}
			if len(result.Content) != 1 {
				t.Fatalf("expected 1 content block, got %d", len(result.Content))
			}
			if result.Content[0].Type != "text" {
				t.Errorf("block should be text, got %s", result.Content[0].Type)
			}
			if !strings.Contains(result.Content[0].Text, `"code":`) {
				t.Error("expected structured JSON payload in text block")
			}
		})
	}
}

func TestErrorMapping_InternalErrorStructured(t *testing.T) {
	ce := &client.ClientError{
		Code:    proto.CodeInternal,
		Message: "internal error",
		Data:    map[string]any{"trace_id": "abc123"},
	}
	result := mapDaemonError("test.method", ce)
	if result == nil {
		t.Fatal("expected structured result for CodeInternal")
	}
	if !result.IsError {
		t.Error("expected IsError=true")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(result.Content))
	}
	if !strings.Contains(result.Content[0].Text, `"trace_id"`) {
		t.Error("expected structured JSON payload in text block")
	}
}

func TestErrorMapping_UnknownCode(t *testing.T) {
	ce := &client.ClientError{
		Code:    -99999,
		Message: "unknown error",
	}
	result := businessErrorResult(ce)
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.IsError {
		t.Error("expected IsError=true")
	}
}

func TestErrorMapping_NilClientError(t *testing.T) {
	result := mapDaemonError("test.method", nil)
	if result != nil {
		t.Error("expected nil result for nil error")
	}
}

func TestErrorMapping_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := mapDaemonError("test.method", ctx.Err())
	if result != nil {
		t.Error("expected nil result for cancelled context (should be handled as JSON-RPC error)")
	}
}

func TestErrorName(t *testing.T) {
	tests := []struct {
		code int
		want string
	}{
		{proto.CodeValidation, "E_VALIDATION"},
		{proto.CodeNotFound, "E_NOT_FOUND"},
		{proto.CodeCapabilityDenied, "E_CAPABILITY_DENIED"},
		{proto.CodeCycleDetected, "E_CYCLE_DETECTED"},
		{proto.CodeBlockerPending, "E_BLOCKER_PENDING"},
		{proto.CodeStateTransitionInvalid, "E_STATE_TRANSITION_INVALID"},
		{proto.CodeConflict, "E_CONFLICT"},
		{proto.CodeDependencyDepth, "E_DEPENDENCY_DEPTH"},
		{proto.CodeAuditTamper, "E_AUDIT_TAMPER"},
		{proto.CodeRateLimited, "E_RATE_LIMITED"},
		{proto.CodeInternal, "E_INTERNAL"},
		{-1, "E_UNKNOWN"},
	}
	for _, tt := range tests {
		got := errorName(tt.code)
		if got != tt.want {
			t.Errorf("errorName(%d) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestPaginationCursorPassThrough(t *testing.T) {
	page := &proto.PageResponse[proto.Issue]{
		Items:      []proto.Issue{{ID: "1", Title: "test"}},
		NextCursor: "cursor-abc",
	}

	if len(page.Items) != 1 {
		t.Errorf("expected 1 item, got %d", len(page.Items))
	}
	if page.NextCursor != "cursor-abc" {
		t.Errorf("expected cursor cursor-abc, got %s", page.NextCursor)
	}

	pageResult := map[string]any{
		"items":      page.Items,
		"nextCursor": page.NextCursor,
	}
	items, _ := pageResult["items"].([]proto.Issue)
	if len(items) != 1 {
		t.Errorf("expected 1 item in result map, got %d", len(items))
	}
	cursor, _ := pageResult["nextCursor"].(string)
	if cursor != "cursor-abc" {
		t.Errorf("expected cursor cursor-abc in result map, got %s", cursor)
	}
}

func TestPaginationCursorEmpty(t *testing.T) {
	page := &proto.PageResponse[proto.IssueComment]{
		Items:      []proto.IssueComment{},
		NextCursor: "",
	}

	if page.NextCursor != "" {
		t.Errorf("expected empty cursor, got %s", page.NextCursor)
	}
	if len(page.Items) != 0 {
		t.Errorf("expected 0 items, got %d", len(page.Items))
	}
}

func TestToolResultContent(t *testing.T) {
	result := textResult("hello world")
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.IsError {
		t.Error("expected IsError=false")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(result.Content))
	}
	if result.Content[0].Type != "text" {
		t.Errorf("expected text type, got %s", result.Content[0].Type)
	}
	if result.Content[0].Text != "hello world" {
		t.Errorf("expected 'hello world', got %q", result.Content[0].Text)
	}
}

func TestToolResultContentWithJSON(t *testing.T) {
	data := map[string]any{"key": "value", "num": 42}
	result := toolResultFromAny("test label", data)
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(result.Content))
	}
	if result.Content[0].Type != "text" {
		t.Errorf("first block should be text, got %s", result.Content[0].Type)
	}
	expectedText := "test label\n{\n  \"key\": \"value\",\n  \"num\": 42\n}"
	if result.Content[0].Text != expectedText {
		t.Errorf("expected %q, got %q", expectedText, result.Content[0].Text)
	}
}

func TestContentBlockTypes(t *testing.T) {
	textBlock := ContentBlock{Type: "text", Text: "hello"}
	if textBlock.Type != "text" || textBlock.Text != "hello" {
		t.Error("text block fields incorrect")
	}
}

func TestResourceTemplates(t *testing.T) {
	if len(resourceTemplates) != 5 {
		t.Fatalf("expected 5 resource templates, got %d", len(resourceTemplates))
	}

	templateURIs := map[string]bool{}
	for _, tmpl := range resourceTemplates {
		if tmpl.URITemplate == "" {
			t.Error("resource template has empty URI template")
		}
		if tmpl.Name == "" {
			t.Error("resource template has empty name")
		}
		if tmpl.MimeType != "application/json" {
			t.Errorf("template %s: expected application/json mime type", tmpl.URITemplate)
		}
		templateURIs[tmpl.URITemplate] = true
	}

	expectedURIs := []string{
		"beart://issue/{issue_key}",
		"beart://project/{project_id}",
		"beart://iteration/{iteration_id}",
		"beart://issue/{issue_key}/log",
		"beart://issue/{issue_key}/comments",
	}
	for _, uri := range expectedURIs {
		if !templateURIs[uri] {
			t.Errorf("missing resource template: %s", uri)
		}
	}
}

func TestUriForIssue(t *testing.T) {
	uri := uriForIssue("ENG-104")
	if uri != "beart://issue/ENG-104" {
		t.Errorf("unexpected URI: %s", uri)
	}
}

func TestInitializeResult(t *testing.T) {
	result := InitializeResult{
		ProtocolVersion: MCPProtocolVersion,
		Capabilities: ServerCaps{
			Tools:     &ToolsCap{},
			Resources: &ResourcesCap{},
		},
		ServerInfo: ServerInfo{
			Name:    ServerName,
			Version: ServerVersion,
		},
	}

	if result.ProtocolVersion != "2024-11-05" {
		t.Errorf("unexpected protocol version: %s", result.ProtocolVersion)
	}
	if result.ServerInfo.Name != "beart-mcp" {
		t.Errorf("unexpected server name: %s", result.ServerInfo.Name)
	}
	if result.ServerInfo.Version != "0.1.0" {
		t.Errorf("unexpected server version: %s", result.ServerInfo.Version)
	}
	if result.Capabilities.Tools == nil {
		t.Error("expected tools capability")
	}
	if result.Capabilities.Resources == nil {
		t.Error("expected resources capability")
	}
}

func TestToolCapabilityFiltering(t *testing.T) {
	s := NewServer()
	RegisterTools(s)

	agentCaps := proto.DefaultAgentCapabilities()
	visible := 0
	for _, tool := range s.tools {
		if tool.CapabilityMethod == "" || agentCaps.IsAllowed(tool.CapabilityMethod) {
			visible++
		}
	}
	if visible >= len(s.tools) {
		t.Fatalf("expected some tools hidden for default agent, visible=%d total=%d", visible, len(s.tools))
	}

	hidden := map[string]bool{}
	for name, tool := range s.tools {
		if tool.CapabilityMethod != "" && !agentCaps.IsAllowed(tool.CapabilityMethod) {
			hidden[name] = true
		}
	}
	for _, name := range []string{"create_project", "delete_issue", "delete_project"} {
		if !hidden[name] {
			t.Errorf("expected %s to be hidden for default agent", name)
		}
	}
	for _, name := range []string{"list_issues", "create_issue", "update_issue_state"} {
		if hidden[name] {
			t.Errorf("expected %s to remain visible for default agent", name)
		}
	}
}

func TestListToolsResult(t *testing.T) {
	s := NewServer()
	RegisterTools(s)

	if len(s.tools) != 31 {
		t.Errorf("expected 31 registered tools, got %d", len(s.tools))
	}
}

func TestListTemplatesResult(t *testing.T) {
	result := ListTemplatesResult{
		ResourceTemplates: resourceTemplates,
	}
	if len(result.ResourceTemplates) != 5 {
		t.Errorf("expected 5 templates, got %d", len(result.ResourceTemplates))
	}
}

func TestIssueRefArg(t *testing.T) {
	t.Run("issue_id preferred", func(t *testing.T) {
		got := issueRefArg(map[string]any{"issue_id": "uuid-1", "issue_key": "BRT-1"})
		if got != "uuid-1" {
			t.Fatalf("got %q, want uuid-1", got)
		}
	})
	t.Run("issue_key fallback", func(t *testing.T) {
		got := issueRefArg(map[string]any{"issue_key": "BRT-53"})
		if got != "BRT-53" {
			t.Fatalf("got %q, want BRT-53", got)
		}
	})
	t.Run("empty when neither", func(t *testing.T) {
		if got := issueRefArg(map[string]any{}); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
}

func TestRefShort(t *testing.T) {
	if got := refShort("BRT-32"); got != "BRT-32" {
		t.Fatalf("short key: got %q", got)
	}
	if got := refShort("019ee80b-e431-7f10-b205-a2e10ddef829"); got != "019ee80b" {
		t.Fatalf("uuid prefix: got %q", got)
	}
	if got := refShort(""); got != "(none)" {
		t.Fatalf("empty: got %q", got)
	}
}
