package proto

type ActorKind string

const (
	ActorKindUser  ActorKind = "user"
	ActorKindAgent ActorKind = "agent"
)

type Actor struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Kind         ActorKind     `json:"kind"`
	Capabilities CapabilitySet `json:"capabilities"`
	Enabled      bool          `json:"enabled"`
}

// RotateTokenParams is shared by user.rotate_token and agent.rotate_token.
type RotateTokenParams struct {
	ID string `json:"id"`
}

// RotateTokenResult carries the new token, which cannot be retrieved again.
type RotateTokenResult struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Kind  ActorKind `json:"kind"`
	Token string    `json:"token"`
}
