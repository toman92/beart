package main

import (
	"fmt"
	"os"

	"github.com/tomanator/beart/internal/mcp"
)

func main() {
	server := mcp.NewServer()
	defer server.Close()

	if err := server.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "beart-mcp: %v\n", err)
		os.Exit(1)
	}
}
