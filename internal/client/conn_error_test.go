package client

import (
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
)

func TestIsConnectionError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"eof", io.EOF, true},
		{"wrapped eof", fmt.Errorf("write frame: %w", io.EOF), true},
		{"net closed", net.ErrClosed, true},
		{"epipe", syscall.EPIPE, true},
		{"wrapped epipe", fmt.Errorf("write frame: write unix @->/tmp/s.sock: write: %w", syscall.EPIPE), true},
		{"broken pipe message", errors.New("write frame: write unix @->/run.sock: write: broken pipe"), true},
		{"connection reset", errors.New("read frame: connection reset by peer"), true},
		{"validation", &ClientError{Code: -32001, Message: "bad input"}, false},
		{"context", errors.New("context deadline exceeded"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsConnectionError(tt.err); got != tt.want {
				t.Errorf("IsConnectionError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
