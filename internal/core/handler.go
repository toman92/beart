package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/toman92/beart/internal/proto"
)

type CoreHandler struct {
	db      *DB
	store   *Store
	search  *SearchEngine
	writer  *Writer
	hmacKey []byte
}

func NewCoreHandler(db *DB, store *Store, search *SearchEngine, writer *Writer, hmacKey []byte) *CoreHandler {
	return &CoreHandler{
		db:      db,
		store:   store,
		search:  search,
		writer:  writer,
		hmacKey: hmacKey,
	}
}

func (h *CoreHandler) resolveIssueID(q Querier, idOrKey string) (string, *proto.RPCError) {
	issue, err := h.store.GetIssue(q, idOrKey)
	if err != nil {
		return "", proto.ErrNotFound("issue", idOrKey)
	}
	return issue.ID, nil
}

func readDB(db *DB) *sql.DB {
	return db.Readers[0]
}

func (h *CoreHandler) Handle(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	if req.Method != proto.MethodSessionPing && req.Method != proto.MethodSessionBye {
		if !rc.Actor.Capabilities.IsAllowed(req.Method) {
			return nil, proto.ErrCapabilityDenied(req.Method, rc.Actor.ID)
		}
	}
	switch req.Method {
	case proto.MethodSessionHello:
		return h.handleSessionHello(ctx, rc, req)
	case proto.MethodSessionBye:
		return h.handleSessionBye(ctx, rc, req)
	case proto.MethodSessionPing:
		return h.handleSessionPing(ctx, rc, req)
	case proto.MethodDaemonStatus:
		return h.handleDaemonStatus(ctx, rc, req)

	case proto.MethodProjectCreate, proto.MethodProjectUpdate, proto.MethodProjectDelete, proto.MethodProjectRestore,
		proto.MethodIterationCreate, proto.MethodIterationUpdate, proto.MethodIterationDelete,
		proto.MethodLabelCreate, proto.MethodLabelUpdate, proto.MethodLabelDelete,
		proto.MethodLabelAssign, proto.MethodLabelUnassign, proto.MethodLabelDedupe,
		proto.MethodIssueCreate, proto.MethodIssueUpdate, proto.MethodIssueUpdateState,
		proto.MethodIssueDelete, proto.MethodIssueRestore, proto.MethodIssueReparent,
		proto.MethodIssueSetAssignee, proto.MethodIssueSetPriority, proto.MethodIssueSetDue,
		proto.MethodIssueChangeIteration,
		proto.MethodDependencyAdd, proto.MethodDependencyRemove,
		proto.MethodCommentAdd, proto.MethodCommentUpdate, proto.MethodCommentDelete:
		return h.writeOp(ctx, rc, req)

	case proto.MethodProjectGet:
		return h.handleProjectGet(ctx, rc, req)
	case proto.MethodProjectList:
		return h.handleProjectList(ctx, rc, req)
	case proto.MethodIterationGet:
		return h.handleIterationGet(ctx, rc, req)
	case proto.MethodIterationList:
		return h.handleIterationList(ctx, rc, req)
	case proto.MethodLabelGet:
		return h.handleLabelGet(ctx, rc, req)
	case proto.MethodLabelList:
		return h.handleLabelList(ctx, rc, req)
	case proto.MethodIssueGet:
		return h.handleIssueGet(ctx, rc, req)
	case proto.MethodIssueGetTree:
		return h.handleIssueGetTree(ctx, rc, req)
	case proto.MethodIssueList:
		return h.handleIssueList(ctx, rc, req)
	case proto.MethodDependencyList:
		return h.handleDependencyList(ctx, rc, req)
	case proto.MethodCommentList:
		return h.handleCommentList(ctx, rc, req)
	case proto.MethodCommentGet:
		return h.handleCommentGet(ctx, rc, req)
	case proto.MethodSearchIssues:
		return h.handleSearchIssues(ctx, rc, req)
	case proto.MethodAuditVerify:
		return h.handleAuditVerify(ctx, rc, req)
	case proto.MethodAuditListActivities:
		return h.handleAuditListActivities(ctx, rc, req)
	case proto.MethodAgentAdd:
		return h.handleAgentAdd(ctx, rc, req)
	case proto.MethodAgentList:
		return h.handleAgentList(ctx, rc, req)
	case proto.MethodAgentRevoke:
		return h.handleAgentRevoke(ctx, rc, req)
	case proto.MethodAgentUpdate:
		return h.handleAgentUpdate(ctx, rc, req)
	case proto.MethodAgentRotateToken:
		return h.handleRotateToken(ctx, rc, req)
	case proto.MethodUserAdd:
		return h.handleUserAdd(ctx, rc, req)
	case proto.MethodUserList:
		return h.handleUserList(ctx, rc, req)
	case proto.MethodUserRevoke:
		return h.handleUserRevoke(ctx, rc, req)
	case proto.MethodUserRotateToken:
		return h.handleRotateToken(ctx, rc, req)
	default:
		return nil, proto.NewError(-32601, "Method not found: "+req.Method, nil)
	}
}

