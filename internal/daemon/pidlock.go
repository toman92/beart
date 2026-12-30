package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// PIDLock provides single-instance enforcement for the daemon using flock(2).
// It creates a PID file in the data directory and holds an exclusive lock on it
// for the lifetime of the daemon process. Any second daemon attempting to start
// will fail immediately with a clear error.
type PIDLock struct {
	path string
	file *os.File
}

// AcquirePIDLock creates/opens the PID file at dataDir/beartd.pid, acquires an
// exclusive non-blocking flock, and writes the current PID. Returns an error if
// another daemon already holds the lock.
func AcquirePIDLock(dataDir string) (*PIDLock, error) {
	pidPath := filepath.Join(dataDir, "beartd.pid")

	f, err := os.OpenFile(pidPath, os.O_CREATE|os.O_RDWR, 0600) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return nil, fmt.Errorf("open pid file %s: %w", pidPath, err)
	}

	// LOCK_EX | LOCK_NB: exclusive, non-blocking. Fails immediately if held.
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		// Read existing PID for a helpful error message
		existingPID := readPIDFromFile(f)
		_ = f.Close()
		return nil, fmt.Errorf(
			"another beartd instance is already running (pid %s, lock file %s); "+
				"stop it first or remove the stale lock file",
			existingPID, pidPath,
		)
	}

	// We hold the lock. Truncate and write our PID.
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("truncate pid file: %w", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("seek pid file: %w", err)
	}
	if _, err := fmt.Fprintf(f, "%d\n", os.Getpid()); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("write pid file: %w", err)
	}
	// Sync to ensure the PID is visible to other processes reading the file.
	_ = f.Sync()

	return &PIDLock{path: pidPath, file: f}, nil
}

// Release releases the flock and closes the PID file. Called during shutdown.
func (l *PIDLock) Release() error {
	if l.file == nil {
		return nil
	}
	// Unlock
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	err := l.file.Close()
	l.file = nil
	// Remove the file so a clean state is left behind. Not strictly necessary
	// because flock is authoritative, but keeps things tidy.
	_ = os.Remove(l.path)
	return err
}

func readPIDFromFile(f *os.File) string {
	if _, err := f.Seek(0, 0); err != nil {
		return "unknown"
	}
	buf := make([]byte, 32)
	n, err := f.Read(buf)
	if err != nil || n == 0 {
		return "unknown"
	}
	pid := strings.TrimSpace(string(buf[:n]))
	if _, err := strconv.Atoi(pid); err != nil {
		return "unknown"
	}
	return pid
}
