package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/toman92/beart/internal/proto"
)

type Writer struct {
	db       *sql.DB
	store    *Store
	rollup   *RollupEngine
	hmacKey  []byte
	notifier proto.Notifier
	requests chan proto.WriteRequest
}

func NewWriter(db *sql.DB, store *Store, rollup *RollupEngine, hmacKey []byte) *Writer {
	return &Writer{
		db:       db,
		store:    store,
		rollup:   rollup,
		hmacKey:  hmacKey,
		requests: make(chan proto.WriteRequest, 256),
	}
}

func (w *Writer) Start() {
	go w.loop()
}

func (w *Writer) Submit(req proto.WriteRequest) {
	w.requests <- req
}

func (w *Writer) loop() {
	for req := range w.requests {
		w.process(req)
	}
}

func (w *Writer) process(req proto.WriteRequest) {
	if key := extractIdempotencyKey(req.Params); key != "" && req.ActorID != "" {
		cached, err := w.store.GetIdempotency(w.db, req.ActorID, key)
		if err == nil && cached != nil {
			req.Result <- proto.NewWriteResult(json.RawMessage(cached), nil)
			return
		}
	}

	tx, err := w.db.Begin()
	if err != nil {
		req.Result <- proto.NewWriteResult(nil, proto.ErrInternal(err.Error()))
		return
	}
	defer tx.Rollback()

	data, rpcErr := w.execute(tx, req.Method, req.Params, req.ActorID)
	if rpcErr != nil {
		req.Result <- proto.NewWriteResult(nil, rpcErr)
		return
	}

	if key := extractIdempotencyKey(req.Params); key != "" && req.ActorID != "" && data != nil {
		if err := w.store.CacheIdempotency(tx, req.ActorID, key, req.Method, data); err != nil {
			req.Result <- proto.NewWriteResult(nil, proto.ErrInternal(err.Error()))
			return
		}
	}

	if err := tx.Commit(); err != nil {
		req.Result <- proto.NewWriteResult(nil, proto.ErrInternal(err.Error()))
		return
	}

	if w.notifier != nil {
		w.emitNotification(req.Method, data, req.ActorID)
	}

	req.Result <- proto.NewWriteResult(data, nil)
}

func (w *Writer) SetNotifier(n proto.Notifier) {
	w.notifier = n
}

func extractIdempotencyKey(params json.RawMessage) string {
	var p struct {
		IdempotencyKey string `json:"idempotency_key"`
	}
	_ = json.Unmarshal(params, &p)
	return p.IdempotencyKey
}

func (w *Writer) emitNotification(method string, data json.RawMessage, actorID string) {
	now := NowMS()
	switch method {
	case proto.MethodIssueCreate:
		var issue proto.Issue
		if json.Unmarshal(data, &issue) == nil {
			params, _ := json.Marshal(proto.IssueEventParams{
				IssueID:  issue.ID,
				IssueKey: issue.IssueKey,
				Changed:  []string{"title", "state", "priority"},
				ActorID:  actorID,
				At:       issue.CreatedAt,
			})
			w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "issue.created", Params: params})
		}
	case proto.MethodIssueUpdate:
		var issue proto.Issue
		if json.Unmarshal(data, &issue) == nil {
			params, _ := json.Marshal(proto.IssueEventParams{
				IssueID:  issue.ID,
				IssueKey: issue.IssueKey,
				Changed:  []string{"fields"},
				ActorID:  actorID,
				Version:  issue.Version,
				At:       issue.UpdatedAt,
			})
			w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "issue.updated", Params: params})
		}
	case proto.MethodIssueUpdateState:
		var result proto.IssueUpdateStateResult
		if json.Unmarshal(data, &result) == nil {
			params, _ := json.Marshal(proto.IssueEventParams{
				IssueID: result.ID,
				Changed: []string{"state"},
				ActorID: actorID,
				Version: result.Version,
				At:      now,
			})
			w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "issue.state_changed", Params: params})
		}
	case proto.MethodIssueDelete:
		params, _ := json.Marshal(proto.SystemEventParams{
			EventType: "issue.deleted",
			ActorID:   actorID,
			At:        now,
		})
		w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "issue.deleted", Params: params})
	case proto.MethodDependencyAdd:
		params, _ := json.Marshal(proto.SystemEventParams{
			EventType: "dependency.added",
			ActorID:   actorID,
			At:        now,
		})
		w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "dependency.added", Params: params})
	case proto.MethodCommentAdd:
		params, _ := json.Marshal(proto.SystemEventParams{
			EventType: "comment.added",
			ActorID:   actorID,
			At:        now,
		})
		w.notifier.Notify(proto.Notification{JSONRPC: "2.0", Method: "comment.added", Params: params})
	}
}

