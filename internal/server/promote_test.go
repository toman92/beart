package server_test

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/server"
)

func TestPromote_RoundTripPreservesChain(t *testing.T) {
	srcDir := t.TempDir()
	dstRoot := t.TempDir()
	srcDB := filepath.Join(srcDir, "data.db")

	hmacKey := make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		t.Fatal(err)
	}
	seedPersonalDB(t, srcDB, hmacKey)

	err := server.Promote(server.PromoteOptions{
		SourceDB:        srcDB,
		SourceHMACKey:   hmacKey,
		ServerDataDir:   dstRoot,
		TenantID:        "default",
		PersonalDataDir: srcDir,
	})
	if err != nil {
		t.Fatalf("Promote: %v", err)
	}

	destDB := filepath.Join(server.TenantDir(dstRoot, "default"), "data.db")
	if _, err := os.Stat(destDB); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(server.TenantDir(dstRoot, "default"), "hmac.key")
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := hex.DecodeString(trimNL(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(hmacKey) {
		t.Fatal("HMAC key mismatch after promote")
	}

	db, err := core.OpenDB(destDB, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res, err := core.VerifyChain(db.Readers[0], hmacKey)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Ok {
		t.Fatalf("chain invalid after promote: %+v", res)
	}

	marker := filepath.Join(srcDir, server.PromoteMarkerName)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("missing personal marker: %v", err)
	}

	// Second promote into same tenant must refuse (two-writer / fork hazard).
	err = server.Promote(server.PromoteOptions{
		SourceDB:      srcDB,
		SourceHMACKey: hmacKey,
		ServerDataDir: dstRoot,
		TenantID:      "default",
	})
	if err == nil {
		t.Fatal("expected refuse on non-empty tenant")
	}
}

func TestPromote_RefuseExistingActivities(t *testing.T) {
	srcDir := t.TempDir()
	dstRoot := t.TempDir()
	srcDB := filepath.Join(srcDir, "data.db")
	hmacKey := make([]byte, 32)
	_, _ = rand.Read(hmacKey)
	seedPersonalDB(t, srcDB, hmacKey)

	tenantDir := server.TenantDir(dstRoot, "default")
	_ = os.MkdirAll(tenantDir, 0700)
	destDB := filepath.Join(tenantDir, "data.db")
	seedPersonalDB(t, destDB, hmacKey)

	err := server.Promote(server.PromoteOptions{
		SourceDB:      srcDB,
		SourceHMACKey: hmacKey,
		ServerDataDir: dstRoot,
		TenantID:      "default",
		Force:         true,
	})
	if err == nil {
		t.Fatal("expected refuse when dest has activities")
	}
}

func seedPersonalDB(t *testing.T, dbPath string, hmacKey []byte) {
	t.Helper()
	db, err := core.OpenDB(dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := core.RunMigrations(db.Writer); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := core.CreateGenesis(tx, hmacKey, core.NewUUIDv7()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
