package proto

const (
	MethodSessionHello = "session.hello"
	MethodSessionBye   = "session.bye"
	MethodSessionPing  = "session.ping"
	MethodDaemonStatus = "daemon.status"
	MethodDaemonBackup = "daemon.backup"
	MethodSubscribe    = "subscribe"
	MethodUnsubscribe  = "unsubscribe"

	MethodProjectCreate  = "project.create"
	MethodProjectGet     = "project.get"
	MethodProjectList    = "project.list"
	MethodProjectUpdate  = "project.update"
	MethodProjectDelete  = "project.delete"
	MethodProjectRestore = "project.restore"

	MethodIterationCreate = "iteration.create"
	MethodIterationGet    = "iteration.get"
	MethodIterationList   = "iteration.list"
	MethodIterationUpdate = "iteration.update"
	MethodIterationDelete = "iteration.delete"

	MethodLabelCreate   = "label.create"
	MethodLabelGet      = "label.get"
	MethodLabelList     = "label.list"
	MethodLabelUpdate   = "label.update"
	MethodLabelDelete   = "label.delete"
	MethodLabelAssign   = "label.assign"
	MethodLabelUnassign = "label.unassign"
	MethodLabelDedupe   = "label.dedupe"

	MethodIssueCreate          = "issue.create"
	MethodIssueGet             = "issue.get"
	MethodIssueGetTree         = "issue.get_tree"
	MethodIssueList            = "issue.list"
	MethodIssueUpdate          = "issue.update"
	MethodIssueUpdateState     = "issue.update_state"
	MethodIssueDelete          = "issue.delete"
	MethodIssueRestore         = "issue.restore"
	MethodIssueReparent        = "issue.reparent"
	MethodIssueSetAssignee     = "issue.set_assignee"
	MethodIssueSetPriority     = "issue.set_priority"
	MethodIssueSetDue          = "issue.set_due"
	MethodIssueChangeIteration = "issue.change_iteration"

	MethodDependencyAdd    = "dependency.add"
	MethodDependencyRemove = "dependency.remove"
	MethodDependencyList   = "dependency.list"

	MethodCommentAdd    = "comment.add"
	MethodCommentUpdate = "comment.update"
	MethodCommentDelete = "comment.delete"
	MethodCommentList   = "comment.list"
	MethodCommentGet    = "comment.get"

	MethodSearchIssues        = "search.issues"
	MethodAuditVerify         = "audit.verify"
	MethodAuditListActivities = "audit.list_activities"

	MethodAgentAdd         = "agent.add"
	MethodAgentList        = "agent.list"
	MethodAgentRevoke      = "agent.revoke"
	MethodAgentUpdate      = "agent.update"
	MethodAgentRotateToken = "agent.rotate_token"

	MethodUserAdd         = "user.add"
	MethodUserList        = "user.list"
	MethodUserRevoke      = "user.revoke"
	MethodUserRotateToken = "user.rotate_token" // #nosec G101 -- RPC method name, not a credential
)

const (
	StateBacklog    = "backlog"
	StateTodo       = "todo"
	StateInProgress = "in_progress"
	StateReview     = "review"
	StateDone       = "done"
)

const (
	PriorityUrgent = "urgent"
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
	PriorityNone   = "none"
)

const (
	AutoCompleteReview = "review"
	AutoCompleteDone   = "done"
	AutoCompleteOff    = "off"
)
