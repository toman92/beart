package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/toman92/beart/internal/proto"
)

var errActorDisabled = errors.New("actor disabled")

var subIDCounter uint64

const writeDeadline = 10 * time.Second

func timeNow() time.Time {
	return time.Now()
}

type connection struct {
	server    *Server
	conn      net.Conn
	reader    *bufio.Reader
	mu        sync.RWMutex
	actor     proto.Actor
	tokenHash string
	authed    bool
	version   int
	subs      *subManager
	limiter   *tokenBucket
	writeCh   chan writeItem
	notifyCh  chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
}

type writeItem struct {
	data []byte
}

func newConnection(s *Server, raw net.Conn) *connection {
	ctx, cancel := context.WithCancel(s.ctx)
	return &connection{
		server:   s,
		conn:     raw,
		reader:   bufio.NewReaderSize(raw, s.limits.MaxFrameSize+4),
		subs:     newSubManager(s.limits.MaxSubQueue),
		limiter:  newTokenBucket(s.limits.RatePerMinute),
		writeCh:  make(chan writeItem, 256),
		notifyCh: make(chan struct{}, 1),
		ctx:      ctx,
		cancel:   cancel,
	}
}

func (c *connection) setActor(actor proto.Actor, version int, tokenHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authed = true
	c.actor = actor
	c.version = version
	c.tokenHash = tokenHash
}

func (c *connection) getTokenHash() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.tokenHash
}

// refreshActor re-validates the session token so revoke takes effect on the
// next request (docs/cloud/03 §10 — no lingering revoked sessions).
func (c *connection) refreshActor() error {
	hash := c.getTokenHash()
	if hash == "" || c.server.tokenValidator == nil {
		return nil
	}
	actor, err := c.server.tokenValidator(context.Background(), hash)
	if err != nil {
		return err
	}
	if !actor.Enabled {
		return errActorDisabled
	}
	c.setActor(actor, c.getVersion(), hash)
	return nil
}

func (c *connection) getActor() proto.Actor {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.actor
}

func (c *connection) getVersion() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

func (c *connection) isAuthed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.authed
}

func (c *connection) handle() {
	defer c.cancel()
	defer c.conn.Close()

	go c.writeLoop()

	for {
		select {
		case <-c.ctx.Done():
			return
		default:
		}

		c.conn.SetReadDeadline(timeNow().Add(c.server.limits.IdleTimeout))
		frame, err := proto.ReadFrame(c.reader)
		if err != nil {
			return
		}

		var req proto.Request
		if err := json.Unmarshal(frame, &req); err != nil {
			errResp := proto.NewErrorResponse(json.RawMessage("null"), proto.NewError(proto.CodeParseError, "parse error", nil))
			c.sendResponse(errResp)
			return
		}

		c.handleRequest(req)
	}
}

func (c *connection) handleRequest(req proto.Request) {
	if !c.isAuthed() {
		if req.Method != proto.MethodSessionHello {
			errResp := proto.NewErrorResponse(req.ID, proto.ErrCapabilityDenied(req.Method, ""))
			c.sendResponse(errResp)
			return
		}
		c.handleHello(req)
		return
	}

	// Session maintenance methods are always allowed for authenticated connections.
	if req.Method == proto.MethodSessionPing || req.Method == proto.MethodSessionBye {
		c.dispatch(req)
		return
	}

	if err := c.refreshActor(); err != nil {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrCapabilityDenied(req.Method, ""))
		c.sendResponseSync(errResp)
		c.cancel()
		return
	}

	if !isReadMethod(req.Method) && c.server.limits.RateLimitEnabled {
		ok, retryMs := c.limiter.allow()
		if !ok {
			errResp := proto.NewErrorResponse(req.ID, proto.ErrRateLimited(retryMs))
			c.sendResponse(errResp)
			return
		}
	}

	if !c.getActor().Capabilities.IsAllowed(req.Method) {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrCapabilityDenied(req.Method, c.getActor().ID))
		c.sendResponse(errResp)
		return
	}

	if req.Method == proto.MethodSubscribe {
		c.handleSubscribe(req)
		return
	}
	if req.Method == proto.MethodUnsubscribe {
		c.handleUnsubscribe(req)
		return
	}

	c.dispatch(req)
}

func (c *connection) sendResponse(resp proto.Response) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	c.sendFrame(data)
}

// sendResponseSync writes a response on the connection before teardown so
// revoke/auth-fail closes do not race the async write loop.
func (c *connection) sendResponseSync(resp proto.Response) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	_ = c.conn.SetWriteDeadline(timeNow().Add(writeDeadline))
	_ = proto.WriteFrame(c.conn, data)
}

func (c *connection) sendFrame(data []byte) {
	select {
	case c.writeCh <- writeItem{data: data}:
	case <-c.ctx.Done():
	}
}

func (c *connection) writeLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case item := <-c.writeCh:
			c.conn.SetWriteDeadline(timeNow().Add(writeDeadline))
			if err := proto.WriteFrame(c.conn, item.data); err != nil {
				return
			}
		case <-c.notifyCh:
			c.flushNotify()
		}
	}
}

func (c *connection) sendErrorAndClose(id json.RawMessage, rpcErr *proto.RPCError) {
	resp := proto.NewErrorResponse(id, rpcErr)
	data, err := json.Marshal(resp)
	if err != nil {
		c.cancel()
		return
	}
	c.conn.SetWriteDeadline(timeNow().Add(writeDeadline))
	proto.WriteFrame(c.conn, data)
	c.cancel()
}

func (c *connection) close() {
	c.cancel()
	c.conn.Close()
}

func (s *Server) nextSubID() string {
	n := atomic.AddUint64(&subIDCounter, 1)
	return "sub_" + itoa(int(n))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
