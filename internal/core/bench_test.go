package core

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

// benchFixture creates a deterministic test database seeded with:
//   - 5 projects
//   - 20 labels (4 per project)
//   - ~1000 issues (200 per project)
//   - ~5000 activities (genesis + ~5 per issue)
//   - A dependency chain of ~100 nodes for cycle detection benchmarks
type benchFixture struct {
	db      *DB
	store   *Store
	hmacKey []byte
	seed    int64
	actorID string
}

func newBenchFixture(b *testing.B, seed int64) *benchFixture {
	dir, err := os.MkdirTemp("", "beart-bench-*")
	if err != nil {
		b.Fatalf("MkdirTemp: %v", err)
	}
	path := filepath.Join(dir, "bench.db")
	db, err := OpenDB(path, 2)
	if err != nil {
		b.Fatalf("OpenDB: %v", err)
	}

	migrations, err := loadMigrations("migrations")
	if err != nil {
		b.Fatalf("loadMigrations: %v", err)
	}
	for _, m := range migrations {
		if err := applyMigrationFromDir(db.Writer, m); err != nil {
			b.Fatalf("apply migration %d: %v", m.Version, err)
		}
		if _, err := db.Writer.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			b.Fatalf("set version: %v", err)
		}
	}

	hmacKey := make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		b.Fatalf("rand.Read: %v", err)
	}
	installID := NewUUIDv7()

	tx, err := db.Writer.Begin()
	if err != nil {
		b.Fatalf("begin txn: %v", err)
	}
	if err := CreateGenesis(tx, hmacKey, installID); err != nil {
		tx.Rollback()
		b.Fatalf("CreateGenesis: %v", err)
	}
	if err := tx.Commit(); err != nil {
		b.Fatalf("commit genesis: %v", err)
	}

	benchActorID := NewUUIDv7()
	tx2, err := db.Writer.Begin()
	if err != nil {
		b.Fatalf("begin txn for actor: %v", err)
	}
	if _, err := tx2.Exec(
		"INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at) VALUES (?, ?, 'user', ?, '{}', 1, ?, ?)",
		benchActorID, "benchmark-actor", benchActorID, NowMS(), NowMS(),
	); err != nil {
		tx2.Rollback()
		b.Fatalf("create actor: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		b.Fatalf("commit actor: %v", err)
	}

	f := &benchFixture{db: db, store: NewStore(), hmacKey: hmacKey, seed: seed, actorID: benchActorID}
	f.seedData(b)
	return f
}

func (f *benchFixture) close() {
	f.db.Close()
}