func (h *CoreHandler) writeOp(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	wr := proto.NewWriteRequest(req.Method, req.Params, rc.Actor.ID)
	h.writer.Submit(wr)
	result := <-wr.Result
	return result.Data, result.Error
}

func (h *CoreHandler) handleSessionHello(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	return reply(map[string]interface{}{
		"actor":            rc.Actor,
		"protocol_version": rc.ProtocolVersion,
	})
}

func (h *CoreHandler) handleSessionBye(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	return reply(map[string]bool{"success": true})
}

func (h *CoreHandler) handleSessionPing(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	return reply(map[string]bool{"pong": true})
}

func (h *CoreHandler) handleDaemonStatus(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	return reply(map[string]interface{}{
		"version": "0.2.1",
		"healthy": true,
	})
}

func (h *CoreHandler) handleProjectGet(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.ProjectGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	project, err := h.store.GetProject(readDB(h.db), params.ProjectID)
	if err != nil {
		return nil, proto.ErrNotFound("project", params.ProjectID)
	}
	return reply(project)
}

func (h *CoreHandler) handleProjectList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.ProjectListParams
	if req.Params != nil {
		_ = json.Unmarshal(req.Params, &params)
	}
	projects, err := h.store.ListProjects(readDB(h.db), params.Limit)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return reply(proto.PageResponse[*proto.Project]{
		Items: projects,
	})
}

func (h *CoreHandler) handleIterationGet(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.IterationGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	it, err := h.store.GetIteration(readDB(h.db), params.IterationID)
	if err != nil {
		return nil, proto.ErrNotFound("iteration", params.IterationID)
	}
	return reply(it)
}

func (h *CoreHandler) handleIterationList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.IterationListParams
	if req.Params != nil {
		_ = json.Unmarshal(req.Params, &params)
	}
	if params.ProjectID != "" {
		project, err := h.store.GetProject(readDB(h.db), params.ProjectID)
		if err != nil {
			return nil, proto.ErrNotFound("project", params.ProjectID)
		}
		params.ProjectID = project.ID
	}
	its, err := h.store.ListIterations(readDB(h.db), params.ProjectID, params.Limit)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return reply(proto.PageResponse[*proto.Iteration]{
		Items: its,
	})
}

func (h *CoreHandler) handleLabelGet(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.LabelGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	label, err := h.store.GetLabel(readDB(h.db), params.LabelID)
	if err != nil {
		return nil, proto.ErrNotFound("label", params.LabelID)
	}
	return reply(label)
}

func (h *CoreHandler) handleLabelList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.LabelListParams
	if req.Params != nil {
		_ = json.Unmarshal(req.Params, &params)
	}
	if params.ProjectID != "" {
		project, err := h.store.GetProject(readDB(h.db), params.ProjectID)
		if err != nil {
			return nil, proto.ErrNotFound("project", params.ProjectID)
		}
		params.ProjectID = project.ID
	}
	labels, err := h.store.ListLabels(readDB(h.db), params.ProjectID, params.Limit)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return reply(proto.PageResponse[*proto.Label]{
		Items: labels,
	})
}

