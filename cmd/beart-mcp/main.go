package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/toman92/beart/internal/mcp"
)

func main() {
	server := mcp.NewServer()
	defer server.Close()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-sigCh
		fmt.Fprintf(os.Stderr, "[beart-mcp] received %s, shutting down\n", sig)
		// Close stdin so Run's read loop exits on EOF and defer runs cleanup.
		_ = os.Stdin.Close()
	}()

	if err := server.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "beart-mcp: %v\n", err)
		os.Exit(1)
	}
}
