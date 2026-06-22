package proto

type LabelCreateParams struct {
	ProjectID      string `json:"project_id"`
	Name           string `json:"name"`
	Color          string `json:"color,omitempty"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type LabelUpdateParams struct {
	LabelID          string  `json:"label_id"`
	Name             *string `json:"name,omitempty"`
	Color            *string `json:"color,omitempty"`
	ExpectedVersion  int     `json:"expected_version,omitempty"`
	IdempotencyKey   string  `json:"idempotency_key,omitempty"`
}

type LabelAssignParams struct {
	IssueID    string   `json:"issue_id"`
	LabelIDs   []string `json:"label_ids"`
	LabelNames []string `json:"label_names,omitempty"`
}

type LabelUnassignParams struct {
	IssueID    string   `json:"issue_id"`
	LabelIDs   []string `json:"label_ids"`
	LabelNames []string `json:"label_names,omitempty"`
}

type LabelListParams struct {
	ProjectID string `json:"project_id,omitempty"`
	PageRequest
}

type LabelGetParams struct {
	LabelID string `json:"label_id"`
}

type LabelDeleteParams struct {
	LabelID        string `json:"label_id"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type LabelDedupeParams struct {
	ProjectID string `json:"project_id"`
	DryRun    bool   `json:"dry_run,omitempty"`
}

type LabelDedupeResult struct {
	Merged int  `json:"merged"`
	DryRun bool `json:"dry_run"`
}