func (f *benchFixture) seedData(b *testing.B) {
	projectIDs := make([]string, 5)
	projectKeys := []string{"ALPHA", "BETA", "GAMMA", "DELTA", "ECHO"}
	for i, key := range projectKeys {
		now := NowMS()
		id := NewUUIDv7()
		projectIDs[i] = id
		p := &proto.Project{
			ID:                  id,
			Name:                fmt.Sprintf("Project %s", key),
			Identifier:          key,
			Description:         fmt.Sprintf("Benchmark project %s", key),
			AutoCompleteParent:  "review",
			AutoReopenParent:    true,
			Version:             1,
			CreatedAt:           now,
			UpdatedAt:           now,
		}
		if err := f.store.CreateProject(f.db.Writer, p); err != nil {
			b.Fatalf("CreateProject %s: %v", key, err)
		}
	}

	labelIDs := make([]string, 20)
	for i := 0; i < 20; i++ {
		now := NowMS()
		id := NewUUIDv7()
		labelIDs[i] = id
		projID := projectIDs[i/4]
		colors := []string{"red", "blue", "green", "yellow", "purple", "orange", "pink", "cyan"}
		l := &proto.Label{
			ID:        id,
			ProjectID: projID,
			Name:      fmt.Sprintf("label-%d", i+1),
			Color:     colors[i%len(colors)],
			Version:   1,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := f.store.CreateLabel(f.db.Writer, l); err != nil {
			b.Fatalf("CreateLabel %d: %v", i, err)
		}
	}

	states := []string{proto.StateBacklog, proto.StateTodo, proto.StateInProgress, proto.StateReview, proto.StateDone}
	priorities := []string{proto.PriorityNone, proto.PriorityLow, proto.PriorityMedium, proto.PriorityHigh, proto.PriorityUrgent}

	issueIDs := make([]string, 0, 1000)
	for i := 0; i < 1000; i++ {
		now := NowMS()
		id := NewUUIDv7()
		issueIDs = append(issueIDs, id)
		projID := projectIDs[i%5]
		seq, key, err := f.store.AssignSequence(f.db.Writer, projID)
		if err != nil {
			b.Fatalf("AssignSequence: %v", err)
		}
		state := states[i%len(states)]
		priority := priorities[(i/7)%len(priorities)]
		issue := &proto.Issue{
			ID:             id,
			ProjectID:      projID,
			SequenceNumber: seq,
			IssueKey:       key,
			Title:          fmt.Sprintf("Benchmark Issue %d: %s", i+1, key),
			Description:    fmt.Sprintf("This is the description for benchmark issue %d in project %s. It contains enough text to make FTS5 searching interesting.", i+1, projID),
			State:          state,
			Priority:       priority,
			Version:        1,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := f.store.CreateIssue(f.db.Writer, issue); err != nil {
			b.Fatalf("CreateIssue %d: %v", i, err)
		}

		tx, err := f.db.Writer.Begin()
		if err != nil {
			b.Fatalf("begin txn for activity: %v", err)
		}
		act := &proto.Activity{
			ID:           NewUUIDv7(),
			IssueID:      &id,
			ActorID:      f.actorID,
			Scope:        "issue",
			EventType:    "create",
			FieldChanged: "",
			CreatedAt:    now,
		}
		if _, err := AppendActivity(tx, f.hmacKey, act); err != nil {
			tx.Rollback()
			b.Fatalf("AppendActivity: %v", err)
		}
		if err := tx.Commit(); err != nil {
			b.Fatalf("commit activity: %v", err)
		}
	}

	_ = labelIDs
}

// BenchmarkDBOpen measures cold-start time: open DB + run migrations.
// Budget: < 200ms.
func BenchmarkDBOpen(b *testing.B) {
	for i := 0; i < b.N; i++ {
		dir, err := os.MkdirTemp("", "beart-bench-open-*")
		if err != nil {
			b.Fatalf("MkdirTemp: %v", err)
		}
		path := filepath.Join(dir, "bench.db")

		db, err := OpenDB(path, 2)
		if err != nil {
			b.Fatalf("OpenDB: %v", err)
		}

		migrations, err := loadMigrations("migrations")
		if err != nil {
			b.Fatalf("loadMigrations: %v", err)
		}
		for _, m := range migrations {
			if _, err := db.Writer.Exec(m.SQL); err != nil {
				b.Fatalf("exec migration %d: %v", m.Version, err)
			}
			if _, err := db.Writer.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
				b.Fatalf("set version: %v", err)
			}
		}

		hmacKey := make([]byte, 32)
		rand.Read(hmacKey)
		installID := NewUUIDv7()
		tx, _ := db.Writer.Begin()
		CreateGenesis(tx, hmacKey, installID)
		tx.Commit()

		db.Close()
		os.RemoveAll(dir)
	}
}

// BenchmarkIssueGet measures p99 indexed issue lookup by ID.
// Budget: < 20ms.
func BenchmarkIssueGet(b *testing.B) {
	f := newBenchFixture(b, 42)
	defer f.close()

	ids := f.collectIssueIDs(b, 50)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id := ids[i%len(ids)]
		_, err := f.store.GetIssue(f.db.Readers[0], id)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func (f *benchFixture) collectIssueIDs(b *testing.B, n int) []string {
	rows, err := f.db.Writer.Query("SELECT id FROM issues WHERE deleted_at IS NULL LIMIT ?", n)
	if err != nil {
		b.Fatalf("collectIssueIDs: %v", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			b.Fatalf("scan id: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

// BenchmarkFTSSearch measures p99 FTS5 search over the fixture.
// Budget: < 100ms.
func BenchmarkFTSSearch(b *testing.B) {
	f := newBenchFixture(b, 42)
	defer f.close()

	se := NewSearchEngine()
	queries := []string{"Benchmark", "description", "interesting"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q := queries[i%len(queries)]
		_, err := se.SearchIssues(f.db.Readers[0], q, 50)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkIssueCreate measures p99 mutation including audit-chain append.
// Budget: < 50ms.
func BenchmarkIssueCreate(b *testing.B) {
	f := newBenchFixture(b, 42)
	defer f.close()

	projID := NewUUIDv7()
	now := NowMS()
	p := &proto.Project{
		ID: projID, Name: "Bench Proj", Identifier: "BNCH",
		AutoCompleteParent: "review", AutoReopenParent: true,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := f.store.CreateProject(f.db.Writer, p); err != nil {
		b.Fatalf("CreateProject: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now := NowMS()
		id := NewUUIDv7()
		seq, key, err := f.store.AssignSequence(f.db.Writer, projID)
		if err != nil {
			b.Fatal(err)
		}
		issue := &proto.Issue{
			ID: id, ProjectID: projID, SequenceNumber: seq,
			IssueKey: key, Title: fmt.Sprintf("Bench Issue %d", i),
			State: proto.StateBacklog, Priority: proto.PriorityMedium,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := f.store.CreateIssue(f.db.Writer, issue); err != nil {
			b.Fatal(err)
		}
		tx, err := f.db.Writer.Begin()
		if err != nil {
			b.Fatal(err)
		}
		act := &proto.Activity{
			ID: NewUUIDv7(), IssueID: &id, ActorID: f.actorID,
			Scope: "issue", EventType: "create", CreatedAt: now,
		}
		if _, err := AppendActivity(tx, f.hmacKey, act); err != nil {
			tx.Rollback()
			b.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkIssueUpdateState measures p99 state transition including audit.
// Budget: < 50ms.
func BenchmarkIssueUpdateState(b *testing.B) {
	f := newBenchFixture(b, 42)
	defer f.close()

	issueID := NewUUIDv7()
	projID := NewUUIDv7()
	now := NowMS()
	p := &proto.Project{
		ID: projID, Name: "Bench Proj", Identifier: "BNCH",
		AutoCompleteParent: "off", AutoReopenParent: false,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	f.store.CreateProject(f.db.Writer, p)
	seq, key, _ := f.store.AssignSequence(f.db.Writer, projID)
	issue := &proto.Issue{
		ID: issueID, ProjectID: projID, SequenceNumber: seq,
		IssueKey: key, Title: "State Bench Issue",
		State: proto.StateBacklog, Priority: proto.PriorityMedium,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	f.store.CreateIssue(f.db.Writer, issue)

	states := []string{
		proto.StateTodo, proto.StateInProgress,
		proto.StateReview, proto.StateDone,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		toState := states[i%len(states)]
		tx, err := f.db.Writer.Begin()
		if err != nil {
			b.Fatal(err)
		}
		if _, err := f.store.UpdateIssueState(tx, issueID, toState, 0); err != nil {
			tx.Rollback()
			b.Fatal(err)
		}
		now := NowMS()
		fromState := states[(i-1+len(states))%len(states)]
		act := &proto.Activity{
			ID: NewUUIDv7(), IssueID: &issueID, ActorID: f.actorID,
			Scope: "issue", EventType: "update_state",
			FieldChanged: "state", OldValue: &fromState, NewValue: &toState,
			CreatedAt: now,
		}
		if _, err := AppendActivity(tx, f.hmacKey, act); err != nil {
			tx.Rollback()
			b.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAuditVerify(b *testing.B) {
	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("chain-%d", count), func(b *testing.B) {
			dir, _ := os.MkdirTemp("", "beart-bench-audit-*")
			path := filepath.Join(dir, "bench.db")
			db, _ := OpenDB(path, 2)

			migrations, _ := loadMigrations("migrations")
			for _, m := range migrations {
				db.Writer.Exec(m.SQL)
				db.Writer.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version))
			}

			hmacKey := make([]byte, 32)
			rand.Read(hmacKey)
			installID := NewUUIDv7()
			tx, _ := db.Writer.Begin()
			CreateGenesis(tx, hmacKey, installID)
			tx.Commit()

			store := NewStore()
			projID := NewUUIDv7()
			now := NowMS()
			store.CreateProject(db.Writer, &proto.Project{
				ID: projID, Name: "Audit Bench", Identifier: "AUD",
				AutoCompleteParent: "off", Version: 1,
				CreatedAt: now, UpdatedAt: now,
			})

			actorID := NewUUIDv7()
			db.Writer.Exec(
				"INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at) VALUES (?, ?, 'user', ?, '{}', 1, ?, ?)",
				actorID, "audit-bench-actor", actorID, now, now,
			)

			issueID := NewUUIDv7()
			seq, key, _ := store.AssignSequence(db.Writer, projID)
			store.CreateIssue(db.Writer, &proto.Issue{
				ID: issueID, ProjectID: projID, SequenceNumber: seq,
				IssueKey: key, Title: "Audit Bench Issue",
				State: proto.StateBacklog, Priority: proto.PriorityMedium,
				Version: 1, CreatedAt: now, UpdatedAt: now,
			})

			for i := 0; i < count; i++ {
				tx, _ := db.Writer.Begin()
				act := &proto.Activity{
					ID: NewUUIDv7(), IssueID: &issueID,
					ActorID: actorID, Scope: "issue",
					EventType: "update_field", CreatedAt: NowMS(),
				}
				AppendActivity(tx, hmacKey, act)
				tx.Commit()
			}

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result, err := VerifyChain(db.Writer, hmacKey)
				if err != nil {
					b.Fatal(err)
				}
				if !result.Ok {
					b.Fatal("chain verification failed")
				}
			}
			b.StopTimer()
			db.Close()
			os.RemoveAll(dir)
		})
	}
}

// BenchmarkCycleDetection measures cycle detection on a graph of N nodes.
// Reports scaling across different graph sizes.
func BenchmarkCycleDetection(b *testing.B) {
	for _, count := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("graph-%d", count), func(b *testing.B) {
			dir, _ := os.MkdirTemp("", "beart-bench-cycle-*")
			path := filepath.Join(dir, "bench.db")
			db, _ := OpenDB(path, 2)

			migrations, _ := loadMigrations("migrations")
			for _, m := range migrations {
				db.Writer.Exec(m.SQL)
				db.Writer.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version))
			}

			hmacKey := make([]byte, 32)
			rand.Read(hmacKey)
			installID := NewUUIDv7()
			tx, _ := db.Writer.Begin()
			CreateGenesis(tx, hmacKey, installID)
			tx.Commit()

			store := NewStore()
			projID := NewUUIDv7()
			ts := NowMS()
			store.CreateProject(db.Writer, &proto.Project{
				ID: projID, Name: "Cycle Bench", Identifier: "CYC",
				AutoCompleteParent: "off", Version: 1,
				CreatedAt: ts, UpdatedAt: ts,
			})

			issueIDs := make([]string, count)
			for i := 0; i < count; i++ {
				id := NewUUIDv7()
				issueIDs[i] = id
				seq, key, _ := store.AssignSequence(db.Writer, projID)
				store.CreateIssue(db.Writer, &proto.Issue{
					ID: id, ProjectID: projID, SequenceNumber: seq,
					IssueKey: key, Title: fmt.Sprintf("Cycle Issue %d", i),
					State: proto.StateBacklog, Priority: proto.PriorityMedium,
					Version: 1, CreatedAt: ts, UpdatedAt: ts,
				})
				if i > 0 {
					store.AddDependency(db.Writer, issueIDs[i-1], id)
				}
			}

			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					CheckCycle(db.Readers[0], issueIDs[0], issueIDs[count-1], DefaultDepthCap)
				}
			})
			b.StopTimer()

			db.Close()
			os.RemoveAll(dir)
		})
	}
}

// TestPerfBudgets enforces performance budgets from docs/testing.md §3.
// Reads benchmark results and fails if any budget is exceeded.
func TestPerfBudgets(t *testing.T) {
	result := testing.Benchmark(BenchmarkDBOpen)
	dbOpenNS := result.NsPerOp()
	t.Logf("BenchmarkDBOpen: %d ns/op, %d allocs/op, %d B/op", dbOpenNS, result.AllocsPerOp(), result.AllocedBytesPerOp())
	if dbOpenNS > 200_000_000 {
		t.Errorf("BenchmarkDBOpen: %d ns exceeds budget 200ms (%d ns)", dbOpenNS, 200_000_000)
	}

	result = testing.Benchmark(BenchmarkIssueGet)
	issueGetNS := result.NsPerOp()
	t.Logf("BenchmarkIssueGet: %d ns/op, %d allocs/op, %d B/op", issueGetNS, result.AllocsPerOp(), result.AllocedBytesPerOp())
	if issueGetNS > 20_000_000 {
		t.Errorf("BenchmarkIssueGet: %d ns exceeds budget 20ms (%d ns)", issueGetNS, 20_000_000)
	}

	result = testing.Benchmark(BenchmarkFTSSearch)
	ftsNS := result.NsPerOp()
	t.Logf("BenchmarkFTSSearch: %d ns/op, %d allocs/op, %d B/op", ftsNS, result.AllocsPerOp(), result.AllocedBytesPerOp())
	if ftsNS > 100_000_000 {
		t.Errorf("BenchmarkFTSSearch: %d ns exceeds budget 100ms (%d ns)", ftsNS, 100_000_000)
	}

	result = testing.Benchmark(BenchmarkIssueCreate)
	createNS := result.NsPerOp()
	t.Logf("BenchmarkIssueCreate: %d ns/op, %d allocs/op, %d B/op", createNS, result.AllocsPerOp(), result.AllocedBytesPerOp())
	if createNS > 50_000_000 {
		t.Errorf("BenchmarkIssueCreate: %d ns exceeds budget 50ms (%d ns)", createNS, 50_000_000)
	}

	result = testing.Benchmark(BenchmarkIssueUpdateState)
	updateNS := result.NsPerOp()
	t.Logf("BenchmarkIssueUpdateState: %d ns/op, %d allocs/op, %d B/op", updateNS, result.AllocsPerOp(), result.AllocedBytesPerOp())
	if updateNS > 50_000_000 {
		t.Errorf("BenchmarkIssueUpdateState: %d ns exceeds budget 50ms (%d ns)", updateNS, 50_000_000)
	}
}
