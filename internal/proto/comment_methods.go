package proto

type CommentAddParams struct {
	IssueID        string `json:"issue_id"`
	AuthorID       string `json:"author_id"`
	Body           string `json:"body"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type CommentUpdateParams struct {
	CommentID        string `json:"comment_id"`
	Body             string `json:"body"`
	ExpectedVersion  int    `json:"expected_version,omitempty"`
	IdempotencyKey   string `json:"idempotency_key,omitempty"`
}

type CommentDeleteParams struct {
	CommentID      string `json:"comment_id"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type CommentListParams struct {
	IssueID string `json:"issue_id"`
	PageRequest
}

type CommentGetParams struct {
	CommentID string `json:"comment_id"`
}
