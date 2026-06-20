package client

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tomanator/beart/internal/proto"
)

type SessionState int

const (
	SessionNew    SessionState = iota
	SessionReady
	SessionClosed
)

type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type HelloParams struct {
	ProtocolVersion int        `json:"protocol_version"`
	Client          ClientInfo `json:"client"`
	Token           string     `json:"token"`
}

type SessionReadyResult struct {
	ProtocolVersion int         `json:"protocol_version"`
	Server          ClientInfo  `json:"server"`
	Actor           proto.Actor `json:"actor"`
}

type Session struct {
	state           SessionState
	protocolVersion int
	actor           proto.Actor
}

func (s *Session) ProtocolVersion() int {
	return s.protocolVersion
}

func (s *Session) Actor() proto.Actor {
	return s.actor
}

type AuthError struct {
	Code    int
	Message string
	Err     *proto.RPCError
}

func (e *AuthError) Error() string {
	return fmt.Sprintf("auth error %d: %s", e.Code, e.Message)
}

func handshake(ctx context.Context, c *conn, token string, protocolVersion int) (*Session, error) {
	params := HelloParams{
		ProtocolVersion: protocolVersion,
		Client: ClientInfo{
			Name:    "beart-client",
			Version: "0.1.0",
		},
		Token: token,
	}
	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal hello params: %w", err)
	}

	id := json.RawMessage(`1`)
	req := proto.Request{
		JSONRPC: "2.0",
		Method:  proto.MethodSessionHello,
		Params:  paramsRaw,
		ID:      id,
	}
	reqRaw, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal hello request: %w", err)
	}

	if err := c.WriteFrame(reqRaw); err != nil {
		return nil, fmt.Errorf("write hello frame: %w", err)
	}

	type helloResponse struct {
		proto.Response
	}

	respRaw, err := c.ReadFrameContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read hello response: %w", err)
	}

	var resp proto.Response
	if err := json.Unmarshal(respRaw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal hello response: %w", err)
	}

	if resp.Error != nil {
		return nil, &AuthError{
			Code:    resp.Error.Code,
			Message: resp.Error.Message,
			Err:     resp.Error,
		}
	}

	var result SessionReadyResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("unmarshal session.ready result: %w", err)
	}

	return &Session{
		state:           SessionReady,
		protocolVersion: result.ProtocolVersion,
		actor:           result.Actor,
	}, nil
}
