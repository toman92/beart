package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstallBinary_ReplacesFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dest := filepath.Join(dir, "dest")
	if err := os.WriteFile(src, []byte("v1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := installBinary(src, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "v1" {
		t.Fatalf("dest = %q, want v1", got)
	}
	if err := os.WriteFile(src, []byte("v2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := installBinary(src, dest); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "v2" {
		t.Fatalf("dest after upgrade = %q, want v2", got)
	}
}

func TestInstallBinary_WhileRunning(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("running-executable replace test is Linux-specific")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "beart-mcp")
	dest := filepath.Join(dir, "beart-mcp-installed")
	script := []byte("#!/bin/sh\nsleep 30\n")
	if err := os.WriteFile(src, script, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := installBinary(src, dest); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(dest)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	v2 := []byte("#!/bin/sh\necho upgraded\n")
	if err := os.WriteFile(src, v2, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := installBinary(src, dest); err != nil {
		t.Fatalf("install while running should unlink+replace, not text file busy: %v", err)
	}

	out, err := exec.Command(dest).CombinedOutput()
	if err != nil {
		t.Fatalf("new invocation: %v", err)
	}
	if string(out) != "upgraded\n" {
		t.Fatalf("new binary output = %q", out)
	}
}
