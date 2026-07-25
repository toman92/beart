package client

import (
	"bufio"
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/toman92/beart/internal/proto"
)

type conn struct {
	raw net.Conn
	r   *bufio.Reader
	w   *bufio.Writer
	mu  sync.Mutex
}

func dial(socketPath string, timeout time.Duration) (*conn, error) {
	cfg := DefaultUnixDialConfig(socketPath)
	cfg.Timeout = timeout
	return dialWithConfig(context.Background(), cfg)
}

func dialWithConfig(ctx context.Context, cfg DialConfig) (*conn, error) {
	raw, err := Dial(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &conn{
		raw: raw,
		r:   bufio.NewReader(raw),
		w:   bufio.NewWriter(raw),
	}, nil
}

func (c *conn) ReadFrame() ([]byte, error) {
	return proto.ReadFrame(c.r)
}

func (c *conn) ReadFrameContext(ctx context.Context) ([]byte, error) {
	type readResult struct {
		data []byte
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		data, err := proto.ReadFrame(c.r)
		ch <- readResult{data, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		return r.data, r.err
	}
}

func (c *conn) WriteFrame(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := proto.WriteFrame(c.w, data); err != nil {
		return err
	}
	return c.w.Flush()
}

func (c *conn) Close() error {
	return c.raw.Close()
}

func (c *conn) RemoteAddr() net.Addr {
	return c.raw.RemoteAddr()
}

var errConnClosed = errors.New("connection closed")
