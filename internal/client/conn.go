package client

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stop := c.watchContext(ctx, true, false)
	defer stop()
	data, err := proto.ReadFrame(c.r)
	if err != nil {
		return nil, mapSocketErr(ctx, err)
	}
	return data, nil
}

func (c *conn) WriteFrame(data []byte) error {
	return c.WriteFrameContext(context.Background(), data)
}

func (c *conn) WriteFrameContext(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	stop := c.watchContext(ctx, false, true)
	defer stop()
	if err := proto.WriteFrame(c.w, data); err != nil {
		return mapSocketErr(ctx, err)
	}
	if err := c.w.Flush(); err != nil {
		return mapSocketErr(ctx, err)
	}
	return nil
}

// mapSocketErr turns a socket deadline/timeout caused by ctx into ctx.Err().
// The kernel can report i/o timeout slightly before the context timer fires.
func mapSocketErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if ctx == nil {
		return err
	}
	var netErr net.Error
	timedOut := errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
	if !timedOut {
		return err
	}
	if _, ok := ctx.Deadline(); ok {
		return context.DeadlineExceeded
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return err
	}
}

// watchContext applies ctx deadlines to the socket and unblocks a stuck
// Read/Write when ctx is cancelled. The returned stop function clears the
// deadline so the idle read loop can block again.
func (c *conn) watchContext(ctx context.Context, read, write bool) func() {
	if ctx == nil {
		return func() {}
	}
	if deadline, ok := ctx.Deadline(); ok {
		if read {
			_ = c.raw.SetReadDeadline(deadline)
		}
		if write {
			_ = c.raw.SetWriteDeadline(deadline)
		}
	}
	done := make(chan struct{})
	var mu sync.Mutex
	active := true
	go func() {
		select {
		case <-ctx.Done():
			mu.Lock()
			defer mu.Unlock()
			if !active {
				return
			}
			now := time.Now()
			if read {
				_ = c.raw.SetReadDeadline(now)
			}
			if write {
				_ = c.raw.SetWriteDeadline(now)
			}
		case <-done:
		}
	}()
	return func() {
		mu.Lock()
		active = false
		mu.Unlock()
		close(done)
		if read {
			_ = c.raw.SetReadDeadline(time.Time{})
		}
		if write {
			_ = c.raw.SetWriteDeadline(time.Time{})
		}
	}
}

func (c *conn) Close() error {
	// Unblock any ReadFrame/WriteFrame still in flight.
	_ = c.raw.SetDeadline(time.Now())
	return c.raw.Close()
}

func (c *conn) RemoteAddr() net.Addr {
	return c.raw.RemoteAddr()
}
