package ipc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/toman92/beart/internal/proto"
)

type TokenValidator func(ctx context.Context, tokenHash string) (proto.Actor, error)

const (
	ServerName    = "beartd"
	ServerVersion = "0.2.1"
)

func (c *connection) serverInfoName() string {
	if c.server.Name != "" {
		return c.server.Name
	}
	return ServerName
}

func (c *connection) serverInfoVersion() string {
	if c.server.Version != "" {
		return c.server.Version
	}
	return ServerVersion
}

func (c *connection) handleHello(req proto.Request) {
	var params proto.SessionHelloParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		c.sendErrorAndClose(req.ID, proto.NewError(proto.CodeInvalidParams, "invalid session.hello params", nil))
		return
	}

	if params.ProtocolVersion < proto.ProtocolVersionMin || params.ProtocolVersion > proto.ProtocolVersionMax {
		c.sendErrorAndClose(req.ID, proto.ErrProtocolVersion(proto.ProtocolVersionMin, proto.ProtocolVersionMax))
		return
	}

	hash := sha256.Sum256([]byte(params.Token))
	tokenHash := hex.EncodeToString(hash[:])

	actor, err := c.server.tokenValidator(context.Background(), tokenHash)
	if err != nil {
		c.sendErrorAndClose(req.ID, proto.ErrCapabilityDenied(req.Method, ""))
		return
	}

	c.setActor(actor, params.ProtocolVersion, tokenHash)

	result := proto.SessionReadyResult{
		ProtocolVersion: params.ProtocolVersion,
		Server:          proto.ServerInfo{Name: c.serverInfoName(), Version: c.serverInfoVersion()},
		Actor:           actor,
	}
	resp, err := proto.NewSuccessResponse(req.ID, result)
	if err != nil {
		c.sendErrorAndClose(req.ID, proto.ErrInternal(nil))
		return
	}
	c.sendResponse(resp)
}
