package proto

type AgentAddParams struct {
	Name          string         `json:"name"`
	Capabilities  *CapabilitySet  `json:"capabilities,omitempty"`
}

type AgentRevokeParams struct {
	ID string `json:"id"`
}

type AgentListParams struct {
	PageRequest
}

type AgentUpdateParams struct {
	ID           string          `json:"id"`
	Name         *string         `json:"name,omitempty"`
	Capabilities *CapabilitySet  `json:"capabilities,omitempty"`
}

type AgentResult struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Kind    ActorKind   `json:"kind"`
	Enabled bool        `json:"enabled"`
}

type AgentAddResult struct {
	AgentResult
	Token string `json:"token"`
}
