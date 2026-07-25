package client

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/toman92/beart/internal/proto"
)

var (
	defaultDialTimeout     = 5 * time.Second
	defaultRequestTimeout  = 30 * time.Second
	defaultProtocolVersion = 1
)

type Client struct {
	conn    *conn
	session *Session
	caller  *caller
	sub     *subscriber
}

func NewClient(socketPath string, token string) (*Client, error) {
	return NewClientDial(DefaultUnixDialConfig(socketPath), token)
}

// NewClientDial connects using DialConfig (unix personal mode or TLS connected mode).
func NewClientDial(cfg DialConfig, token string) (*Client, error) {
	return newClientDial(cfg, token, defaultProtocolVersion)
}

// NewClientDialProtocol is NewClientDial with an explicit session.hello protocol_version.
func NewClientDialProtocol(cfg DialConfig, token string, protocolVersion int) (*Client, error) {
	return newClientDial(cfg, token, protocolVersion)
}

func newClient(socketPath string, token string, protocolVersion int) (*Client, error) {
	return newClientDial(DefaultUnixDialConfig(socketPath), token, protocolVersion)
}

func newClientDial(cfg DialConfig, token string, protocolVersion int) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultRequestTimeout)
	defer cancel()

	c, err := dialWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	sess, err := handshake(ctx, c, token, protocolVersion)
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("handshake: %w", err)
	}

	cl := newCaller()
	sub := newSubscriber(c, cl)
	sub.start()

	return &Client{
		conn:    c,
		session: sess,
		caller:  cl,
		sub:     sub,
	}, nil
}

func (cl *Client) Call(ctx context.Context, method string, params any, result any) error {
	resp, err := cl.caller.call(ctx, cl.conn, method, params)
	if err != nil {
		return err
	}
	if resp.Error != nil {
		return AsError(resp.Error)
	}
	if result != nil {
		if err := json.Unmarshal(resp.Result, result); err != nil {
			return fmt.Errorf("unmarshal result: %w", err)
		}
	}
	return nil
}

func (cl *Client) CallRaw(ctx context.Context, req proto.Request) (proto.Response, error) {
	return cl.caller.callRaw(ctx, cl.conn, req)
}

func (cl *Client) Subscribe(ctx context.Context, filter SubscribeFilter, handler NotificationHandler) (*Subscription, error) {
	return cl.sub.subscribe(ctx, filter, handler)
}

func (cl *Client) Actor() proto.Actor {
	return cl.session.Actor()
}

func (cl *Client) ProtocolVersion() int {
	return cl.session.ProtocolVersion()
}

func (cl *Client) Close() error {
	cl.sub.close()
	return cl.conn.Close()
}
