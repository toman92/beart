package ipc

import (
	"math"
	"sync"
	"time"
)

type tokenBucket struct {
	mu     sync.Mutex
	tokens float64
	max    float64
	rate   float64
	last   time.Time
}

func newTokenBucket(ratePerMinute int) *tokenBucket {
	if ratePerMinute <= 0 {
		return &tokenBucket{rate: 0, max: 0}
	}
	r := float64(ratePerMinute) / 60.0
	return &tokenBucket{
		tokens: float64(ratePerMinute),
		max:    float64(ratePerMinute),
		rate:   r,
		last:   time.Now(),
	}
}

func (tb *tokenBucket) allow() (bool, int) {
	if tb.rate <= 0 {
		return true, 0
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(tb.last).Seconds()
	tb.tokens = math.Min(tb.max, tb.tokens+elapsed*tb.rate)
	tb.last = now

	if tb.tokens < 1 {
		waitMs := int(math.Ceil((1 - tb.tokens) / tb.rate * 1000))
		if waitMs < 1 {
			waitMs = 1
		}
		return false, waitMs
	}
	tb.tokens--
	return true, 0
}
