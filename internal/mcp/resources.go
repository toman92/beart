package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tomanator/beart/internal/client"
	"github.com/tomanator/beart/internal/proto"
)

type ResourcesHandler struct {
	server *Server
}

func NewResourcesHandler(s *Server) *ResourcesHandler {
	return &ResourcesHandler{server: s}
}

var resourceTemplates = []ResourceTemplate{
	{
		URITemplate: "beart://issue/{issue_key}",
		Name:        "Issue",
		Description: "Full issue details with refs",
		MimeType:    "application/json",
	},
	{
		URITemplate: "beart://project/{project_id}",
		Name:        "Project",
		Description: "Project details with issue counts by state",
		MimeType:    "application/json",
	},
	{
		URITemplate: "beart://iteration/{iteration_id}",
		Name:        "Iteration",
		Description: "Iteration details with derived status and issue counts",
		MimeType:    "application/json",
	},
	{
		URITemplate: "beart://issue/{issue_key}/log",
		Name:        "Issue Activity Log",
		Description: "Paginated activity history for an issue",
		MimeType:    "application/json",
	},
	{
		URITemplate: "beart://issue/{issue_key}/comments",
		Name:        "Issue Comments",
		Description: "Paginated comments for an issue",
		MimeType:    "application/json",
	},
}

func (rh *ResourcesHandler) HandleTemplates(ctx context.Context, req *proto.Request) error {
	return rh.server.transport.WriteResult(req.ID, ListTemplatesResult{
		ResourceTemplates: resourceTemplates,
	})
}

func (rh *ResourcesHandler) HandleList(ctx context.Context, req *proto.Request) error {
	return rh.server.transport.WriteResult(req.ID, map[string]any{
		"resources": []Resource{},
	})
}

func (rh *ResourcesHandler) HandleRead(ctx context.Context, req *proto.Request) error {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return rh.server.transport.WriteError(req.ID, MCPCodeInvalidParams, "Invalid resources/read params", nil)
	}

	content, err := rh.resolveURI(ctx, params.URI)
	if err != nil {
		return rh.server.transport.WriteError(req.ID, MCPCodeInternalError, err.Error(), nil)
	}

	return rh.server.transport.WriteResult(req.ID, ResourceReadResult{
		Contents: []ResourceContent{*content},
	})
}

func (rh *ResourcesHandler) resolveURI(ctx context.Context, uri string) (*ResourceContent, error) {
	cl := rh.server.client

	switch {
	case strings.HasPrefix(uri, "beart://issue/") && strings.HasSuffix(uri, "/log"):
		issueKey := strings.TrimPrefix(uri, "beart://issue/")
		issueKey = strings.TrimSuffix(issueKey, "/log")
		return rh.resolveIssueLog(ctx, cl, issueKey)

	case strings.HasPrefix(uri, "beart://issue/") && strings.HasSuffix(uri, "/comments"):
		issueKey := strings.TrimPrefix(uri, "beart://issue/")
		issueKey = strings.TrimSuffix(issueKey, "/comments")
		return rh.resolveIssueComments(ctx, cl, issueKey)

	case strings.HasPrefix(uri, "beart://issue/"):
		issueKey := strings.TrimPrefix(uri, "beart://issue/")
		return rh.resolveIssue(ctx, cl, issueKey)

	case strings.HasPrefix(uri, "beart://project/"):
		projectID := strings.TrimPrefix(uri, "beart://project/")
		return rh.resolveProject(ctx, cl, projectID)

	case strings.HasPrefix(uri, "beart://iteration/"):
		iterationID := strings.TrimPrefix(uri, "beart://iteration/")
		return rh.resolveIteration(ctx, cl, iterationID)

	default:
		return nil, fmt.Errorf("unknown resource URI: %s", uri)
	}
}

func (rh *ResourcesHandler) resolveIssue(ctx context.Context, cl *client.Client, issueKey string) (*ResourceContent, error) {
	params := proto.IssueGetParams{IssueID: issueKey}
	result := &proto.IssueGetResult{}
	if err := cl.Call(ctx, proto.MethodIssueGet, params, result); err != nil {
		return nil, fmt.Errorf("get issue: %w", err)
	}

	data := map[string]any{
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

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal issue: %w", err)
	}

	return &ResourceContent{
		URI:      uriForIssue(issueKey),
		MimeType: "application/json",
		Text:     string(raw),
	}, nil
}

func (rh *ResourcesHandler) resolveProject(ctx context.Context, cl *client.Client, projectID string) (*ResourceContent, error) {
	params := proto.ProjectGetParams{ProjectID: projectID}
	project := &proto.Project{}
	if err := cl.Call(ctx, proto.MethodProjectGet, params, project); err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}

	raw, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal project: %w", err)
	}

	return &ResourceContent{
		URI:      "beart://project/" + projectID,
		MimeType: "application/json",
		Text:     string(raw),
	}, nil
}

func (rh *ResourcesHandler) resolveIteration(ctx context.Context, cl *client.Client, iterationID string) (*ResourceContent, error) {
	params := proto.IterationGetParams{IterationID: iterationID}
	iteration := &proto.Iteration{}
	if err := cl.Call(ctx, proto.MethodIterationGet, params, iteration); err != nil {
		return nil, fmt.Errorf("get iteration: %w", err)
	}

	raw, err := json.MarshalIndent(iteration, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal iteration: %w", err)
	}

	return &ResourceContent{
		URI:      "beart://iteration/" + iterationID,
		MimeType: "application/json",
		Text:     string(raw),
	}, nil
}

func (rh *ResourcesHandler) resolveIssueLog(ctx context.Context, cl *client.Client, issueKey string) (*ResourceContent, error) {
	params := proto.AuditListActivitiesParams{
		IssueID: issueKey,
	}
	result := &proto.PageResponse[proto.Activity]{}
	if err := cl.Call(ctx, proto.MethodAuditListActivities, params, result); err != nil {
		return nil, fmt.Errorf("list activities: %w", err)
	}

	pageResult := map[string]any{
		"items":      result.Items,
		"nextCursor": result.NextCursor,
	}
	raw, err := json.MarshalIndent(pageResult, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal activities: %w", err)
	}

	return &ResourceContent{
		URI:      uriForIssue(issueKey) + "/log",
		MimeType: "application/json",
		Text:     string(raw),
	}, nil
}

func (rh *ResourcesHandler) resolveIssueComments(ctx context.Context, cl *client.Client, issueKey string) (*ResourceContent, error) {
	params := proto.CommentListParams{
		IssueID: issueKey,
	}
	result := &proto.PageResponse[proto.IssueComment]{}
	if err := cl.Call(ctx, proto.MethodCommentList, params, result); err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}

	pageResult := map[string]any{
		"items":      result.Items,
		"nextCursor": result.NextCursor,
	}
	raw, err := json.MarshalIndent(pageResult, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal comments: %w", err)
	}

	return &ResourceContent{
		URI:      uriForIssue(issueKey) + "/comments",
		MimeType: "application/json",
		Text:     string(raw),
	}, nil
}

func uriForIssue(issueKey string) string {
	return "beart://issue/" + issueKey
}
