package client

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/toman92/beart/internal/proto"
)

type pendingCall struct {
	ch chan callResult
}

type callResult struct {
	resp proto.Response
	err  error
}

type caller struct {
	mu      sync.Mutex
	pending map[string]*pendingCall
	nextID  atomic.Int64
	closed  atomic.Bool
}

func newCaller() *caller {
	return &caller{
		pending: make(map[string]*pendingCall),
	}
}

func (cl *caller) nextRequestID() json.RawMessage {
	id := cl.nextID.Add(1)
	raw, _ := json.Marshal(id)
	return raw
}

func (cl *caller) registerPending(id string) *pendingCall {
	pc := &pendingCall{ch: make(chan callResult, 1)}
	cl.mu.Lock()
	cl.pending[id] = pc
	cl.mu.Unlock()
	return pc
}

func (cl *caller) removePending(id string) {
	cl.mu.Lock()
	delete(cl.pending, id)
	cl.mu.Unlock()
}

func (cl *caller) dispatchResponse(resp proto.Response) {
	id := string(resp.ID)
	cl.mu.Lock()
	pc, ok := cl.pending[id]
	delete(cl.pending, id)
	cl.mu.Unlock()
	if ok {
		pc.ch <- callResult{resp: resp}
	}
}

func (cl *caller) failAll(err error) {
	cl.closed.Store(true)
	cl.mu.Lock()
	pending := cl.pending
	cl.pending = make(map[string]*pendingCall)
	cl.mu.Unlock()
	if err == nil {
		err = ErrClientDead
	}
	for _, pc := range pending {
		select {
		case pc.ch <- callResult{err: err}:
		default:
		}
	}
}

func (cl *caller) call(ctx context.Context, c *conn, method string, params any) (proto.Response, error) {
	if cl.closed.Load() {
		return proto.Response{}, ErrClientDead
	}

	var paramsRaw json.RawMessage
	if params != nil {
		var err error
		paramsRaw, err = json.Marshal(params)
		if err != nil {
			return proto.Response{}, fmt.Errorf("marshal params: %w", err)
		}
	}

	reqID := cl.nextRequestID()
	idStr := string(reqID)

	req := proto.Request{
		JSONRPC: "2.0",
		Method:  method,
		Params:  paramsRaw,
		ID:      reqID,
	}

	reqRaw, err := json.Marshal(req)
	if err != nil {
		return proto.Response{}, fmt.Errorf("marshal request: %w", err)
	}

	pc := cl.registerPending(idStr)
	defer func() {
		cl.removePending(idStr)
	}()

	if err := c.WriteFrameContext(ctx, reqRaw); err != nil {
		if ctx.Err() != nil {
			return proto.Response{}, ctx.Err()
		}
		return proto.Response{}, fmt.Errorf("write frame: %w", err)
	}

	select {
	case <-ctx.Done():
		return proto.Response{}, ctx.Err()
	case result := <-pc.ch:
		if result.err != nil {
			return proto.Response{}, result.err
		}
		return result.resp, nil
	}
}

func (cl *caller) callRaw(ctx context.Context, c *conn, req proto.Request) (proto.Response, error) {
	if cl.closed.Load() {
		return proto.Response{}, ErrClientDead
	}

	reqRaw, err := json.Marshal(req)
	if err != nil {
		return proto.Response{}, fmt.Errorf("marshal request: %w", err)
	}

	idStr := string(req.ID)
	pc := cl.registerPending(idStr)
	defer func() {
		cl.removePending(idStr)
	}()

	if err := c.WriteFrameContext(ctx, reqRaw); err != nil {
		if ctx.Err() != nil {
			return proto.Response{}, ctx.Err()
		}
		return proto.Response{}, fmt.Errorf("write frame: %w", err)
	}

	select {
	case <-ctx.Done():
		return proto.Response{}, ctx.Err()
	case result := <-pc.ch:
		if result.err != nil {
			return proto.Response{}, result.err
		}
		return result.resp, nil
	}
}