func (h *CoreHandler) handleIssueGet(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.IssueGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	rdb := readDB(h.db)
	issue, err := h.store.GetIssue(rdb, params.IssueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", params.IssueID)
	}
	issueID := issue.ID
	children, _ := h.store.GetIssueChildren(rdb, issueID)
	blocking, _ := h.store.GetIssueBlocking(rdb, issueID)
	blockedBy, _ := h.store.GetIssueBlockedBy(rdb, issueID)
	labels, err := h.store.GetIssueLabels(rdb, issueID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	if labels == nil {
		labels = []*proto.Label{}
	}
	issue.Labels = labels
	var parent *proto.Issue
	if issue.ParentID != nil {
		parent, _ = h.store.GetIssue(rdb, *issue.ParentID)
	}
	return reply(proto.IssueGetResult{
		Issue: issue,
		Refs: proto.IssueRefs{
			Parent:     parent,
			Children:   children,
			ChildCount: len(children),
			Blocking:   blocking,
			BlockedBy:  blockedBy,
			Labels:     labels,
		},
	})
}

func (h *CoreHandler) handleIssueGetTree(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.IssueGetTreeParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if params.Depth <= 0 {
		params.Depth = 10
	}
	rdb := readDB(h.db)
	issueID, rpcErr := h.resolveIssueID(rdb, params.IssueID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	tree, rpcErr := h.buildIssueTree(rdb, issueID, 0, params.Depth)
	if rpcErr != nil {
		return nil, rpcErr
	}
	return reply(tree)
}

func (h *CoreHandler) buildIssueTree(rdb *sql.DB, issueID string, depth, maxDepth int) (*proto.IssueTreeResult, *proto.RPCError) {
	if depth >= maxDepth {
		return nil, nil
	}
	issue, err := h.store.GetIssue(rdb, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	children, err := h.store.GetIssueChildren(rdb, issueID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	result := &proto.IssueTreeResult{Issue: issue}
	for _, child := range children {
		childResult, rpcErr := h.buildIssueTree(rdb, child.ID, depth+1, maxDepth)
		if rpcErr != nil {
			return nil, rpcErr
		}
		if childResult != nil {
			result.Children = append(result.Children, childResult)
		}
	}
	return result, nil
}

func (h *CoreHandler) handleIssueList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.IssueListParams
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, proto.ErrValidation("params", "invalid JSON")
		}
	}
	if params.Sort != "" && !proto.ValidIssueListSort(params.Sort) {
		return nil, proto.ErrValidation("sort", "must be one of: state_importance, updated_at, created_at, priority, due_date, sequence_number")
	}
	if params.Order != "" && !proto.ValidIssueListOrder(params.Order) {
		return nil, proto.ErrValidation("order", "must be asc or desc")
	}
	maxLimit := params.Limit
	if maxLimit <= 0 || maxLimit > 200 {
		maxLimit = 50
	}
	rdb := readDB(h.db)
	issues, err := h.store.ListIssues(rdb, maxLimit, params.Cursor, params.Sort, params.Order, params.Filter)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	nextCursor := ""
	if len(issues) > maxLimit {
		nextCursor = issues[maxLimit-1].ID
		issues = issues[:maxLimit]
	}
	for _, issue := range issues {
		labels, err := h.store.GetIssueLabels(rdb, issue.ID)
		if err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
		if labels == nil {
			labels = []*proto.Label{}
		}
		issue.Labels = labels
	}
	return reply(proto.PageResponse[*proto.Issue]{
		Items:      issues,
		NextCursor: nextCursor,
	})
}

func (h *CoreHandler) handleDependencyList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.DependencyListParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	rdb := readDB(h.db)
	issueID, rpcErr := h.resolveIssueID(rdb, params.IssueID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blocking, _ := h.store.GetIssueBlocking(rdb, issueID)
	blockedBy, _ := h.store.GetIssueBlockedBy(rdb, issueID)
	if blocking == nil {
		blocking = []*proto.Issue{}
	}
	if blockedBy == nil {
		blockedBy = []*proto.Issue{}
	}
	return reply(proto.DependencyListResult{
		Blocking:  blocking,
		BlockedBy: blockedBy,
	})
}

func (h *CoreHandler) handleCommentList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.CommentListParams
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, proto.ErrValidation("params", "invalid JSON")
		}
	}
	if params.IssueID == "" {
		return nil, proto.ErrValidation("issue_id", "required")
	}
	rdb := readDB(h.db)
	issueID, rpcErr := h.resolveIssueID(rdb, params.IssueID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	maxLimit := params.Limit
	if maxLimit <= 0 || maxLimit > 200 {
		maxLimit = 50
	}
	comments, err := h.store.ListComments(rdb, issueID, maxLimit+1, params.Cursor)
	if err != nil {
		if errors.Is(err, errUnknownCommentCursor) {
			return nil, proto.ErrValidation("cursor", "unknown comment cursor")
		}
		return nil, proto.ErrInternal(err.Error())
	}
	nextCursor := ""
	if len(comments) > maxLimit {
		nextCursor = comments[maxLimit-1].ID
		comments = comments[:maxLimit]
	}
	if comments == nil {
		comments = []*proto.IssueComment{}
	}
	return reply(proto.PageResponse[*proto.IssueComment]{
		Items:      comments,
		NextCursor: nextCursor,
	})
}

