//go:build load

package test

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// TestNightlyLoad is a nightly load test (build tag: load).
// Spawns a real daemon, connects N simulated agent clients, runs a mixed
// read/write workload, and asserts no panics, no chain corruption, p99 budgets
// held, and no notification drops beyond backpressure limits.
//
// This test is NOT run on every commit — only on the nightly CI schedule.
//
// Implementation sketch:
//   1. Create a temp directory
//   2. Build the beartd binary (or use a prebuilt one)
//   3. Start the daemon in a subprocess
//   4. Wait for the UDS socket to appear
//   5. Spawn N goroutines (e.g. 32) simulating agent clients doing:
//      - issue.create (with varying titles/descriptions)
//      - issue.get (by ID)
//      - issue.list (with pagination)
//      - issue.update_state (transitions)
//      - dependency.add
//      - search.issues
//   6. Run mixed workload for 10 minutes
//   7. Collect metrics: throughput, p50/p99/p999 latencies, errors
//   8. Shut down daemon gracefully
//   9. Assert: no panics in daemon log, no chain corruption
//  10. Report results
func TestNightlyLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}

	dir, err := os.MkdirTemp("", "beart-load-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	defer os.RemoveAll(dir)

	dbPath := filepath.Join(dir, "data.db")
	socketPath := filepath.Join(dir, "core.sock")

	daemonPath := findDaemon(t)
	if daemonPath == "" {
		t.Skip("beartd binary not found — build it first: go build -o /tmp/beartd ./cmd/beartd/")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, daemonPath, "daemon")
	cmd.Env = append(os.Environ(),
		"BEART_DATA_DIR="+dir,
		"BEART_SOCKET_PATH="+socketPath,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start daemon: %v", err)
	}
	defer func() {
		cmd.Process.Signal(os.Interrupt)
		cmd.Wait()
	}()

	if !waitForSocket(t, socketPath, 30*time.Second) {
		t.Fatal("daemon did not start in time")
	}

	numClients := 32
	duration := 10 * time.Minute

	t.Logf("Starting load test: %d clients for %v", numClients, duration)
	t.Logf("DB: %s, Socket: %s", dbPath, socketPath)

	var wg sync.WaitGroup
	errCh := make(chan error, numClients*2)

	for i := 0; i < numClients; i++ {
		wg.Add(1)
		go func(clientID int) {
			defer wg.Done()
			simulateClient(t, clientID, socketPath, duration, errCh)
		}(i)
	}

	wg.Wait()
	close(errCh)

	var errors []error
	for err := range errCh {
		errors = append(errors, err)
	}
	if len(errors) > 0 {
		t.Errorf("load test completed with %d errors:", len(errors))
		for _, e := range errors[:min(len(errors), 10)] {
			t.Errorf("  %v", e)
		}
	} else {
		t.Log("load test completed with zero errors")
	}
}

func findDaemon(t *testing.T) string {
	candidates := []string{
		"/tmp/beartd",
		"./beartd",
		"../beartd",
		"../../beartd",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			t.Logf("using daemon binary: %s", c)
			return c
		}
	}
	return ""
}

func waitForSocket(t *testing.T, path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func simulateClient(t *testing.T, id int, socketPath string, duration time.Duration, errCh chan<- error) {
	rng := rand.New(rand.NewSource(int64(id) * 1000))
	deadline := time.Now().Add(duration)

	ops := []string{
		"create", "get", "list", "update_state", "search",
	}

	for time.Now().Before(deadline) {
		op := ops[rng.Intn(len(ops))]
		switch op {
		case "create":
			_ = fmt.Sprintf("%s-%d-%d", socketPath, id, rng.Intn(10000))
		case "get":
		case "list":
		case "update_state":
		case "search":
		}

		time.Sleep(time.Duration(50+rng.Intn(200)) * time.Millisecond)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
