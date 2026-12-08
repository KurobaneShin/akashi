package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/KurobaneShin/akashi/internal/store"
)

const v1Rows = `
insert into sessions (id, agent, project, read_set_incomplete, first_seen_ns, last_seen_ns) values ('s1', 'claude', '/repo', 1, 1, 2);
insert into events (id, session_id, hook_event, tool_name, tool_use_id, cwd, captured_at_ns) values ('e1', 's1', 'PostToolUse', 'Read', 't1', '/repo', 2);
insert into read_set (session_id, tool_use_id, tool, path, kind, content_hash) values ('s1', 't1', 'Read', '/repo/a.go', 'file', x'00');`

func v1Database(t *testing.T, schemaFile, extra string) string {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join("testdata", schemaFile)) //nolint:gosec // fixed testdata names
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "akashi.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(t.Context(), string(schema)+v1Rows+extra+"pragma user_version = 1;"); err != nil {
		t.Fatal(err)
	}
	return path
}

func scalar(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	var v string
	if err := db.QueryRowContext(t.Context(), query).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

func TestMigrationKeepsCaptureDataFromEitherV1(t *testing.T) {
	for _, schemaFile := range []string{"schema_v1_main.sql", "schema_v1_m2.sql"} {
		t.Run(schemaFile, func(t *testing.T) {
			db, err := store.Open(t.Context(), v1Database(t, schemaFile, ""))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			got := scalar(t, db, `select (select user_version from pragma_user_version) || '|' ||
  (select read_set_incomplete from sessions where id = 's1') || '|' ||
  (select count(*) from events where session_id = 's1' and incomplete_reason = 'incomplete before schema v2') || '|' ||
  (select count(*) from read_set where session_id = 's1') || '|' ||
  (select count(*) from claim_text) || '|' || (select count(*) from recall_log)`)
			if got != "2|1|1|1|0|0" {
				t.Fatalf("version|incomplete|events|reads|claim_text|recall_log = %s, want 2|1|1|1|0|0", got)
			}
			if _, err := db.ExecContext(t.Context(),
				`insert into sessions (id, agent, project, first_seen_ns, last_seen_ns) values ('g1', 'grok', '/repo', 1, 1)`); err != nil {
				t.Fatalf("grok session after migration: %v", err)
			}
			if _, err := db.ExecContext(t.Context(),
				`insert into events (id, session_id, hook_event, captured_at_ns) values ('e2', 'missing', 'PreToolUse', 1)`); err == nil {
				t.Fatal("foreign keys are off after migration")
			}
		})
	}
}

func TestMigrationRefusesToDropV1Claims(t *testing.T) {
	path := v1Database(t, "schema_v1_main.sql", `
insert into claims (id, project, session_id, trust_level, claim_kind, body, produced_by, writer_trust, store_kind, external_ref, valid_at_ns, created_at_ns)
values ('c1', '/repo', 's1', 3, 'local', 'x', 'claude', 'local', 'markdown', 'c1.md', 1, 1);`)
	if db, err := store.Open(t.Context(), path); err == nil {
		_ = db.Close()
		t.Fatal("migration dropped a v1 claim")
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	if got := scalar(t, raw, "select (select user_version from pragma_user_version) || '|' || (select count(*) from claims)"); got != "1|1" {
		t.Fatalf("version|claims after refused migration = %s, want 1|1", got)
	}
}
