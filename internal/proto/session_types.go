package proto

type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type SessionHelloParams struct {
	ProtocolVersion int        `json:"protocol_version"`
	Client          ClientInfo `json:"client"`
	Token           string     `json:"token"`
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type SessionReadyResult struct {
	ProtocolVersion int        `json:"protocol_version"`
	Server          ServerInfo `json:"server"`
	Actor           Actor      `json:"actor"`
}