func toRPC(err error) *proto.RPCError {
	if err == nil {
		return nil
	}
	var rpcErr *proto.RPCError
	if errors.As(err, &rpcErr) {
		return rpcErr
	}
	return proto.ErrInternal(err.Error())
}

func (w *Writer) execute(tx *sql.Tx, method string, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	switch method {
	case proto.MethodIssueCreate:
		return w.execIssueCreate(tx, params, actorID)
	case proto.MethodIssueUpdate:
		return w.execIssueUpdate(tx, params, actorID)
	case proto.MethodIssueUpdateState:
		return w.execIssueUpdateState(tx, params, actorID)
	case proto.MethodIssueDelete:
		return w.execIssueDelete(tx, params, actorID)
	case proto.MethodIssueRestore:
		return w.execIssueRestore(tx, params, actorID)
	case proto.MethodIssueReparent:
		return w.execIssueReparent(tx, params, actorID)
	case proto.MethodIssueSetAssignee:
		return w.execIssueSetAssignee(tx, params, actorID)
	case proto.MethodIssueSetPriority:
		return w.execIssueSetPriority(tx, params, actorID)
	case proto.MethodIssueSetDue:
		return w.execIssueSetDue(tx, params, actorID)
	case proto.MethodIssueChangeIteration:
		return w.execIssueChangeIteration(tx, params, actorID)
	case proto.MethodProjectCreate:
		return w.execProjectCreate(tx, params, actorID)
	case proto.MethodProjectUpdate:
		return w.execProjectUpdate(tx, params, actorID)
	case proto.MethodProjectDelete:
		return w.execProjectDelete(tx, params, actorID)
	case proto.MethodProjectRestore:
		return w.execProjectRestore(tx, params, actorID)
	case proto.MethodIterationCreate:
		return w.execIterationCreate(tx, params, actorID)
	case proto.MethodIterationUpdate:
		return w.execIterationUpdate(tx, params, actorID)
	case proto.MethodIterationDelete:
		return w.execIterationDelete(tx, params, actorID)
	case proto.MethodLabelCreate:
		return w.execLabelCreate(tx, params, actorID)
	case proto.MethodLabelUpdate:
		return w.execLabelUpdate(tx, params, actorID)
	case proto.MethodLabelDelete:
		return w.execLabelDelete(tx, params, actorID)
	case proto.MethodLabelAssign:
		return w.execLabelAssign(tx, params, actorID)
	case proto.MethodLabelUnassign:
		return w.execLabelUnassign(tx, params, actorID)
	case proto.MethodLabelDedupe:
		return w.execLabelDedupe(tx, params, actorID)
	case proto.MethodDependencyAdd:
		return w.execDependencyAdd(tx, params, actorID)
	case proto.MethodDependencyRemove:
		return w.execDependencyRemove(tx, params, actorID)
	case proto.MethodCommentAdd:
		return w.execCommentAdd(tx, params, actorID)
	case proto.MethodCommentUpdate:
		return w.execCommentUpdate(tx, params, actorID)
	case proto.MethodCommentDelete:
		return w.execCommentDelete(tx, params, actorID)
	case proto.MethodAgentAdd:
		return w.execAgentCreate(tx, params, actorID)
	case proto.MethodAgentRevoke:
		return w.execAgentRevoke(tx, params, actorID)
	case proto.MethodAgentRotateToken:
		return w.execAgentRotateToken(tx, params, actorID)
	case proto.MethodUserAdd:
		return w.execUserCreate(tx, params, actorID)
	case proto.MethodUserRevoke:
		return w.execUserRevoke(tx, params, actorID)
	case proto.MethodUserRotateToken:
		return w.execUserRotateToken(tx, params, actorID)
	default:
		return nil, proto.NewError(-32601, "Method not found", nil)
	}
}

func rawTo[T any](raw json.RawMessage) (*T, *proto.RPCError) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON: "+err.Error())
	}
	return &v, nil
}

func reply(v any) (json.RawMessage, *proto.RPCError) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return data, nil
}

func (w *Writer) appendAudit(tx *sql.Tx, act *proto.Activity) *proto.RPCError {
	if _, err := AppendActivity(tx, w.hmacKey, act); err != nil {
		return proto.ErrInternal(err.Error())
	}
	return nil
}

func validateDueDate(due string) *proto.RPCError {
	if due == "" {
		return nil
	}
	parsed, err := time.Parse("2006-01-02", due)
	if err != nil || parsed.Format("2006-01-02") != due {
		return proto.ErrValidation("due_date", "must be YYYY-MM-DD")
	}
	return nil
}