func (h *CoreHandler) handleCommentGet(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.CommentGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	comment, err := h.store.GetComment(readDB(h.db), params.CommentID)
	if err != nil {
		return nil, proto.ErrNotFound("comment", params.CommentID)
	}
	return reply(comment)
}

func (h *CoreHandler) handleSearchIssues(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.SearchIssuesParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if params.Query == "" {
		return nil, proto.ErrValidation("query", "required")
	}
	results, err := h.search.SearchIssues(readDB(h.db), params.Query, params.Limit)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return reply(proto.PageResponse[*proto.SearchResult]{
		Items: results,
	})
}

func (h *CoreHandler) handleAuditVerify(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	result, err := VerifyChain(h.db.Writer, h.hmacKey)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return reply(result)
}

func (h *CoreHandler) handleAuditListActivities(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.AuditListActivitiesParams
	if req.Params != nil {
		_ = json.Unmarshal(req.Params, &params)
	}
	rdb := readDB(h.db)
	issueID := params.IssueID
	if issueID != "" {
		var rpcErr *proto.RPCError
		issueID, rpcErr = h.resolveIssueID(rdb, params.IssueID)
		if rpcErr != nil {
			return nil, rpcErr
		}
	}
	activities, err := h.store.ListActivities(rdb, issueID, params.Limit, params.Cursor)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	maxLimit := params.Limit
	if maxLimit <= 0 || maxLimit > 200 {
		maxLimit = 50
	}
	nextCursor := ""
	if len(activities) > maxLimit {
		nextCursor = activities[maxLimit-1].ID
		activities = activities[:maxLimit]
	}
	return reply(proto.PageResponse[*proto.Activity]{
		Items:      activities,
		NextCursor: nextCursor,
	})
}

// newActorToken generates a bearer token and the hash stored for it.
func newActorToken() (token, tokenHash string, rpcErr *proto.RPCError) {
	tokenKey := make([]byte, 32)
	if _, err := rand.Read(tokenKey); err != nil {
		return "", "", proto.ErrInternal("failed to generate token")
	}
	token = "bt_" + base64.RawURLEncoding.EncodeToString(tokenKey)
	return token, fmt.Sprintf("%x", sha256.Sum256([]byte(token))), nil
}

func (h *CoreHandler) handleAgentAdd(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.AgentAddParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if params.Name == "" {
		return nil, proto.ErrValidation("name", "required")
	}
	token, tokenHash, rpcErr := newActorToken()
	if rpcErr != nil {
		return nil, rpcErr
	}

	id := NewUUIDv7()
	caps := proto.DefaultAgentCapabilities()
	if params.Capabilities != nil {
		caps = *params.Capabilities
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"actor": map[string]interface{}{
			"id":           id,
			"name":         params.Name,
			"kind":         string(proto.ActorKindAgent),
			"capabilities": caps,
			"enabled":      true,
		},
		"token_hash": tokenHash,
	})
	wr := proto.NewWriteRequest(proto.MethodAgentAdd, payload, rc.Actor.ID)
	h.writer.Submit(wr)
	result := <-wr.Result
	if result.Error != nil {
		return nil, result.Error
	}
	return reply(proto.AgentAddResult{
		AgentResult: proto.AgentResult{
			ID:      id,
			Name:    params.Name,
			Kind:    proto.ActorKindAgent,
			Enabled: true,
		},
		Token: token,
	})
}

func (h *CoreHandler) handleAgentList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	actors, err := h.store.ListActors(readDB(h.db), 200)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	var results []proto.AgentResult
	for _, a := range actors {
		results = append(results, proto.AgentResult{
			ID:      a.ID,
			Name:    a.Name,
			Kind:    a.Kind,
			Enabled: a.Enabled,
		})
	}
	return reply(proto.PageResponse[proto.AgentResult]{
		Items: results,
	})
}

