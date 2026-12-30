package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/toman92/beart/internal/mcp"
)

func main() {
	server := mcp.NewServer()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-sigCh
		fmt.Fprintf(os.Stderr, "[beart-mcp] received %s, shutting down\n", sig)
		cancel()
		done := make(chan struct{})
		go func() {
			server.Close()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
		}
		os.Exit(0)
	}()

	if err := server.RunContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "beart-mcp: %v\n", err)
		server.Close()
		os.Exit(1)
	}
}
