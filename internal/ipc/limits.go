package ipc

import "time"

type Limits struct {
	MaxConnections   int
	MaxFrameSize     int
	RequestTimeout   time.Duration
	IdleTimeout      time.Duration
	MaxSubQueue      int
	RateLimitEnabled bool
	RatePerMinute    int
}

func DefaultLimits() Limits {
	return Limits{
		MaxConnections:   64,
		MaxFrameSize:     4 * 1024 * 1024,
		RequestTimeout:   30 * time.Second,
		IdleTimeout:      5 * time.Minute,
		MaxSubQueue:      256,
		RateLimitEnabled: false,
		RatePerMinute:    0,
	}
}
