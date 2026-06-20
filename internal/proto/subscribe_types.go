package proto

type SubscribeFilter struct {
	ProjectID  string   `json:"project_id,omitempty"`
	EventTypes []string `json:"event_types,omitempty"`
}

type SubscribeParams struct {
	Filter SubscribeFilter `json:"filter"`
}

type SubscriptionResult struct {
	SubscriptionID string `json:"subscription_id"`
}

type LagNotification struct {
	DroppedCount int `json:"dropped_count"`
}

type IssueEventParams struct {
	IssueID   string   `json:"issue_id"`
	IssueKey  string   `json:"issue_key"`
	Changed   []string `json:"changed,omitempty"`
	ActorID   string   `json:"actor_id"`
	ActorName string   `json:"actor_name"`
	Version   int      `json:"version"`
	At        string   `json:"at"`
}

type DependencyEventParams struct {
	IssueID     string `json:"issue_id"`
	IssueKey    string `json:"issue_key"`
	BlockingID  string `json:"blocking_id"`
	BlockingKey string `json:"blocking_key"`
	BlockedID   string `json:"blocked_id"`
	BlockedKey  string `json:"blocked_key"`
	ActorID     string `json:"actor_id"`
	ActorName   string `json:"actor_name"`
	At          string `json:"at"`
}

type CommentEventParams struct {
	CommentID string `json:"comment_id"`
	IssueID   string `json:"issue_id"`
	IssueKey  string `json:"issue_key"`
	ActorID   string `json:"actor_id"`
	ActorName string `json:"actor_name"`
	At        string `json:"at"`
}

type SystemEventParams struct {
	EventType string `json:"event_type"`
	ActorID   string `json:"actor_id"`
	ActorName string `json:"actor_name"`
	At        string `json:"at"`
}
