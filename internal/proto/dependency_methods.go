package proto

type DependencyAddParams struct {
	BlockingIssueID string `json:"blocking_issue_id"`
	BlockedIssueID  string `json:"blocked_issue_id"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type DependencyRemoveParams struct {
	BlockingIssueID string `json:"blocking_issue_id"`
	BlockedIssueID  string `json:"blocked_issue_id"`
	IdempotencyKey  string `json:"idempotency_key,omitempty"`
}

type DependencyListParams struct {
	IssueID string `json:"issue_id"`
}

type DependencyListResult struct {
	Blocking  []*Issue `json:"blocking,omitempty"`
	BlockedBy []*Issue `json:"blocked_by,omitempty"`
}
