package ipc

import (
	"encoding/json"
	"sync"

	"github.com/toman92/beart/internal/proto"
)

type subscription struct {
	id     string
	filter proto.SubscribeFilter
}

type subManager struct {
	mu       sync.RWMutex
	subs     map[string]*subscription
	queue    []proto.Notification
	queueMu  sync.Mutex
	maxQueue int
	dropped  int
}

func newSubManager(maxQueue int) *subManager {
	return &subManager{
		subs:     make(map[string]*subscription),
		queue:    make([]proto.Notification, 0, maxQueue),
		maxQueue: maxQueue,
	}
}

func (sm *subManager) add(id string, filter proto.SubscribeFilter) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.subs[id] = &subscription{id: id, filter: filter}
}

func (sm *subManager) remove(id string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.subs, id)
}

func (sm *subManager) enqueue(notif proto.Notification) {
	sm.queueMu.Lock()
	defer sm.queueMu.Unlock()

	if len(sm.queue) >= sm.maxQueue {
		n := len(sm.queue) - sm.maxQueue + 1
		if n > len(sm.queue) {
			n = len(sm.queue)
		}
		sm.queue = sm.queue[n:]
		sm.dropped += n

		lagData, _ := json.Marshal(proto.LagNotification{DroppedCount: sm.dropped})
		sm.queue = append(sm.queue, proto.Notification{
			JSONRPC: "2.0",
			Method:  "subscription.lag",
			Params:  lagData,
		})
		return
	}
	sm.queue = append(sm.queue, notif)
}

func (sm *subManager) dequeue() *proto.Notification {
	sm.queueMu.Lock()
	defer sm.queueMu.Unlock()

	if len(sm.queue) == 0 {
		return nil
	}
	n := sm.queue[0]
	sm.queue = sm.queue[1:]
	return &n
}

func (sm *subManager) queueLen() int {
	sm.queueMu.Lock()
	defer sm.queueMu.Unlock()
	return len(sm.queue)
}

func (c *connection) handleSubscribe(req proto.Request) {
	var params proto.SubscribeParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrValidation("params", "invalid subscribe params"))
		c.sendResponse(errResp)
		return
	}

	id := c.server.nextSubID()

	c.subs.add(id, params.Filter)

	result := proto.SubscriptionResult{SubscriptionID: id}
	resp, err := proto.NewSuccessResponse(req.ID, result)
	if err != nil {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrInternal(nil))
		c.sendResponse(errResp)
		return
	}
	c.sendResponse(resp)
}

func (c *connection) handleUnsubscribe(req proto.Request) {
	var params struct {
		SubscriptionID string `json:"subscription_id"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrValidation("params", "invalid unsubscribe params"))
		c.sendResponse(errResp)
		return
	}

	c.subs.remove(params.SubscriptionID)

	resp, err := proto.NewSuccessResponse(req.ID, map[string]string{"ok": "true"})
	if err != nil {
		errResp := proto.NewErrorResponse(req.ID, proto.ErrInternal(nil))
		c.sendResponse(errResp)
		return
	}
	c.sendResponse(resp)
}

func (c *connection) enqueueNotify(event proto.Notification) {
	c.subs.mu.RLock()
	hasSubs := len(c.subs.subs) > 0
	c.subs.mu.RUnlock()
	if !hasSubs {
		return
	}

	c.subs.queueMu.Lock()
	qlen := len(c.subs.queue)
	c.subs.queueMu.Unlock()

	if qlen >= c.subs.maxQueue {
		return
	}

	c.subs.enqueue(event)

	select {
	case c.notifyCh <- struct{}{}:
	default:
	}
}

func (c *connection) flushNotify() {
	for {
		n := c.subs.dequeue()
		if n == nil {
			break
		}
		data, err := json.Marshal(n)
		if err != nil {
			continue
		}
		_ = c.conn.SetWriteDeadline(timeNow().Add(writeDeadline))
		if err := proto.WriteFrame(c.conn, data); err != nil {
			return
		}
	}
	if c.subs.queueLen() > 0 {
		select {
		case c.notifyCh <- struct{}{}:
		default:
		}
	}
}
