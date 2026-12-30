package mcp

import (
	"bufio"
	"context"
	"io"
	"log"
	"testing"
	"time"
)

func TestReadRequestContextHonorsCancel(t *testing.T) {
	pr, pw := io.Pipe()
	t.Cleanup(func() {
		_ = pr.Close()
		_ = pw.Close()
	})

	scanner := bufio.NewScanner(pr)
	tr := &Transport{
		reader: scanner,
		writer: io.Discard,
		logger: log.New(io.Discard, "", 0),
		lines:  make(chan readEvent, 1),
	}
	go tr.readLoop()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := tr.ReadRequestContext(ctx)
		done <- err
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected canceled read")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not unblock ReadRequestContext")
	}
}
