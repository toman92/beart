package proto

type ActorKind string

const (
	ActorKindUser  ActorKind = "user"
	ActorKindAgent ActorKind = "agent"
)

type Actor struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Kind         ActorKind      `json:"kind"`
	Capabilities CapabilitySet  `json:"capabilities"`
	Enabled      bool           `json:"enabled"`
}
