package client

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/toman92/beart/internal/proto"
)

type NotificationHandler func(proto.Notification)

type Subscription struct {
	ID     string
	unsub  func() error
	closed atomic.Bool
}

func (s *Subscription) Unsubscribe() error {
	return s.unsub()
}

func (s *Subscription) Closed() bool {
	return s.closed.Load()
}

type subscriber struct {
	mu          sync.Mutex
	handlers    map[string]NotificationHandler
	readRunning atomic.Bool
	readStop    chan struct{}
	c           *conn
	cl          *caller
	onDead      func(error)
}

func newSubscriber(c *conn, cl *caller) *subscriber {
	s := &subscriber{
		handlers: make(map[string]NotificationHandler),
		readStop: make(chan struct{}),
		c:        c,
		cl:       cl,
	}
	return s
}

func (s *subscriber) start() {
	if s.readRunning.CompareAndSwap(false, true) {
		go s.readLoop()
	}
}

type SubscribeParams struct {
	Filter SubscribeFilter `json:"filter,omitempty"`
}

type SubscribeFilter struct {
	ProjectID  string   `json:"project_id,omitempty"`
	EventTypes []string `json:"event_types,omitempty"`
}

type SubscribeResult struct {
	SubscriptionID string `json:"subscription_id"`
}

func (s *subscriber) subscribe(ctx context.Context, filter SubscribeFilter, handler NotificationHandler) (*Subscription, error) {
	params := SubscribeParams{Filter: filter}

	var result SubscribeResult
	resp, err := s.cl.call(ctx, s.c, proto.MethodSubscribe, params)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, AsError(resp.Error)
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("unmarshal subscribe result: %w", err)
	}

	s.mu.Lock()
	s.handlers[result.SubscriptionID] = handler
	s.mu.Unlock()

	s.start()

	sub := &Subscription{
		ID: result.SubscriptionID,
		unsub: func() error {
			s.mu.Lock()
			delete(s.handlers, result.SubscriptionID)
			s.mu.Unlock()

			unsubCtx, cancel := context.WithTimeout(context.Background(), defaultRequestTimeout)
			defer cancel()
			_, err := s.cl.call(unsubCtx, s.c, proto.MethodUnsubscribe, map[string]string{
				"subscription_id": result.SubscriptionID,
			})
			return err
		},
	}

	return sub, nil
}

func (s *subscriber) readLoop() {
	var loopErr error
	defer func() {
		s.readRunning.Store(false)
		if loopErr == nil {
			loopErr = ErrClientDead
		}
		s.cl.failAll(loopErr)
		if s.onDead != nil {
			s.onDead(loopErr)
		}
	}()

	for s.readRunning.Load() {
		raw, err := s.c.ReadFrame()
		if err != nil {
			loopErr = err
			return
		}

		if len(raw) == 0 {
			continue
		}

		var msg struct {
			ID json.RawMessage `json:"id,omitempty"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}

		if len(msg.ID) == 0 || string(msg.ID) == "null" {
			var notif proto.Notification
			if err := json.Unmarshal(raw, &notif); err != nil {
				continue
			}
			s.dispatchNotification(notif)
		} else {
			var resp proto.Response
			if err := json.Unmarshal(raw, &resp); err != nil {
				continue
			}
			s.cl.dispatchResponse(resp)
		}
	}
}

func (s *subscriber) dispatchNotification(notif proto.Notification) {
	s.mu.Lock()
	handlers := make([]NotificationHandler, 0, len(s.handlers))
	for _, h := range s.handlers {
		handlers = append(handlers, h)
	}
	s.mu.Unlock()

	for _, h := range handlers {
		h(notif)
	}
}

func (s *subscriber) close() {
	s.readRunning.Store(false)
}
