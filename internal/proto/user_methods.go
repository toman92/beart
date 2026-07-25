package proto

// UserAddParams mints a human actor (server multi-human / BRT-105).
// Same token shape as agents (bt_…); default capabilities are AllCapabilities.
type UserAddParams struct {
	Name         string          `json:"name"`
	Capabilities *CapabilitySet  `json:"capabilities,omitempty"`
}

type UserRevokeParams struct {
	ID string `json:"id"`
}

type UserListParams struct {
	PageRequest
}

type UserResult struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Kind    ActorKind `json:"kind"`
	Enabled bool      `json:"enabled"`
}

type UserAddResult struct {
	UserResult
	Token string `json:"token"`
}
