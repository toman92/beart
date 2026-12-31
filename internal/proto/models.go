package proto

type Issue struct {
	ID             string   `json:"id"`
	ProjectID      string   `json:"project_id"`
	IterationID    *string  `json:"iteration_id,omitempty"`
	ParentID       *string  `json:"parent_id,omitempty"`
	SequenceNumber int      `json:"sequence_number"`
	IssueKey       string   `json:"issue_key"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	State          string   `json:"state"`
	Priority       string   `json:"priority"`
	AssigneeID     *string  `json:"assignee_id,omitempty"`
	AssigneeName   string   `json:"assignee_name,omitempty"` // read-only; set by issue get/list reads
	DueDate        *string  `json:"due_date,omitempty"`
	Labels         []*Label `json:"labels"` // read-only; set by issue get/list/update/restore
	Version        int      `json:"version"`
	DeletedAt      *string  `json:"deleted_at,omitempty"`
	DeletedBy      *string  `json:"deleted_by,omitempty"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type Project struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	Identifier         string  `json:"identifier"`
	Description        string  `json:"description"`
	AutoCompleteParent string  `json:"auto_complete_parent"`
	AutoReopenParent   bool    `json:"auto_reopen_parent"`
	Version            int     `json:"version"`
	DeletedAt          *string `json:"deleted_at,omitempty"`
	DeletedBy          *string `json:"deleted_by,omitempty"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

type Iteration struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Version   int    `json:"version"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type Label struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Version   int    `json:"version"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type IssueComment struct {
	ID         string `json:"id"`
	IssueID    string `json:"issue_id"`
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name,omitempty"`
	Body       string `json:"body"`
	Version    int    `json:"version"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type Activity struct {
	ID           string  `json:"id"`
	IssueID      *string `json:"issue_id,omitempty"`
	ActorID      string  `json:"actor_id"`
	Scope        string  `json:"scope"`
	EventType    string  `json:"event_type"`
	FieldChanged string  `json:"field_changed,omitempty"`
	OldValue     *string `json:"old_value,omitempty"`
	NewValue     *string `json:"new_value,omitempty"`
	CreatedAt    string  `json:"created_at"`
	PrevHash     *string `json:"prev_hash,omitempty"`
	CurrentHash  string  `json:"current_hash"`
}

type IssueDependency struct {
	BlockingIssueID string `json:"blocking_issue_id"`
	BlockedIssueID  string `json:"blocked_issue_id"`
	CreatedAt       string `json:"created_at"`
}

type IssueLabel struct {
	IssueID string `json:"issue_id"`
	LabelID string `json:"label_id"`
}
