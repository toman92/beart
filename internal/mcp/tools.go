package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/toman92/beart/internal/proto"
)

var toolCapabilityMethods = map[string]string{
	"create_project":     proto.MethodProjectCreate,
	"list_projects":      proto.MethodProjectList,
	"get_project":        proto.MethodProjectGet,
	"update_project":     proto.MethodProjectUpdate,
	"create_issue":       proto.MethodIssueCreate,
	"update_issue":       proto.MethodIssueUpdate,
	"update_issue_state": proto.MethodIssueUpdateState,
	"get_issue":          proto.MethodIssueGet,
	"get_issue_tree":     proto.MethodIssueGetTree,
	"list_issues":        proto.MethodIssueList,
	"search_issues":      proto.MethodSearchIssues,
	"add_dependency":     proto.MethodDependencyAdd,
	"remove_dependency":  proto.MethodDependencyRemove,
	"list_dependencies":  proto.MethodDependencyList,
	"add_comment":        proto.MethodCommentAdd,
	"update_comment":     proto.MethodCommentUpdate,
	"list_comments":      proto.MethodCommentList,
	"manage_labels":      proto.MethodLabelAssign,
	"list_labels":        proto.MethodLabelList,
	"update_label":       proto.MethodLabelUpdate,
	"list_iterations":    proto.MethodIterationList,
	"get_iteration":      proto.MethodIterationGet,
	"create_iteration":   proto.MethodIterationCreate,
	"update_iteration":   proto.MethodIterationUpdate,
	"list_activities":    proto.MethodAuditListActivities,
	"create_label":       proto.MethodLabelCreate,
	"delete_label":       proto.MethodLabelDelete,
	"delete_project":     proto.MethodProjectDelete,
	"delete_issue":       proto.MethodIssueDelete,
	"delete_iteration":   proto.MethodIterationDelete,
	"delete_comment":     proto.MethodCommentDelete,
}

func RegisterTools(s *Server) {
	tools := []*RegisteredTool{
		createProjectTool(),
		listProjectsTool(),
		getProjectTool(),
		updateProjectTool(),
		createIssueTool(),
		updateIssueTool(),
		updateIssueStateTool(),
		getIssueTool(),
		getIssueTreeTool(),
		listIssuesTool(),
		searchIssuesTool(),
		addDependencyTool(),
		removeDependencyTool(),
		listDependenciesTool(),
		addCommentTool(),
		updateCommentTool(),
		listCommentsTool(),
		manageLabelsTool(),
		listLabelsTool(),
		updateLabelTool(),
		listIterationsTool(),
		getIterationTool(),
		createIterationTool(),
		updateIterationTool(),
		listActivitiesTool(),
		createLabelTool(),
		deleteLabelTool(),
		deleteProjectTool(),
		deleteIssueTool(),
		deleteIterationTool(),
		deleteCommentTool(),
	}
	for _, t := range tools {
		if method, ok := toolCapabilityMethods[t.Definition.Name]; ok {
			t.CapabilityMethod = method
		}
		s.tools[t.Definition.Name] = t
	}
}

func stringArg(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return v
}

// issueRefArg accepts either issue_id or issue_key (common agent mistake).
func issueRefArg(args map[string]any) string {
	if v := stringArg(args, "issue_id"); v != "" {
		return v
	}
	return stringArg(args, "issue_key")
}

func stringPtrArg(args map[string]any, key string) *string {
	v, ok := args[key].(string)
	if !ok || v == "" {
		return nil
	}
	return &v
}

func stringSliceArg(args map[string]any, key string) []string {
	v, ok := args[key].([]any)
	if !ok {
		return nil
	}
	res := make([]string, 0, len(v))
	for _, item := range v {
		if s, ok := item.(string); ok {
			res = append(res, s)
		}
	}
	return res
}

func intArg(args map[string]any, key string) int {
	v, _ := args[key].(float64)
	return int(v)
}

