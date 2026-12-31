package proto

type IssueCreateParams struct {
	ProjectID      string   `json:"project_id"`
	Title          string   `json:"title"`
	Description    string   `json:"description,omitempty"`
	State          string   `json:"state,omitempty"`
	Priority       string   `json:"priority,omitempty"`
	ParentID       *string  `json:"parent_id,omitempty"`
	IterationID    *string  `json:"iteration_id,omitempty"`
	AssigneeID     *string  `json:"assignee_id,omitempty"`
	DueDate        *string  `json:"due_date,omitempty"`
	Labels         []string `json:"labels,omitempty"`
	LabelNames     []string `json:"label_names,omitempty"`
	IdempotencyKey string   `json:"idempotency_key,omitempty"`
}

type IssueUpdateParams struct {
	IssueID     string  `json:"issue_id"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	AssigneeID  *string `json:"assignee_id,omitempty"`
	DueDate     *string `json:"due_date,omitempty"`
	IterationID *string `json:"iteration_id,omitempty"`
	// Labels replaces the issue's label set when non-nil. An empty slice clears
	// every label. omitempty is omitted so a clear is not dropped on the wire.
	Labels          []string `json:"labels"`
	LabelNames      []string `json:"label_names,omitempty"`
	ExpectedVersion int      `json:"expected_version,omitempty"`
	IdempotencyKey  string   `json:"idempotency_key,omitempty"`
}

type IssueUpdateStateParams struct {
	IssueID         string `json:"issue_id"`
	State           string `json:"state"`
	ExpectedVersion int    `json:"expected_version,omitempty"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type IssueGetParams struct {
	IssueID string `json:"issue_id"`
}

type IssueGetTreeParams struct {
	IssueID string `json:"issue_id"`
	Depth   int    `json:"depth,omitempty"`
}

type IssueListParams struct {
	PageRequest
}

type IssueDeleteParams struct {
	IssueID        string `json:"issue_id"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type IssueReparentParams struct {
	IssueID         string  `json:"issue_id"`
	ParentID        *string `json:"parent_id,omitempty"`
	ExpectedVersion int     `json:"expected_version,omitempty"`
	IdempotencyKey  string  `json:"idempotency_key,omitempty"`
}

// IssueSetAssigneeParams assigns an issue. ActorID is an actor UUID or a handle
// (the actor's name, case-insensitive); nil clears the assignee.
type IssueSetAssigneeParams struct {
	IssueID         string  `json:"issue_id"`
	ActorID         *string `json:"actor_id,omitempty"`
	ExpectedVersion int     `json:"expected_version,omitempty"`
	IdempotencyKey  string  `json:"idempotency_key,omitempty"`
}

type IssueSetPriorityParams struct {
	IssueID         string `json:"issue_id"`
	Priority        string `json:"priority"`
	ExpectedVersion int    `json:"expected_version,omitempty"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type IssueSetDueParams struct {
	IssueID         string  `json:"issue_id"`
	DueDate         *string `json:"due_date,omitempty"`
	ExpectedVersion int     `json:"expected_version,omitempty"`
	IdempotencyKey  string  `json:"idempotency_key,omitempty"`
}

type IssueChangeIterationParams struct {
	IssueID         string  `json:"issue_id"`
	IterationID     *string `json:"iteration_id,omitempty"`
	ExpectedVersion int     `json:"expected_version,omitempty"`
	IdempotencyKey  string  `json:"idempotency_key,omitempty"`
}

type IssueRestoreParams struct {
	IssueID string `json:"issue_id"`
}

type IssueRefs struct {
	Parent     *Issue   `json:"parent,omitempty"`
	Children   []*Issue `json:"children,omitempty"`
	ChildCount int      `json:"child_count"`
	Blocking   []*Issue `json:"blocking,omitempty"`
	BlockedBy  []*Issue `json:"blocked_by,omitempty"`
	Labels     []*Label `json:"labels,omitempty"`
}

type IssueGetResult struct {
	Issue *Issue    `json:"issue"`
	Refs  IssueRefs `json:"refs"`
}

type IssueTreeResult struct {
	Issue    *Issue             `json:"issue"`
	Children []*IssueTreeResult `json:"children,omitempty"`
}

type IssueUpdateStateResult struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Version int    `json:"version"`
}
