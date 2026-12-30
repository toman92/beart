package proto

type PageRequest struct {
	Limit  int    `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Sort   string `json:"sort,omitempty"`
	Order  string `json:"order,omitempty"`
	Filter Filter `json:"filter,omitempty"`
}

type Filter struct {
	ProjectID   string `json:"project_id,omitempty"`
	State       string `json:"state,omitempty"`
	AssigneeID  string `json:"assignee_id,omitempty"`
	Unassigned  bool   `json:"unassigned,omitempty"`
	LabelID     string `json:"label_id,omitempty"`
	LabelKey    string `json:"label_key,omitempty"` // lower(trim(name)); cross-project when project_id unset
	Priority    string `json:"priority,omitempty"`
	IterationID string `json:"iteration_id,omitempty"`
	ParentID    string `json:"parent_id,omitempty"`
	DueBefore   string `json:"due_before,omitempty"`
	DueAfter    string `json:"due_after,omitempty"`
	HasParent   *bool  `json:"has_parent,omitempty"`
	HasChildren *bool  `json:"has_children,omitempty"`
	BlockedBy   *bool  `json:"blocked_by,omitempty"`
	Blocking    *bool  `json:"blocking,omitempty"`
	Deleted     bool   `json:"deleted,omitempty"`
}

type PageResponse[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
}