// refShort returns a display prefix safe for short issue keys (e.g. BRT-32) and UUIDs.
func refShort(id string) string {
	if id == "" {
		return "(none)"
	}
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func toolResultFromAny(label string, v any) *ToolResult {
	text := label
	if b, err := json.MarshalIndent(v, "", "  "); err == nil {
		text += "\n" + string(b)
	} else {
		text += "\n(error marshaling JSON)"
	}
	return &ToolResult{
		Content: []ContentBlock{
			{Type: "text", Text: text},
		},
	}
}

func textResult(text string) *ToolResult {
	return &ToolResult{
		Content: []ContentBlock{
			{Type: "text", Text: text},
		},
	}
}

func callDaemon(ctx context.Context, s *Server, method string, params any, result any) *ToolResult {
	err := s.CallDaemon(ctx, method, params, result)
	if err != nil {
		tr := mapDaemonError(method, err)
		if tr != nil {
			return tr
		}
		return &ToolResult{
			Content: []ContentBlock{
				{Type: "text", Text: fmt.Sprintf("System Error: %v", err)},
			},
			IsError: true,
		}
	}
	return nil
}

func createProjectTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "create_project",
			Description: "Create a project with a name and identifier",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":                 map[string]any{"type": "string", "description": "Project display name"},
					"identifier":           map[string]any{"type": "string", "description": "Project key/identifier (2-5 chars, e.g. ENG)"},
					"description":          map[string]any{"type": "string", "description": "Project description"},
					"auto_complete_parent": map[string]any{"type": "string", "description": "Auto-complete behavior: review, done, or off"},
					"auto_reopen_parent":   map[string]any{"type": "boolean", "description": "Auto-reopen parent when child is reopened"},
					"seed_labels":          map[string]any{"type": "boolean", "description": "Seed default labels (default true)"},
					"idempotency_key":      map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"name", "identifier"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.ProjectCreateParams{
				Name:        stringArg(args, "name"),
				Identifier:  stringArg(args, "identifier"),
				Description: stringArg(args, "description"),
			}
			if v := stringArg(args, "auto_complete_parent"); v != "" {
				params.AutoCompleteParent = v
			}
			if v, ok := args["auto_reopen_parent"].(bool); ok {
				params.AutoReopenParent = &v
			}
			if v, ok := args["seed_labels"].(bool); ok {
				params.SeedLabels = &v
			}
			params.IdempotencyKey = stringArg(args, "idempotency_key")

			result := &proto.Project{}
			if tr := callDaemon(ctx, s, proto.MethodProjectCreate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Created project %s (%s)", result.Name, result.Identifier), result)
		},
	}
}

func listProjectsTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_projects",
			Description: "List projects with pagination",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit":  map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor": map[string]any{"type": "string", "description": "Pagination cursor"},
					"sort":   map[string]any{"type": "string", "description": "Sort field: updated_at, created_at, name"},
					"order":  map[string]any{"type": "string", "description": "Sort order: asc or desc"},
				},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.ProjectListParams{
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
					Sort:   stringArg(args, "sort"),
					Order:  stringArg(args, "order"),
				},
			}
			result := &proto.PageResponse[proto.Project]{}
			if tr := callDaemon(ctx, s, proto.MethodProjectList, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d projects", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func getProjectTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "get_project",
			Description: "Get a project by ID or identifier",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string", "description": "Project UUID or identifier (e.g. ENG)"},
				},
				"required": []string{"project_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.ProjectGetParams{
				ProjectID: stringArg(args, "project_id"),
			}
			result := &proto.Project{}
			if tr := callDaemon(ctx, s, proto.MethodProjectGet, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Project: %s (%s)", result.Name, result.Identifier), result)
		},
	}
}

func updateProjectTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_project",
			Description: "Update a project's name, description, or auto-complete settings",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":           map[string]any{"type": "string", "description": "Project UUID or identifier"},
					"name":                 map[string]any{"type": "string", "description": "New project name"},
					"description":          map[string]any{"type": "string", "description": "New description"},
					"auto_complete_parent": map[string]any{"type": "string", "description": "State that auto-completes parent issues"},
					"auto_reopen_parent":   map[string]any{"type": "boolean", "description": "Reopen parent when child reopens"},
					"expected_version":     map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":      map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"project_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.ProjectUpdateParams{
				ProjectID:          stringArg(args, "project_id"),
				Name:               stringPtrArg(args, "name"),
				Description:        stringPtrArg(args, "description"),
				AutoCompleteParent: stringPtrArg(args, "auto_complete_parent"),
				ExpectedVersion:    intArg(args, "expected_version"),
				IdempotencyKey:     stringArg(args, "idempotency_key"),
			}
			if v, ok := args["auto_reopen_parent"].(bool); ok {
				params.AutoReopenParent = &v
			}
			result := &proto.Project{}
			if tr := callDaemon(ctx, s, proto.MethodProjectUpdate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Updated project %s", result.Identifier), result)
		},
	}
}

func createIssueTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "create_issue",
			Description: "Create a new issue in a project",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":      map[string]any{"type": "string", "description": "Project UUID"},
					"title":           map[string]any{"type": "string", "description": "Issue title (max 512 chars)"},
					"description":     map[string]any{"type": "string", "description": "Issue description in markdown"},
					"state":           map[string]any{"type": "string", "description": "Initial state: backlog, todo, in_progress, review, done"},
					"priority":        map[string]any{"type": "string", "description": "Priority: urgent, high, medium, low, none"},
					"parent_id":       map[string]any{"type": "string", "description": "Parent issue UUID for sub-tasks"},
					"iteration_id":    map[string]any{"type": "string", "description": "Iteration UUID"},
					"assignee_id":     map[string]any{"type": "string", "description": "Actor UUID to assign"},
					"due_date":        map[string]any{"type": "string", "description": "Due date (YYYY-MM-DD)"},
					"labels":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label IDs to attach"},
					"label_names":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label names to attach (created if missing)"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"project_id", "title"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueCreateParams{
				ProjectID:      stringArg(args, "project_id"),
				Title:          stringArg(args, "title"),
				Description:    stringArg(args, "description"),
				State:          stringArg(args, "state"),
				Priority:       stringArg(args, "priority"),
				ParentID:       stringPtrArg(args, "parent_id"),
				IterationID:    stringPtrArg(args, "iteration_id"),
				AssigneeID:     stringPtrArg(args, "assignee_id"),
				DueDate:        stringPtrArg(args, "due_date"),
				Labels:         stringSliceArg(args, "labels"),
				LabelNames:     stringSliceArg(args, "label_names"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			result := &proto.Issue{}
			if tr := callDaemon(ctx, s, proto.MethodIssueCreate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Created %s: %s", result.IssueKey, result.Title), result)
		},
	}
}

func updateIssueTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_issue",
			Description: "Update an issue's fields",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":         map[string]any{"type": "string", "description": "Issue UUID"},
					"title":            map[string]any{"type": "string", "description": "New title"},
					"description":      map[string]any{"type": "string", "description": "New description in markdown"},
					"priority":         map[string]any{"type": "string", "description": "Priority: urgent, high, medium, low, none"},
					"assignee_id":      map[string]any{"type": "string", "description": "Actor UUID to assign"},
					"due_date":         map[string]any{"type": "string", "description": "Due date (YYYY-MM-DD)"},
					"iteration_id":     map[string]any{"type": "string", "description": "Iteration UUID"},
					"labels":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label IDs to set"},
					"label_names":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label names to set (created if missing)"},
					"expected_version": map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueUpdateParams{
				IssueID:         issueRefArg(args),
				Title:           stringPtrArg(args, "title"),
				Description:     stringPtrArg(args, "description"),
				Priority:        stringPtrArg(args, "priority"),
				AssigneeID:      stringPtrArg(args, "assignee_id"),
				DueDate:         stringPtrArg(args, "due_date"),
				IterationID:     stringPtrArg(args, "iteration_id"),
				Labels:          stringSliceArg(args, "labels"),
				LabelNames:      stringSliceArg(args, "label_names"),
				ExpectedVersion: intArg(args, "expected_version"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := &proto.Issue{}
			if tr := callDaemon(ctx, s, proto.MethodIssueUpdate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Updated %s", result.IssueKey), result)
		},
	}
}

func updateIssueStateTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_issue_state",
			Description: "Transition an issue's state (blocker-checked)",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":         map[string]any{"type": "string", "description": "Issue UUID or key (e.g. BRT-47)"},
					"issue_key":        map[string]any{"type": "string", "description": "Alias for issue_id — issue key (e.g. BRT-47)"},
					"state":            map[string]any{"type": "string", "description": "Target state: backlog, todo, in_progress, review, done"},
					"expected_version": map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"issue_id", "state"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueUpdateStateParams{
				IssueID:         issueRefArg(args),
				State:           stringArg(args, "state"),
				ExpectedVersion: intArg(args, "expected_version"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := &proto.IssueUpdateStateResult{}
			if tr := callDaemon(ctx, s, proto.MethodIssueUpdateState, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Issue %s → %s", refShort(result.ID), result.State), result)
		},
	}
}

func getIssueTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "get_issue",
			Description: "Get an issue with refs and counts (not full nested expansion)",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":  map[string]any{"type": "string", "description": "Issue UUID or issue key (e.g. ENG-104)"},
					"issue_key": map[string]any{"type": "string", "description": "Alias for issue_id — issue key (e.g. ENG-104)"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueGetParams{
				IssueID: issueRefArg(args),
			}
			result := &proto.IssueGetResult{}
			if tr := callDaemon(ctx, s, proto.MethodIssueGet, params, result); tr != nil {
				return tr
			}
			out := map[string]any{
				"issue": result.Issue,
				"refs": map[string]any{
					"parent":      result.Refs.Parent,
					"child_count": result.Refs.ChildCount,
					"children":    result.Refs.Children,
					"blocking":    result.Refs.Blocking,
					"blocked_by":  result.Refs.BlockedBy,
					"labels":      result.Refs.Labels,
					"is_blocked":  len(result.Refs.BlockedBy) > 0,
				},
			}
			label := fmt.Sprintf("%s: %s [%s]", result.Issue.IssueKey, result.Issue.Title, result.Issue.State)
			return toolResultFromAny(label, out)
		},
	}
}

func getIssueTreeTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "get_issue_tree",
			Description: "Full nested expansion of an issue's sub-tree",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id": map[string]any{"type": "string", "description": "Issue UUID"},
					"depth":    map[string]any{"type": "number", "description": "Max nesting depth (default: full)"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueGetTreeParams{
				IssueID: issueRefArg(args),
				Depth:   intArg(args, "depth"),
			}
			result := &proto.IssueTreeResult{}
			if tr := callDaemon(ctx, s, proto.MethodIssueGetTree, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Tree for %s", result.Issue.IssueKey), result)
		},
	}
}

func listIssuesTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_issues",
			Description: "List issues with rich filters and pagination",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit":        map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor":       map[string]any{"type": "string", "description": "Pagination cursor"},
					"sort":         map[string]any{"type": "string", "description": "Sort field: state_importance, updated_at, created_at, priority, due_date, sequence_number"},
					"order":        map[string]any{"type": "string", "description": "Sort order: asc or desc"},
					"project_id":   map[string]any{"type": "string", "description": "Filter by project UUID"},
					"state":        map[string]any{"type": "string", "description": "Filter by state: backlog, todo, in_progress, review, done"},
					"assignee_id":  map[string]any{"type": "string", "description": "Filter by assignee UUID"},
					"label_id":     map[string]any{"type": "string", "description": "Filter by label UUID"},
					"label_key":    map[string]any{"type": "string", "description": "Filter by label name (case-insensitive, cross-project)"},
					"priority":     map[string]any{"type": "string", "description": "Filter by priority: urgent, high, medium, low, none"},
					"iteration_id": map[string]any{"type": "string", "description": "Filter by iteration UUID"},
					"parent_id":    map[string]any{"type": "string", "description": "Filter by parent issue UUID"},
					"due_before":   map[string]any{"type": "string", "description": "Filter: due before date (YYYY-MM-DD)"},
					"due_after":    map[string]any{"type": "string", "description": "Filter: due after date (YYYY-MM-DD)"},
					"has_parent":   map[string]any{"type": "boolean", "description": "Filter: has parent"},
					"has_children": map[string]any{"type": "boolean", "description": "Filter: has children"},
					"blocking":     map[string]any{"type": "boolean", "description": "Filter: issue blocks others"},
					"blocked_by":   map[string]any{"type": "boolean", "description": "Filter: issue is blocked by others"},
				},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			filter := proto.Filter{
				ProjectID:   stringArg(args, "project_id"),
				State:       stringArg(args, "state"),
				AssigneeID:  stringArg(args, "assignee_id"),
				LabelID:     stringArg(args, "label_id"),
				LabelKey:    stringArg(args, "label_key"),
				Priority:    stringArg(args, "priority"),
				IterationID: stringArg(args, "iteration_id"),
				ParentID:    stringArg(args, "parent_id"),
				DueBefore:   stringArg(args, "due_before"),
				DueAfter:    stringArg(args, "due_after"),
			}
			if v, ok := args["has_parent"].(bool); ok {
				filter.HasParent = &v
			}
			if v, ok := args["has_children"].(bool); ok {
				filter.HasChildren = &v
			}
			if v, ok := args["blocking"].(bool); ok {
				filter.Blocking = &v
			}
			if v, ok := args["blocked_by"].(bool); ok {
				filter.BlockedBy = &v
			}

			params := proto.IssueListParams{
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
					Sort:   stringArg(args, "sort"),
					Order:  stringArg(args, "order"),
					Filter: filter,
				},
			}
			result := &proto.PageResponse[proto.Issue]{}
			if tr := callDaemon(ctx, s, proto.MethodIssueList, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d issues", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func searchIssuesTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "search_issues",
			Description: "Full-text search across issues with snippet and rank",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":  map[string]any{"type": "string", "description": "Search query (FTS5 MATCH syntax)"},
					"limit":  map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor": map[string]any{"type": "string", "description": "Pagination cursor"},
				},
				"required": []string{"query"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.SearchIssuesParams{
				Query: stringArg(args, "query"),
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
				},
			}
			result := &proto.PageResponse[proto.SearchResult]{}
			if tr := callDaemon(ctx, s, proto.MethodSearchIssues, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d results for query", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func addDependencyTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "add_dependency",
			Description: "Add a blocking dependency (X blocks Y)",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"blocking_issue_id": map[string]any{"type": "string", "description": "Issue UUID that blocks"},
					"blocked_issue_id":  map[string]any{"type": "string", "description": "Issue UUID that is blocked"},
					"idempotency_key":   map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"blocking_issue_id", "blocked_issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.DependencyAddParams{
				BlockingIssueID: stringArg(args, "blocking_issue_id"),
				BlockedIssueID:  stringArg(args, "blocked_issue_id"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := map[string]any{}
			if tr := callDaemon(ctx, s, proto.MethodDependencyAdd, params, &result); tr != nil {
				return tr
			}
			label := fmt.Sprintf("Dependency added: %s blocks %s", refShort(params.BlockingIssueID), refShort(params.BlockedIssueID))
			return toolResultFromAny(label, result)
		},
	}
}

func removeDependencyTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "remove_dependency",
			Description: "Remove a dependency edge",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"blocking_issue_id": map[string]any{"type": "string", "description": "Issue UUID that blocks"},
					"blocked_issue_id":  map[string]any{"type": "string", "description": "Issue UUID that is blocked"},
					"idempotency_key":   map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"blocking_issue_id", "blocked_issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.DependencyRemoveParams{
				BlockingIssueID: stringArg(args, "blocking_issue_id"),
				BlockedIssueID:  stringArg(args, "blocked_issue_id"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := map[string]any{}
			if tr := callDaemon(ctx, s, proto.MethodDependencyRemove, params, &result); tr != nil {
				return tr
			}
			label := fmt.Sprintf("Dependency removed: %s no longer blocks %s", refShort(params.BlockingIssueID), refShort(params.BlockedIssueID))
			return toolResultFromAny(label, result)
		},
	}
}

func listDependenciesTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_dependencies",
			Description: "List blocking/blocked-by for an issue",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id": map[string]any{"type": "string", "description": "Issue UUID"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.DependencyListParams{
				IssueID: issueRefArg(args),
			}
			result := &proto.DependencyListResult{}
			if tr := callDaemon(ctx, s, proto.MethodDependencyList, params, result); tr != nil {
				return tr
			}
			blockingCount := len(result.Blocking)
			blockedByCount := len(result.BlockedBy)
			label := fmt.Sprintf("Blocking: %d, Blocked by: %d", blockingCount, blockedByCount)
			return toolResultFromAny(label, result)
		},
	}
}

func addCommentTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "add_comment",
			Description: "Add a markdown comment to an issue",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":        map[string]any{"type": "string", "description": "Issue UUID"},
					"body":            map[string]any{"type": "string", "description": "Comment body in markdown (max 64 KiB)"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"issue_id", "body"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			actor := s.Actor()
			params := proto.CommentAddParams{
				IssueID:        issueRefArg(args),
				AuthorID:       actor.ID,
				Body:           stringArg(args, "body"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			result := &proto.IssueComment{}
			if tr := callDaemon(ctx, s, proto.MethodCommentAdd, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Comment added to issue %s", refShort(result.IssueID)), result)
		},
	}
}

func updateCommentTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_comment",
			Description: "Update a comment",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"comment_id":       map[string]any{"type": "string", "description": "Comment UUID"},
					"body":             map[string]any{"type": "string", "description": "New comment body in markdown"},
					"expected_version": map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"comment_id", "body"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.CommentUpdateParams{
				CommentID:       stringArg(args, "comment_id"),
				Body:            stringArg(args, "body"),
				ExpectedVersion: intArg(args, "expected_version"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := &proto.IssueComment{}
			if tr := callDaemon(ctx, s, proto.MethodCommentUpdate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Comment %s updated", refShort(result.ID)), result)
		},
	}
}

func listCommentsTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_comments",
			Description: "List comments for an issue with pagination",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id": map[string]any{"type": "string", "description": "Issue UUID"},
					"limit":    map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor":   map[string]any{"type": "string", "description": "Pagination cursor"},
					"sort":     map[string]any{"type": "string", "description": "Sort field: created_at, updated_at"},
					"order":    map[string]any{"type": "string", "description": "Sort order: asc or desc"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.CommentListParams{
				IssueID: issueRefArg(args),
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
					Sort:   stringArg(args, "sort"),
					Order:  stringArg(args, "order"),
				},
			}
			result := &proto.PageResponse[proto.IssueComment]{}
			if tr := callDaemon(ctx, s, proto.MethodCommentList, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d comments", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func manageLabelsTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "manage_labels",
			Description: "Add or remove labels on an issue by ID or name",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":           map[string]any{"type": "string", "description": "Issue UUID or key (e.g. BRT-47)"},
					"add_labels":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label IDs to add"},
					"add_label_names":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label names to add (created if missing)"},
					"remove_labels":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label IDs to remove"},
					"remove_label_names": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Label names to remove"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			issueID := issueRefArg(args)
			addLabels := stringSliceArg(args, "add_labels")
			addLabelNames := stringSliceArg(args, "add_label_names")
			removeLabels := stringSliceArg(args, "remove_labels")
			removeLabelNames := stringSliceArg(args, "remove_label_names")

			if len(addLabels) > 0 || len(addLabelNames) > 0 {
				assignParams := proto.LabelAssignParams{
					IssueID:    issueID,
					LabelIDs:   addLabels,
					LabelNames: addLabelNames,
				}
				if tr := callDaemon(ctx, s, proto.MethodLabelAssign, assignParams, nil); tr != nil {
					return tr
				}
			}
			if len(removeLabels) > 0 || len(removeLabelNames) > 0 {
				unassignParams := proto.LabelUnassignParams{
					IssueID:    issueID,
					LabelIDs:   removeLabels,
					LabelNames: removeLabelNames,
				}
				if tr := callDaemon(ctx, s, proto.MethodLabelUnassign, unassignParams, nil); tr != nil {
					return tr
				}
			}

			added := len(addLabels) + len(addLabelNames)
			removed := len(removeLabels) + len(removeLabelNames)
			label := fmt.Sprintf("Labels updated on %s: %d added, %d removed", refShort(issueID), added, removed)
			return toolResultFromAny(label, map[string]any{
				"issue_id":           issueID,
				"add_labels":         addLabels,
				"add_label_names":    addLabelNames,
				"remove_labels":      removeLabels,
				"remove_label_names": removeLabelNames,
			})
		},
	}
}

func listLabelsTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_labels",
			Description: "List labels, optionally filtered by project",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string", "description": "Optional project UUID or identifier"},
					"limit":      map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor":     map[string]any{"type": "string", "description": "Pagination cursor"},
				},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.LabelListParams{
				ProjectID: stringArg(args, "project_id"),
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
				},
			}
			result := &proto.PageResponse[proto.Label]{}
			if tr := callDaemon(ctx, s, proto.MethodLabelList, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d labels", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func updateLabelTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_label",
			Description: "Update a label's name or color",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"label_id":         map[string]any{"type": "string", "description": "Label UUID"},
					"name":             map[string]any{"type": "string", "description": "New label name"},
					"color":            map[string]any{"type": "string", "description": "New color (hex)"},
					"expected_version": map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"label_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.LabelUpdateParams{
				LabelID:         stringArg(args, "label_id"),
				Name:            stringPtrArg(args, "name"),
				Color:           stringPtrArg(args, "color"),
				ExpectedVersion: intArg(args, "expected_version"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := &proto.Label{}
			if tr := callDaemon(ctx, s, proto.MethodLabelUpdate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Updated label %s", result.Name), result)
		},
	}
}

func listIterationsTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_iterations",
			Description: "List iterations for a project",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "string", "description": "Project UUID"},
					"limit":      map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor":     map[string]any{"type": "string", "description": "Pagination cursor"},
				},
				"required": []string{"project_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IterationListParams{
				ProjectID: stringArg(args, "project_id"),
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
				},
			}
			result := &proto.PageResponse[proto.Iteration]{}
			if tr := callDaemon(ctx, s, proto.MethodIterationList, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d iterations", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func getIterationTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "get_iteration",
			Description: "Get an iteration by ID",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"iteration_id": map[string]any{"type": "string", "description": "Iteration UUID"},
				},
				"required": []string{"iteration_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IterationGetParams{
				IterationID: stringArg(args, "iteration_id"),
			}
			result := &proto.Iteration{}
			if tr := callDaemon(ctx, s, proto.MethodIterationGet, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Iteration: %s (%s – %s)", result.Name, result.StartDate, result.EndDate), result)
		},
	}
}

func updateIterationTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "update_iteration",
			Description: "Update an iteration's name or dates",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"iteration_id":     map[string]any{"type": "string", "description": "Iteration UUID"},
					"name":             map[string]any{"type": "string", "description": "New iteration name"},
					"start_date":       map[string]any{"type": "string", "description": "New start date (YYYY-MM-DD)"},
					"end_date":         map[string]any{"type": "string", "description": "New end date (YYYY-MM-DD)"},
					"expected_version": map[string]any{"type": "number", "description": "Optimistic concurrency version"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"iteration_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IterationUpdateParams{
				IterationID:     stringArg(args, "iteration_id"),
				Name:            stringPtrArg(args, "name"),
				StartDate:       stringPtrArg(args, "start_date"),
				EndDate:         stringPtrArg(args, "end_date"),
				ExpectedVersion: intArg(args, "expected_version"),
				IdempotencyKey:  stringArg(args, "idempotency_key"),
			}
			result := &proto.Iteration{}
			if tr := callDaemon(ctx, s, proto.MethodIterationUpdate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Updated iteration %s", result.Name), result)
		},
	}
}

func createIterationTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "create_iteration",
			Description: "Create an iteration (sprint) for a project",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":      map[string]any{"type": "string", "description": "Project UUID"},
					"name":            map[string]any{"type": "string", "description": "Iteration name"},
					"start_date":      map[string]any{"type": "string", "description": "Start date (YYYY-MM-DD)"},
					"end_date":        map[string]any{"type": "string", "description": "End date (YYYY-MM-DD)"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key for safe retry"},
				},
				"required": []string{"project_id", "name", "start_date", "end_date"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IterationCreateParams{
				ProjectID:      stringArg(args, "project_id"),
				Name:           stringArg(args, "name"),
				StartDate:      stringArg(args, "start_date"),
				EndDate:        stringArg(args, "end_date"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			result := &proto.Iteration{}
			if tr := callDaemon(ctx, s, proto.MethodIterationCreate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Created iteration %s", result.Name), result)
		},
	}
}

func listActivitiesTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "list_activities",
			Description: "List audit history (by issue or global)",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id": map[string]any{"type": "string", "description": "Optional: filter by issue UUID"},
					"limit":    map[string]any{"type": "number", "description": "Max results (default 50, max 200)"},
					"cursor":   map[string]any{"type": "string", "description": "Pagination cursor"},
				},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.AuditListActivitiesParams{
				IssueID: issueRefArg(args),
				PageRequest: proto.PageRequest{
					Limit:  intArg(args, "limit"),
					Cursor: stringArg(args, "cursor"),
				},
			}
			result := &proto.PageResponse[proto.Activity]{}
			if tr := callDaemon(ctx, s, proto.MethodAuditListActivities, params, result); tr != nil {
				return tr
			}
			pageResult := map[string]any{
				"items":      result.Items,
				"nextCursor": result.NextCursor,
			}
			label := fmt.Sprintf("Found %d activities", len(result.Items))
			if result.NextCursor != "" {
				label += ", more results available"
			}
			return toolResultFromAny(label, pageResult)
		},
	}
}

func createLabelTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "create_label",
			Description: "Create a label in a project (returns existing label if name already exists)",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":      map[string]any{"type": "string", "description": "Project UUID"},
					"name":            map[string]any{"type": "string", "description": "Label name"},
					"color":           map[string]any{"type": "string", "description": "Label color (hex)"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"project_id", "name", "color"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.LabelCreateParams{
				ProjectID:      stringArg(args, "project_id"),
				Name:           stringArg(args, "name"),
				Color:          stringArg(args, "color"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			result := &proto.Label{}
			if tr := callDaemon(ctx, s, proto.MethodLabelCreate, params, result); tr != nil {
				return tr
			}
			return toolResultFromAny(fmt.Sprintf("Created label %s", result.Name), result)
		},
	}
}

func deleteLabelTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "delete_label",
			Description: "Delete a label",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"label_id":        map[string]any{"type": "string", "description": "Label UUID"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"label_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.LabelDeleteParams{
				LabelID:        stringArg(args, "label_id"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			if tr := callDaemon(ctx, s, proto.MethodLabelDelete, params, nil); tr != nil {
				return tr
			}
			return textResult(fmt.Sprintf("Deleted label %s", params.LabelID))
		},
	}
}

func deleteProjectTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "delete_project",
			Description: "Delete a project",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":      map[string]any{"type": "string", "description": "Project UUID"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"project_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.ProjectDeleteParams{
				ProjectID:      stringArg(args, "project_id"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			if tr := callDaemon(ctx, s, proto.MethodProjectDelete, params, nil); tr != nil {
				return tr
			}
			return textResult(fmt.Sprintf("Deleted project %s", params.ProjectID))
		},
	}
}

func deleteIssueTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "delete_issue",
			Description: "Delete an issue",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issue_id":        map[string]any{"type": "string", "description": "Issue UUID or key (e.g. BRT-47)"},
					"issue_key":       map[string]any{"type": "string", "description": "Alias for issue_id — issue key (e.g. BRT-47)"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"issue_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IssueDeleteParams{
				IssueID:        issueRefArg(args),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			if tr := callDaemon(ctx, s, proto.MethodIssueDelete, params, nil); tr != nil {
				return tr
			}
			return textResult(fmt.Sprintf("Deleted issue %s", refShort(params.IssueID)))
		},
	}
}

func deleteIterationTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "delete_iteration",
			Description: "Delete an iteration",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"iteration_id":    map[string]any{"type": "string", "description": "Iteration UUID"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"iteration_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.IterationDeleteParams{
				IterationID:    stringArg(args, "iteration_id"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			if tr := callDaemon(ctx, s, proto.MethodIterationDelete, params, nil); tr != nil {
				return tr
			}
			return textResult(fmt.Sprintf("Deleted iteration %s", params.IterationID))
		},
	}
}

func deleteCommentTool() *RegisteredTool {
	return &RegisteredTool{
		Definition: ToolDefinition{
			Name:        "delete_comment",
			Description: "Delete a comment",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"comment_id":      map[string]any{"type": "string", "description": "Comment UUID"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key"},
				},
				"required": []string{"comment_id"},
			},
		},
		Handler: func(ctx context.Context, s *Server, args map[string]any) *ToolResult {
			params := proto.CommentDeleteParams{
				CommentID:      stringArg(args, "comment_id"),
				IdempotencyKey: stringArg(args, "idempotency_key"),
			}
			if tr := callDaemon(ctx, s, proto.MethodCommentDelete, params, nil); tr != nil {
				return tr
			}
			return textResult(fmt.Sprintf("Deleted comment %s", params.CommentID))
		},
	}
}
