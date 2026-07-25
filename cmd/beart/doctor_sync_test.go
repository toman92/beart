package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindSyncMarkers_Empty(t *testing.T) {
	dir := t.TempDir()
	if got := findSyncMarkers(dir); len(got) != 0 {
		t.Fatalf("expected no markers, got %v", got)
	}
}

func TestFindSyncMarkers_Syncthing(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".stfolder"), 0700); err != nil {
		t.Fatal(err)
	}
	got := findSyncMarkers(dir)
	if len(got) != 1 || got[0] != ".stfolder" {
		t.Fatalf("got %v", got)
	}
	check := doctorUnsafeSyncCheck(dir)
	if !check.Warning || !check.OK {
		t.Fatalf("expected warning OK check, got %+v", check)
	}
	if check.Name != "data sync safety" {
		t.Fatalf("Name=%q", check.Name)
	}
	if !strings.Contains(check.Detail, ".stfolder") || !strings.Contains(check.Detail, dir) {
		t.Fatalf("Detail should mention .stfolder and data dir, got %q", check.Detail)
	}
}

// Regression: installed binaries without this wiring silently skip sync warnings.
func TestRunDoctorChecks_IncludesSyncSafety(t *testing.T) {
	checks := runDoctorChecks("")
	var sync *doctorCheck
	for i := range checks {
		if checks[i].Name == "data sync safety" {
			sync = &checks[i]
			break
		}
	}
	if sync == nil {
		t.Fatal("runDoctorChecks missing wired \"data sync safety\" check")
	}
	dataDir := defaultDataDir()
	if cfg, err := loadConfig(); err == nil && cfg.Daemon.DataDir != "" {
		dataDir = cfg.Daemon.DataDir
	}
	marker := filepath.Join(dataDir, ".stfolder")
	if _, err := os.Stat(marker); err == nil {
		if !sync.Warning {
			t.Fatalf("expected warn when %s exists, got %+v", marker, *sync)
		}
		if !strings.Contains(sync.Detail, ".stfolder") {
			t.Fatalf("Detail missing .stfolder: %q", sync.Detail)
		}
	}
}

func TestCheckFileMode_Perms(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	c := checkFileMode("config perms", path, 0600)
	if !c.Warning {
		t.Fatalf("expected warning for 0644, got %+v", c)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	c = checkFileMode("config perms", path, 0600)
	if c.Warning || !c.OK {
		t.Fatalf("expected OK without warning, got %+v", c)
	}
}
