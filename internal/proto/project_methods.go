package proto

type ProjectCreateParams struct {
	Name               string `json:"name"`
	Identifier         string `json:"identifier"`
	Description        string `json:"description,omitempty"`
	AutoCompleteParent string `json:"auto_complete_parent,omitempty"`
	AutoReopenParent   *bool  `json:"auto_reopen_parent,omitempty"`
	SeedLabels         *bool  `json:"seed_labels,omitempty"`
	IdempotencyKey     string `json:"idempotency_key,omitempty"`
}

type ProjectUpdateParams struct {
	ProjectID          string  `json:"project_id"`
	Name               *string `json:"name,omitempty"`
	Description        *string `json:"description,omitempty"`
	AutoCompleteParent *string `json:"auto_complete_parent,omitempty"`
	AutoReopenParent   *bool   `json:"auto_reopen_parent,omitempty"`
	ExpectedVersion    int     `json:"expected_version,omitempty"`
	IdempotencyKey     string  `json:"idempotency_key,omitempty"`
}

type ProjectDeleteParams struct {
	ProjectID      string `json:"project_id"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type ProjectListParams struct {
	PageRequest
}

type ProjectGetParams struct {
	ProjectID string `json:"project_id"`
}

type ProjectRestoreParams struct {
	ProjectID string `json:"project_id"`
}
