package client

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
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

	dead    atomic.Bool
	deadMu  sync.Mutex
	deadErr error
}

func NewClient(socketPath string, token string) (*Client, error) {
	return NewClientDial(DefaultUnixDialConfig(socketPath), token)
}

// NewClientDial connects using DialConfig (unix personal mode or TLS connected mode).
func NewClientDial(cfg DialConfig, token string) (*Client, error) {
	return NewClientDialContext(context.Background(), cfg, token)
}

// NewClientDialProtocol is NewClientDial with an explicit session.hello protocol_version.
func NewClientDialProtocol(cfg DialConfig, token string, protocolVersion int) (*Client, error) {
	return newClientDial(context.Background(), cfg, token, protocolVersion)
}

// NewClientDialContext connects using ctx for dial and handshake cancellation.
func NewClientDialContext(ctx context.Context, cfg DialConfig, token string) (*Client, error) {
	return newClientDial(ctx, cfg, token, defaultProtocolVersion)
}

func newClientDial(ctx context.Context, cfg DialConfig, token string, protocolVersion int) (*Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	handshakeCtx, cancel := context.WithTimeout(ctx, defaultRequestTimeout)
	defer cancel()

	c, err := dialWithConfig(handshakeCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	sess, err := handshake(handshakeCtx, c, token, protocolVersion)
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("handshake: %w", err)
	}

	cl := newCaller()
	sub := newSubscriber(c, cl)
	client := &Client{
		conn:    c,
		session: sess,
		caller:  cl,
		sub:     sub,
	}
	sub.onDead = client.markDead
	sub.start()

	return client, nil
}

func (cl *Client) markDead(err error) {
	if err == nil {
		err = ErrClientDead
	}
	cl.deadMu.Lock()
	if cl.deadErr == nil {
		cl.deadErr = err
	}
	cl.deadMu.Unlock()
	cl.dead.Store(true)
}

// Dead reports whether the daemon connection is no longer usable.
func (cl *Client) Dead() bool {
	return cl.dead.Load()
}

func (cl *Client) deadError() error {
	cl.deadMu.Lock()
	defer cl.deadMu.Unlock()
	if cl.deadErr != nil {
		return cl.deadErr
	}
	return ErrClientDead
}

func (cl *Client) Call(ctx context.Context, method string, params any, result any) error {
	if cl.Dead() {
		return cl.deadError()
	}
	resp, err := cl.caller.call(ctx, cl.conn, method, params)
	if err != nil {
		if IsConnectionError(err) {
			cl.markDead(err)
			_ = cl.conn.Close()
		}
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
	if cl.Dead() {
		return proto.Response{}, cl.deadError()
	}
	resp, err := cl.caller.callRaw(ctx, cl.conn, req)
	if err != nil && IsConnectionError(err) {
		cl.markDead(err)
		_ = cl.conn.Close()
	}
	return resp, err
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
	cl.markDead(ErrClientDead)
	cl.caller.failAll(ErrClientDead)
	return cl.conn.Close()
}