func (w *Writer) attachIssueLabels(tx *sql.Tx, issue *proto.Issue) *proto.RPCError {
	if issue == nil {
		return nil
	}
	labels, err := w.store.GetIssueLabels(tx, issue.ID)
	if err != nil {
		return proto.ErrInternal(err.Error())
	}
	if labels == nil {
		labels = []*proto.Label{}
	}
	issue.Labels = labels
	return nil
}

// loadIssue resolves id or issue_key to a canonical issue record.
func (w *Writer) loadIssue(tx *sql.Tx, idOrKey string, allowDeleted bool) (*proto.Issue, *proto.RPCError) {
	issue, err := w.store.GetIssue(tx, idOrKey)
	if err != nil {
		return nil, proto.ErrNotFound("issue", idOrKey)
	}
	if !allowDeleted && issue.DeletedAt != nil {
		return nil, proto.ErrNotFound("issue", idOrKey)
	}
	return issue, nil
}

func (w *Writer) execProjectCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.ProjectCreateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.Name == "" {
		return nil, proto.ErrValidation("name", "required")
	}
	if len(p.Identifier) < 2 || len(p.Identifier) > 5 {
		return nil, proto.ErrValidation("identifier", "must be 2-5 characters")
	}
	acp := p.AutoCompleteParent
	if acp == "" {
		acp = "review"
	}
	arp := true
	if p.AutoReopenParent != nil {
		arp = *p.AutoReopenParent
	}
	now := NowMS()
	id := NewUUIDv7()
	project := &proto.Project{
		ID:                 id,
		Name:               p.Name,
		Identifier:         p.Identifier,
		Description:        p.Description,
		AutoCompleteParent: acp,
		AutoReopenParent:   arp,
		Version:            1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := w.store.CreateProject(tx, project); err != nil {
		return nil, toRPC(err)
	}
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "create_project",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	if projectSeedLabels(p.SeedLabels) {
		if rpcErr := w.seedDefaultLabels(tx, id, actorID); rpcErr != nil {
			return nil, rpcErr
		}
	}
	return reply(project)
}

