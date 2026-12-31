package proto

import "strings"

// Issue list sort fields shared by the TUI, MCP list_issues, and CLI.
const (
	IssueSortStateImportance = "state_importance"
	IssueSortUpdatedAt       = "updated_at"
	IssueSortCreatedAt       = "created_at"
	IssueSortPriority        = "priority"
	IssueSortDueDate         = "due_date"
	IssueSortSequenceNumber  = "sequence_number"
)

// IssueListSortFields is the closed set of issue.list sort values.
var IssueListSortFields = []string{
	IssueSortStateImportance,
	IssueSortUpdatedAt,
	IssueSortCreatedAt,
	IssueSortPriority,
	IssueSortDueDate,
	IssueSortSequenceNumber,
}

func ValidIssueListSort(sort string) bool {
	switch sort {
	case IssueSortStateImportance, IssueSortUpdatedAt, IssueSortCreatedAt,
		IssueSortPriority, IssueSortDueDate, IssueSortSequenceNumber:
		return true
	default:
		return false
	}
}

func ValidIssueListOrder(order string) bool {
	switch strings.ToLower(order) {
	case "asc", "desc":
		return true
	default:
		return false
	}
}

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
