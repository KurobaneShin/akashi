package ingest_test

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/store"
)

const fixtureDir = "testdata/claude-session"

type access struct {
	tool string
	path string
}

func openStore(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "akashi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func copyFixtureSpool(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(filepath.Join(fixtureDir, "spool"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(fixtureDir, "spool", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, entry.Name()), raw, 0o600); err != nil { //nolint:gosec // entry names come from the checked-in fixture spool
			t.Fatal(err)
		}
	}
	return dst
}

func transcriptReads(t *testing.T) map[string]access {
	t.Helper()
	f, err := os.Open(filepath.Join(fixtureDir, "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	var line struct {
		Message struct {
			Content []struct {
				Type      string `json:"type"`
				ID        string `json:"id"`
				Name      string `json:"name"`
				ToolUseID string `json:"tool_use_id"`
				IsError   bool   `json:"is_error"`
				Input     struct {
					FilePath string `json:"file_path"`
					Path     string `json:"path"`
				} `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	calls := map[string]access{}
	failed := map[string]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		for _, block := range line.Message.Content {
			switch {
			case block.Type == "tool_result" && block.IsError:
				failed[block.ToolUseID] = true
			case block.Type == "tool_use" && block.Name == "Read":
				calls[block.ID] = access{block.Name, block.Input.FilePath}
			case block.Type == "tool_use" && (block.Name == "Grep" || block.Name == "Glob"):
				calls[block.ID] = access{block.Name, block.Input.Path}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	for id := range failed {
		delete(calls, id)
	}
	return calls
}

func readSet(t *testing.T, db *sql.DB) map[string]access {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "select tool_use_id, tool, path from read_set")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rows.Close() })
	got := map[string]access{}
	for rows.Next() {
		var id string
		var a access
		if err := rows.Scan(&id, &a.tool, &a.path); err != nil {
			t.Fatal(err)
		}
		got[id] = a
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReadSetMatchesTranscriptReadGrepGlob(t *testing.T) {
	db := openStore(t)
	spoolDir := copyFixtureSpool(t)

	stats, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{})
	if err != nil {
		t.Fatal(err)
	}

	want := transcriptReads(t)
	if len(want) != 4 {
		t.Fatalf("fixture transcript has %d Read/Grep/Glob calls, want 4", len(want))
	}
	got := readSet(t, db)
	if len(got) != len(want) {
		t.Fatalf("read_set %v, transcript %v", got, want)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("tool_use %s: read_set %v, transcript %v", id, got[id], w)
		}
	}
	if !reflect.DeepEqual(stats, ingest.Stats{Ingested: 8, Incomplete: map[string]int{}}) {
		t.Errorf("stats %+v, want 8 ingested", stats)
	}
	assertSpoolDrained(t, spoolDir)
}

func TestIngestIsIdempotent(t *testing.T) {
	db := openStore(t)
	for range 2 {
		if _, err := ingest.Run(t.Context(), db, copyFixtureSpool(t), ingest.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	var events, reads int
	err := db.QueryRowContext(t.Context(),
		"select (select count(*) from events), (select count(*) from read_set)").Scan(&events, &reads)
	if err != nil {
		t.Fatal(err)
	}
	if events != 8 || reads != 4 {
		t.Fatalf("events %d, read_set %d; want 8 and 4", events, reads)
	}
}

func assertSpoolDrained(t *testing.T, spoolDir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(spoolDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("spool not drained: %v", left)
	}
}

func sessionTrust(ctx context.Context, t *testing.T, db *sql.DB, session string) string {
	t.Helper()
	var trust string
	if err := db.QueryRowContext(ctx, "select writer_trust from sessions where id = ?", session).Scan(&trust); err != nil {
		t.Fatal(err)
	}
	return trust
}
