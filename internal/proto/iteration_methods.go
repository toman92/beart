package proto

type IterationCreateParams struct {
	ProjectID      string `json:"project_id"`
	Name           string `json:"name"`
	StartDate      string `json:"start_date"`
	EndDate        string `json:"end_date"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type IterationUpdateParams struct {
	IterationID      string  `json:"iteration_id"`
	Name             *string `json:"name,omitempty"`
	StartDate        *string `json:"start_date,omitempty"`
	EndDate          *string `json:"end_date,omitempty"`
	ExpectedVersion  int     `json:"expected_version,omitempty"`
	IdempotencyKey   string  `json:"idempotency_key,omitempty"`
}

type IterationListParams struct {
	ProjectID string `json:"project_id,omitempty"`
	PageRequest
}

type IterationGetParams struct {
	IterationID string `json:"iteration_id"`
}

type IterationDeleteParams struct {
	IterationID    string `json:"iteration_id"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}
