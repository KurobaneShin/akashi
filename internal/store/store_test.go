package store_test

import (
	"path/filepath"
	"testing"

	"github.com/KurobaneShin/akashi/internal/store"
)

func TestOpenIsIdempotentAndUsesWAL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "akashi.db")
	for range 2 {
		db, err := store.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		var mode string
		if err := db.QueryRowContext(t.Context(), "pragma journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if mode != "wal" {
			t.Fatalf("journal_mode %q, want wal", mode)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAgentSessionCannotWriteLevelOneClaim(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "akashi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `
insert into sessions (id, agent, project, first_seen_ns, last_seen_ns) values ('s1', 'claude', '/repo', 1, 1);
insert into claims (id, project, session_id, trust_level, claim_kind, body, produced_by, writer_trust,
  store_kind, external_ref, valid_at_ns, created_at_ns)
values ('c1', '/repo', 's1', 1, 'local', 'tests pass', 'claude', 'local', 'markdown', 'c1.md', 1, 1)`)
	if err == nil {
		t.Fatal("level 1 claim from an agent session was accepted")
	}
}