func (w *Writer) execProjectUpdate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.ProjectUpdateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	updates := map[string]interface{}{}
	if p.Name != nil {
		updates["name"] = *p.Name
	}
	if p.Description != nil {
		updates["description"] = *p.Description
	}
	if p.AutoCompleteParent != nil {
		updates["auto_complete_parent"] = *p.AutoCompleteParent
	}
	if p.AutoReopenParent != nil {
		updates["auto_reopen_parent"] = btoi(*p.AutoReopenParent)
	}
	if _, err := w.store.UpdateProject(tx, p.ProjectID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	project, err := w.store.GetProject(tx, p.ProjectID)
	if err != nil {
		return nil, proto.ErrNotFound("project", p.ProjectID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "update_field",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(project)
}

func (w *Writer) execProjectDelete(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.ProjectDeleteParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := w.store.SoftDeleteProject(tx, p.ProjectID, actorID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "delete_project",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execProjectRestore(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.ProjectRestoreParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := w.store.RestoreProject(tx, p.ProjectID); err != nil {
		return nil, toRPC(err)
	}
	project, err := w.store.GetProject(tx, p.ProjectID)
	if err != nil {
		return nil, proto.ErrNotFound("project", p.ProjectID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "restore_project",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(project)
}

func (w *Writer) execIssueCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueCreateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.ProjectID == "" {
		return nil, proto.ErrValidation("project_id", "required")
	}
	project, err := w.store.GetProject(tx, p.ProjectID)
	if err != nil {
		return nil, proto.ErrNotFound("project", p.ProjectID)
	}
	if project.DeletedAt != nil {
		return nil, proto.ErrNotFound("project", p.ProjectID)
	}
	p.ProjectID = project.ID
	if p.Title == "" {
		return nil, proto.ErrValidation("title", "required")
	}
	if len(p.Title) > 512 {
		return nil, proto.ErrValidation("title", "max 512 characters")
	}
	if p.Priority == "" {
		p.Priority = proto.PriorityMedium
	}
	if p.State == "" {
		p.State = proto.StateBacklog
	}
	if p.ParentID != nil {
		parent, err := w.store.GetIssue(tx, *p.ParentID)
		if err != nil {
			return nil, proto.ErrNotFound("issue", *p.ParentID)
		}
		if parent.DeletedAt != nil {
			return nil, proto.ErrNotFound("issue", *p.ParentID)
		}
		if parent.ProjectID != p.ProjectID {
			return nil, proto.ErrValidation("parent_id", "parent must belong to the same project")
		}
		resolvedParentID := parent.ID
		p.ParentID = &resolvedParentID
		depth, err := w.rollup.CheckNestingDepth(tx, *p.ParentID)
		if err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
		if depth >= w.rollup.config.MaxNestingDepth {
			return nil, proto.ErrValidation("parent_id", "max nesting depth exceeded")
		}
		if p.IterationID == nil {
			p.IterationID = parent.IterationID
		}
	}
	if p.DueDate != nil {
		if rpcErr := validateDueDate(*p.DueDate); rpcErr != nil {
			return nil, rpcErr
		}
	}
	if p.IterationID != nil {
		it, err := w.store.GetIteration(tx, *p.IterationID)
		if err != nil {
			return nil, proto.ErrValidation("iteration_id", "not found")
		}
		if it.ProjectID != p.ProjectID {
			return nil, proto.ErrValidation("iteration_id", "must belong to the same project")
		}
	}

	now := NowMS()
	id := NewUUIDv7()
	seq, issueKey, err := w.store.AssignSequence(tx, p.ProjectID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	issue := &proto.Issue{
		ID:             id,
		ProjectID:      p.ProjectID,
		IterationID:    p.IterationID,
		ParentID:       p.ParentID,
		SequenceNumber: seq,
		IssueKey:       issueKey,
		Title:          p.Title,
		Description:    p.Description,
		State:          p.State,
		Priority:       p.Priority,
		AssigneeID:     p.AssigneeID,
		DueDate:        p.DueDate,
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := w.store.CreateIssue(tx, issue); err != nil {
		return nil, toRPC(err)
	}
	labelIDs, rpcErr := w.resolveLabelIDs(tx, p.ProjectID, p.Labels, p.LabelNames, actorID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	for _, labelID := range labelIDs {
		if err := w.store.AssignLabel(tx, id, labelID); err != nil {
			return nil, toRPC(err)
		}
	}
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &id,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "create",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	if rpcErr := w.attachIssueLabels(tx, issue); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueUpdate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueUpdateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	updates := map[string]interface{}{}
	if p.Title != nil {
		if len(*p.Title) > 512 {
			return nil, proto.ErrValidation("title", "max 512 characters")
		}
		updates["title"] = *p.Title
	}
	if p.Description != nil {
		if len(*p.Description) > 65536 {
			return nil, proto.ErrValidation("description", "max 64 KiB")
		}
		updates["description"] = *p.Description
	}
	if p.Priority != nil {
		updates["priority"] = *p.Priority
	}
	if p.AssigneeID != nil {
		if *p.AssigneeID == "" {
			// "" means unassign (BRT-128): store SQL NULL, not an empty string.
			updates["assignee_id"] = nil
		} else {
			id, rpcErr := w.resolveAssignee(tx, *p.AssigneeID)
			if rpcErr != nil {
				return nil, rpcErr
			}
			updates["assignee_id"] = id
		}
	}
	if p.DueDate != nil {
		if *p.DueDate == "" {
			updates["due_date"] = nil
		} else {
			if rpcErr := validateDueDate(*p.DueDate); rpcErr != nil {
				return nil, rpcErr
			}
			updates["due_date"] = *p.DueDate
		}
	}
	if p.IterationID != nil {
		if *p.IterationID == "" {
			updates["iteration_id"] = nil
		} else {
			it, err := w.store.GetIteration(tx, *p.IterationID)
			if err != nil {
				return nil, proto.ErrValidation("iteration_id", "not found")
			}
			if it.ProjectID != issue.ProjectID {
				return nil, proto.ErrValidation("iteration_id", "must belong to the same project")
			}
			updates["iteration_id"] = *p.IterationID
		}
	}
	if _, err := w.store.UpdateIssue(tx, issueID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	if p.Labels != nil || len(p.LabelNames) > 0 {
		ids := []string{}
		if p.Labels != nil {
			ids = p.Labels
		}
		labelIDs, rpcErr := w.resolveLabelIDs(tx, issue.ProjectID, ids, p.LabelNames, actorID)
		if rpcErr != nil {
			return nil, rpcErr
		}
		if err := w.store.ReplaceIssueLabels(tx, issueID, labelIDs); err != nil {
			return nil, toRPC(err)
		}
	}
	if rpcErr := w.attachIssueLabels(tx, issue); rpcErr != nil {
		return nil, rpcErr
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "update_field",
		FieldChanged: "fields",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueUpdateState(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueUpdateStateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}

	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	fromState := issue.State
	if rpcErr := ValidateStateTransition(fromState, p.State, true); rpcErr != nil {
		return nil, rpcErr
	}

	if NeedsBlockerCheck(fromState, p.State) {
		ids, keys, err := w.store.GetBlockingIssueIDs(tx, issueID)
		if err != nil {
			return nil, toRPC(err)
		}
		if len(ids) > 0 {
			return nil, proto.ErrBlockerPending(ids, keys)
		}
	}

	newVersion, err := w.store.UpdateIssueState(tx, issueID, p.State, p.ExpectedVersion)
	if err != nil {
		return nil, toRPC(err)
	}

	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "update_state",
		FieldChanged: "state",
		OldValue:     &fromState,
		NewValue:     &p.State,
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}

	if p.State == proto.StateDone {
		if err := w.rollup.UpwardRollup(tx, issueID, actorID, w.store, w.hmacKey); err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
	}

	if fromState == proto.StateDone && p.State != proto.StateDone {
		if err := w.rollup.DownwardReopen(tx, issueID, actorID, w.store, w.hmacKey); err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
	}

	if p.State == proto.StateInProgress && fromState != proto.StateInProgress {
		if err := w.rollup.DownwardStart(tx, issueID, actorID, w.store, w.hmacKey); err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
	}

	return reply(proto.IssueUpdateStateResult{
		ID:      issueID,
		State:   p.State,
		Version: newVersion,
	})
}

func (w *Writer) execIssueDelete(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueDeleteParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	children, err := w.store.GetIssueChildren(tx, issueID)
	if err != nil {
		return nil, toRPC(err)
	}
	for _, child := range children {
		if child.DeletedAt == nil {
			grandparent, _ := w.store.GetIssueParentID(tx, issueID)
			if grandparent != nil {
				if _, err := w.rollup.CheckNestingDepth(tx, *grandparent); err != nil {
					return nil, toRPC(err)
				}
			}
			if _, err := w.store.ReparentChildren(tx, issueID, grandparent); err != nil {
				return nil, toRPC(err)
			}
			break
		}
	}
	if err := w.store.SoftDeleteIssue(tx, issueID, actorID); err != nil {
		return nil, toRPC(err)
	}

	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &issueID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "delete_issue",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execIssueRestore(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueRestoreParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, true)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	if err := w.store.RestoreIssue(tx, issueID); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	if rpcErr := w.attachIssueLabels(tx, issue); rpcErr != nil {
		return nil, rpcErr
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &issueID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "restore_issue",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueReparent(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueReparentParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	var resolvedParentID *string
	if p.ParentID != nil {
		parent, rpcErr := w.loadIssue(tx, *p.ParentID, false)
		if rpcErr != nil {
			return nil, rpcErr
		}
		resolvedParentID = &parent.ID
		depth, err := w.rollup.CheckNestingDepth(tx, parent.ID)
		if err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
		if depth >= w.rollup.config.MaxNestingDepth {
			return nil, proto.ErrValidation("parent_id", "max nesting depth exceeded")
		}
	}
	if _, err := w.store.ReparentIssue(tx, issueID, resolvedParentID, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &issueID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "reparent",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

// resolveAssignee turns an actor UUID or handle into the ID of an enabled actor.
// Callers may lack agent.list/user.list, so errors only echo the caller's input
// and never reveal other actor details.
func (w *Writer) resolveAssignee(tx *sql.Tx, idOrHandle string) (string, *proto.RPCError) {
	if strings.TrimSpace(idOrHandle) == "" {
		return "", proto.ErrValidation("actor_id", "assignee cannot be empty")
	}
	unknown := proto.ErrValidation("actor_id", fmt.Sprintf("unknown assignee %q", idOrHandle))

	var actor *proto.Actor
	if isUUID(idOrHandle) {
		var err error
		actor, err = w.store.GetActor(tx, strings.ToLower(idOrHandle))
		if errors.Is(err, sql.ErrNoRows) {
			return "", unknown
		}
		if err != nil {
			return "", toRPC(err)
		}
	} else {
		matches, err := w.store.FindActorsByName(tx, idOrHandle)
		if err != nil {
			return "", toRPC(err)
		}
		switch len(matches) {
		case 0:
			return "", unknown
		case 1:
			actor = matches[0]
		default:
			return "", proto.ErrValidation("actor_id", fmt.Sprintf("ambiguous assignee %q, use the actor ID", idOrHandle))
		}
	}
	if !actor.Enabled {
		return "", proto.ErrValidation("actor_id", fmt.Sprintf("assignee %q is disabled or revoked", idOrHandle))
	}
	return actor.ID, nil
}

func (w *Writer) execIssueSetAssignee(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueSetAssigneeParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	var assigneeID *string
	if p.ActorID != nil {
		id, rpcErr := w.resolveAssignee(tx, *p.ActorID)
		if rpcErr != nil {
			return nil, rpcErr
		}
		assigneeID = &id
	}
	updates := map[string]interface{}{"assignee_id": assigneeID}
	if _, err := w.store.UpdateIssue(tx, issueID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "assign",
		FieldChanged: "assignee_id",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueSetPriority(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueSetPriorityParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	updates := map[string]interface{}{"priority": p.Priority}
	if _, err := w.store.UpdateIssue(tx, issueID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "set_priority",
		FieldChanged: "priority",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueSetDue(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueSetDueParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	var due any
	if p.DueDate != nil && *p.DueDate != "" {
		if rpcErr := validateDueDate(*p.DueDate); rpcErr != nil {
			return nil, rpcErr
		}
		due = *p.DueDate
	}
	updates := map[string]interface{}{"due_date": due}
	if _, err := w.store.UpdateIssue(tx, issueID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "set_due",
		FieldChanged: "due_date",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIssueChangeIteration(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IssueChangeIterationParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	if p.IterationID != nil {
		it, err := w.store.GetIteration(tx, *p.IterationID)
		if err != nil {
			return nil, proto.ErrValidation("iteration_id", "not found")
		}
		if it.ProjectID != issue.ProjectID {
			return nil, proto.ErrValidation("iteration_id", "must belong to the same project")
		}
	}
	updates := map[string]interface{}{"iteration_id": p.IterationID}
	if _, err := w.store.UpdateIssue(tx, issueID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	issue, err := w.store.GetIssue(tx, issueID)
	if err != nil {
		return nil, proto.ErrNotFound("issue", issueID)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "change_iteration",
		FieldChanged: "iteration_id",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(issue)
}

func (w *Writer) execIterationCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IterationCreateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.ProjectID == "" {
		return nil, proto.ErrValidation("project_id", "required")
	}
	if p.Name == "" {
		return nil, proto.ErrValidation("name", "required")
	}
	now := NowMS()
	id := NewUUIDv7()
	it := &proto.Iteration{
		ID:        id,
		ProjectID: p.ProjectID,
		Name:      p.Name,
		StartDate: p.StartDate,
		EndDate:   p.EndDate,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := w.store.CreateIteration(tx, it); err != nil {
		return nil, toRPC(err)
	}
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "create_iteration",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(it)
}

func (w *Writer) execIterationUpdate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IterationUpdateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	updates := map[string]interface{}{}
	if p.Name != nil {
		updates["name"] = *p.Name
	}
	if p.StartDate != nil {
		updates["start_date"] = *p.StartDate
	}
	if p.EndDate != nil {
		updates["end_date"] = *p.EndDate
	}
	if _, err := w.store.UpdateIteration(tx, p.IterationID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	it, err := w.store.GetIteration(tx, p.IterationID)
	if err != nil {
		return nil, proto.ErrNotFound("iteration", p.IterationID)
	}
	return reply(it)
}

func (w *Writer) execIterationDelete(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.IterationDeleteParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := w.store.UnlinkIterationIssues(tx, p.IterationID); err != nil {
		return nil, toRPC(err)
	}
	if err := w.store.DeleteIteration(tx, p.IterationID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "delete_iteration",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execLabelCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelCreateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.ProjectID == "" {
		return nil, proto.ErrValidation("project_id", "required")
	}
	if p.Name == "" {
		return nil, proto.ErrValidation("name", "required")
	}
	name, rpcErr := normalizeLabelName(p.Name)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if existing, err := w.getLabelByProjectAndName(tx, p.ProjectID, name); err == nil {
		return reply(existing)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, proto.ErrInternal(err.Error())
	}
	color := p.Color
	if color == "" {
		color = defaultLabelColor
	}
	now := NowMS()
	id := NewUUIDv7()
	label := &proto.Label{
		ID:        id,
		ProjectID: p.ProjectID,
		Name:      name,
		Color:     color,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := w.store.CreateLabel(tx, label); err != nil {
		if isUniqueConstraint(err) {
			if existing, getErr := w.getLabelByProjectAndName(tx, p.ProjectID, name); getErr == nil {
				return reply(existing)
			}
		}
		return nil, toRPC(err)
	}
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "create_label",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(label)
}

func (w *Writer) execLabelUpdate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelUpdateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	updates := map[string]interface{}{}
	if p.Name != nil {
		n, rpcErr := normalizeLabelName(*p.Name)
		if rpcErr != nil {
			return nil, rpcErr
		}
		updates["name"] = n
		updates["name_key"] = labelNameKey(n)
	}
	if p.Color != nil {
		updates["color"] = *p.Color
	}
	if _, err := w.store.UpdateLabel(tx, p.LabelID, updates, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	label, err := w.store.GetLabel(tx, p.LabelID)
	if err != nil {
		return nil, proto.ErrNotFound("label", p.LabelID)
	}
	return reply(label)
}

func (w *Writer) execLabelDelete(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelDeleteParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := w.store.DeleteLabel(tx, p.LabelID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "delete_label",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execLabelAssign(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelAssignParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	labelIDs, rpcErr := w.resolveLabelIDs(tx, issue.ProjectID, p.LabelIDs, p.LabelNames, actorID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	for _, lid := range labelIDs {
		if err := w.store.AssignLabel(tx, issueID, lid); err != nil {
			return nil, toRPC(err)
		}
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "add_label",
		FieldChanged: "labels",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execLabelUnassign(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelUnassignParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	removeIDs := append([]string{}, p.LabelIDs...)
	if len(p.LabelNames) > 0 {
		nameIDs, rpcErr := w.resolveLabelNamesToIDs(tx, issue.ProjectID, p.LabelNames)
		if rpcErr != nil {
			return nil, rpcErr
		}
		removeIDs = append(removeIDs, nameIDs...)
	}

	for _, lid := range removeIDs {
		if err := w.store.UnassignLabel(tx, issueID, lid); err != nil {
			return nil, toRPC(err)
		}
	}
	now := NowMS()
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "remove_label",
		FieldChanged: "labels",
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execLabelDedupe(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.LabelDedupeParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.ProjectID == "" {
		return nil, proto.ErrValidation("project_id", "required")
	}
	project, err := w.store.GetProject(tx, p.ProjectID)
	if err != nil {
		return nil, proto.ErrNotFound("project", p.ProjectID)
	}
	if p.DryRun {
		count, err := w.store.CountCaseDuplicateLabels(tx, project.ID)
		if err != nil {
			return nil, proto.ErrInternal(err.Error())
		}
		return reply(proto.LabelDedupeResult{Merged: count, DryRun: true})
	}
	merged, err := w.store.MergeCaseDuplicateLabels(tx, project.ID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	if merged > 0 {
		now := NowMS()
		act := &proto.Activity{
			ID:        NewUUIDv7(),
			IssueID:   nil,
			ActorID:   actorID,
			Scope:     "system",
			EventType: "dedupe_labels",
			CreatedAt: now,
		}
		if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
			return nil, rpcErr
		}
	}
	return reply(proto.LabelDedupeResult{Merged: merged, DryRun: false})
}

func (w *Writer) execDependencyAdd(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.DependencyAddParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blocking, rpcErr := w.loadIssue(tx, p.BlockingIssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blocked, rpcErr := w.loadIssue(tx, p.BlockedIssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blockingID := blocking.ID
	blockedID := blocked.ID
	if blockingID == blockedID {
		return nil, proto.ErrValidation("blocked_issue_id", "an issue cannot depend on itself")
	}
	exists, err := w.store.DependencyExists(tx, blockingID, blockedID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	if exists {
		return nil, proto.NewError(proto.CodeConflict, "dependency already exists", map[string]any{
			"blocking_issue_id": blockingID,
			"blocked_issue_id":  blockedID,
		})
	}

	wouldCycle, _, err := CheckCycle(tx, blockingID, blockedID, DefaultDepthCap)
	if err != nil {
		var rpcErr *proto.RPCError
		if errors.As(err, &rpcErr) {
			return nil, rpcErr
		}
		return nil, proto.ErrInternal(err.Error())
	}
	if wouldCycle {
		return nil, proto.ErrCycleDetected(blockingID, blockedID)
	}
	if err := w.store.AddDependency(tx, blockingID, blockedID); err != nil {
		if isUniqueConstraint(err) {
			return nil, proto.NewError(proto.CodeConflict, "dependency already exists", map[string]any{
				"blocking_issue_id": blockingID,
				"blocked_issue_id":  blockedID,
			})
		}
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &blockedID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "add_dependency",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]string{
		"blocking_issue_id": blockingID,
		"blocked_issue_id":  blockedID,
	})
}

func (w *Writer) execDependencyRemove(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.DependencyRemoveParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blocking, rpcErr := w.loadIssue(tx, p.BlockingIssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blocked, rpcErr := w.loadIssue(tx, p.BlockedIssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	blockingID := blocking.ID
	blockedID := blocked.ID

	exists, err := w.store.DependencyExists(tx, blockingID, blockedID)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	if !exists {
		return nil, proto.ErrNotFound("dependency", blockingID+"->"+blockedID)
	}
	if err := w.store.RemoveDependency(tx, blockingID, blockedID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   &blockedID,
		ActorID:   actorID,
		Scope:     "issue",
		EventType: "remove_dependency",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execCommentAdd(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.CommentAddParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.IssueID == "" {
		return nil, proto.ErrValidation("issue_id", "required")
	}
	issue, rpcErr := w.loadIssue(tx, p.IssueID, false)
	if rpcErr != nil {
		return nil, rpcErr
	}
	issueID := issue.ID

	if p.AuthorID == "" {
		return nil, proto.ErrValidation("author_id", "required")
	}
	if p.Body == "" {
		return nil, proto.ErrValidation("body", "required")
	}
	if len(p.Body) > 65536 {
		return nil, proto.ErrValidation("body", "max 64 KiB")
	}
	now := NowMS()
	id := NewUUIDv7()
	comment := &proto.IssueComment{
		ID:        id,
		IssueID:   issueID,
		AuthorID:  p.AuthorID,
		Body:      p.Body,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := w.store.CreateComment(tx, comment); err != nil {
		return nil, toRPC(err)
	}
	if actor, err := w.store.GetActor(tx, p.AuthorID); err == nil {
		comment.AuthorName = actor.Name
	}
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &issueID,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "add_comment",
		FieldChanged: id,
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(comment)
}

func (w *Writer) execCommentUpdate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.CommentUpdateParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := w.store.UpdateComment(tx, p.CommentID, p.Body, p.ExpectedVersion); err != nil {
		return nil, toRPC(err)
	}
	comment, err := w.store.GetComment(tx, p.CommentID)
	if err != nil {
		return nil, proto.ErrNotFound("comment", p.CommentID)
	}
	now := NowMS()
	ci := comment.IssueID
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &ci,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "update_comment",
		FieldChanged: p.CommentID,
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(comment)
}

func (w *Writer) execCommentDelete(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	p, rpcErr := rawTo[proto.CommentDeleteParams](params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	comment, err := w.store.GetComment(tx, p.CommentID)
	if err != nil {
		return nil, proto.ErrNotFound("comment", p.CommentID)
	}
	if err := w.store.DeleteComment(tx, p.CommentID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	ci := comment.IssueID
	act := &proto.Activity{
		ID:           NewUUIDv7(),
		IssueID:      &ci,
		ActorID:      actorID,
		Scope:        "issue",
		EventType:    "delete_comment",
		FieldChanged: p.CommentID,
		CreatedAt:    now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execAgentCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorCreate(tx, params, actorID, "agent_token_issued")
}

func (w *Writer) execUserCreate(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorCreate(tx, params, actorID, "human_token_issued")
}

type actorCreatePayload struct {
	Actor     *proto.Actor `json:"actor"`
	TokenHash string       `json:"token_hash"`
	EventType string       `json:"event_type,omitempty"`
}

func (w *Writer) execActorCreate(tx *sql.Tx, params json.RawMessage, actorID, defaultEvent string) (json.RawMessage, *proto.RPCError) {
	var p actorCreatePayload
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if p.Actor == nil {
		return nil, proto.ErrValidation("actor", "required")
	}
	if err := w.store.CreateActor(tx, p.Actor, p.TokenHash); err != nil {
		return nil, toRPC(err)
	}
	event := p.EventType
	if event == "" {
		event = defaultEvent
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: event,
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}

func (w *Writer) execAgentRotateToken(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorRotateToken(tx, params, actorID, proto.ActorKindAgent, "agent_token_rotated")
}

func (w *Writer) execUserRotateToken(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorRotateToken(tx, params, actorID, proto.ActorKindUser, "human_token_rotated")
}

type rotateTokenPayload struct {
	ID        string `json:"id"`
	TokenHash string `json:"token_hash"`
}

// execActorRotateToken replaces the token hash of an enabled actor of the given
// kind. Its result leaves Token empty: the writer only ever sees the hash.
func (w *Writer) execActorRotateToken(tx *sql.Tx, params json.RawMessage, actorID string, kind proto.ActorKind, eventType string) (json.RawMessage, *proto.RPCError) {
	var p rotateTokenPayload
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	actor, err := w.store.GetActor(tx, p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, proto.ErrNotFound(string(kind), p.ID)
	}
	if err != nil {
		return nil, toRPC(err)
	}
	if actor.Kind != kind {
		return nil, proto.ErrValidation("id", fmt.Sprintf("actor is not of kind %q", kind))
	}
	if !actor.Enabled {
		return nil, proto.ErrValidation("id", "actor is disabled or revoked")
	}
	if err := w.store.RotateActorToken(tx, actor.ID, p.TokenHash); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: eventType,
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(proto.RotateTokenResult{ID: actor.ID, Name: actor.Name, Kind: actor.Kind})
}

func (w *Writer) execAgentRevoke(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorRevoke(tx, params, actorID, "agent_revoked")
}

func (w *Writer) execUserRevoke(tx *sql.Tx, params json.RawMessage, actorID string) (json.RawMessage, *proto.RPCError) {
	return w.execActorRevoke(tx, params, actorID, "human_revoked")
}

func (w *Writer) execActorRevoke(tx *sql.Tx, params json.RawMessage, actorID, eventType string) (json.RawMessage, *proto.RPCError) {
	var p struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, proto.ErrValidation("params", "invalid JSON")
	}
	if err := w.store.RevokeActor(tx, p.ID); err != nil {
		return nil, toRPC(err)
	}
	now := NowMS()
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: eventType,
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return reply(map[string]bool{"success": true})
}
