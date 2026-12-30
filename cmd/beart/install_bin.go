package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// installBinary replaces dest with the contents of src.
// On Linux, overwriting a running executable with cp fails ("Text file busy").
// Unlinking dest first lets running processes keep the old inode; new invocations
// use the new file at the same path.
func installBinary(src, dest string) error {
	in, err := os.Open(src) // #nosec G304 -- path is chosen by the local operator or process config
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", src)
	}

	destDir := filepath.Dir(dest)
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return fmt.Errorf("mkdir %s: %w", destDir, err)
	}

	tmp, err := os.CreateTemp(destDir, ".beart-install-*")
	if err != nil {
		return fmt.Errorf("temp file in %s: %w", destDir, err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("copy to temp: %w", err)
	}
	if err := tmp.Chmod(0o700); err != nil { // #nosec G302 -- installed binaries need the execute bit
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}

	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		cleanup()
		return fmt.Errorf("remove %s: %w", dest, err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		cleanup()
		return fmt.Errorf("install %s: %w", dest, err)
	}
	return nil
}