func (h *CoreHandler) handleAgentRevoke(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.AgentRevokeParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	wr := proto.NewWriteRequest(proto.MethodAgentRevoke, req.Params, rc.Actor.ID)
	h.writer.Submit(wr)
	result := <-wr.Result
	if result.Error != nil {
		return nil, result.Error
	}
	return reply(map[string]bool{"success": true})
}

func (h *CoreHandler) handleAgentUpdate(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.AgentUpdateParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	updates := map[string]interface{}{}
	if params.Name != nil {
		updates["name"] = *params.Name
	}
	if params.Capabilities != nil {
		capsJSON, _ := json.Marshal(params.Capabilities)
		updates["capabilities"] = string(capsJSON)
	}
	if err := h.store.UpdateActor(h.db.Writer, params.ID, updates); err != nil {
		return nil, toRPC(err)
	}
	actor, err := h.store.GetActor(h.db.Writer, params.ID)
	if err != nil {
		return nil, proto.ErrNotFound("agent", params.ID)
	}
	return reply(proto.AgentResult{
		ID:      actor.ID,
		Name:    actor.Name,
		Kind:    actor.Kind,
		Enabled: actor.Enabled,
	})
}

func (h *CoreHandler) handleUserAdd(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.UserAddParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if params.Name == "" {
		return nil, proto.ErrValidation("name", "required")
	}
	token, tokenHash, rpcErr := newActorToken()
	if rpcErr != nil {
		return nil, rpcErr
	}

	id := NewUUIDv7()
	caps := proto.DefaultHumanCapabilities()
	if params.Capabilities != nil {
		caps = *params.Capabilities
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"actor": map[string]interface{}{
			"id":           id,
			"name":         params.Name,
			"kind":         string(proto.ActorKindUser),
			"capabilities": caps,
			"enabled":      true,
		},
		"token_hash": tokenHash,
		"event_type": "human_token_issued",
	})
	wr := proto.NewWriteRequest(proto.MethodUserAdd, payload, rc.Actor.ID)
	h.writer.Submit(wr)
	result := <-wr.Result
	if result.Error != nil {
		return nil, result.Error
	}
	return reply(proto.UserAddResult{
		UserResult: proto.UserResult{
			ID:      id,
			Name:    params.Name,
			Kind:    proto.ActorKindUser,
			Enabled: true,
		},
		Token: token,
	})
}

func (h *CoreHandler) handleUserList(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	actors, err := h.store.ListActors(readDB(h.db), 200)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	var results []proto.UserResult
	for _, a := range actors {
		if a.Kind != proto.ActorKindUser {
			continue
		}
		results = append(results, proto.UserResult{
			ID:      a.ID,
			Name:    a.Name,
			Kind:    a.Kind,
			Enabled: a.Enabled,
		})
	}
	return reply(proto.PageResponse[proto.UserResult]{
		Items: results,
	})
}

// handleRotateToken serves user.rotate_token and agent.rotate_token. Only the
// hash goes to the writer; the token itself exists only in this reply.
func (h *CoreHandler) handleRotateToken(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.RotateTokenParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if params.ID == "" {
		return nil, proto.ErrValidation("id", "required")
	}
	token, tokenHash, rpcErr := newActorToken()
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload, _ := json.Marshal(rotateTokenPayload{ID: params.ID, TokenHash: tokenHash})
	wr := proto.NewWriteRequest(req.Method, payload, rc.Actor.ID)
	h.writer.Submit(wr)
	written := <-wr.Result
	if written.Error != nil {
		return nil, written.Error
	}
	var result proto.RotateTokenResult
	if err := json.Unmarshal(written.Data, &result); err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	result.Token = token
	return reply(result)
}

func (h *CoreHandler) handleUserRevoke(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	var params proto.UserRevokeParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	wr := proto.NewWriteRequest(proto.MethodUserRevoke, req.Params, rc.Actor.ID)
	h.writer.Submit(wr)
	result := <-wr.Result
	if result.Error != nil {
		return nil, result.Error
	}
	return reply(map[string]bool{"success": true})
}
