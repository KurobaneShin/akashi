package ingest_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
)

const cdFixtureProject = "/tmp/akashi-cap/proj"

func replayFixture(t *testing.T, fixture, project string) string {
	t.Helper()
	spoolDir := t.TempDir()
	entries, err := os.ReadDir(filepath.Join(fixture, "spool"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	for i, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(fixture, "spool", entry.Name())) //nolint:gosec // entry names come from the checked-in fixture spool
		if err != nil {
			t.Fatal(err)
		}
		var env spool.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		env.Payload = bytes.ReplaceAll(env.Payload, []byte(cdFixtureProject), []byte(project))
		env.CapturedAtNs = at.Add(time.Duration(i) * time.Millisecond).UnixNano()
		if env.Files, err = capture.Decode(env.Payload).Files(spoolDir); err != nil {
			t.Fatal(err)
		}
		if err := spool.Append(spoolDir, env); err != nil {
			t.Fatal(err)
		}
	}
	return spoolDir
}

func writeOld(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestRealSessionWithCdEditAndWrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture was captured with POSIX paths")
	}
	project := t.TempDir()
	writeOld(t, filepath.Join(project, "sub", "x.txt"), "alpha\nbeta\n")
	writeOld(t, filepath.Join(project, "edit.txt"), "one\nthree\n")
	writeOld(t, filepath.Join(project, "new.txt"), "hello")
	db := openStore(t)
	spoolDir := replayFixture(t, "testdata/claude-bash-cd-edit", project)
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{
		"Bash " + filepath.Join(project, "sub", "x.txt"): hashOf("alpha\nbeta\n"),
		"Edit " + filepath.Join(project, "edit.txt"):     hashOf("one\nthree\n"),
		"Write " + filepath.Join(project, "new.txt"):     hashOf("hello"),
	}
	got := readSetByTool(t, db)
	for key, hash := range want {
		if !bytes.Equal(got[key], hash) {
			t.Errorf("%s: hash %x, want %x", key, got[key], hash)
		}
	}
	if len(got) != len(want)+1 {
		t.Errorf("read_set %x, want the rows above plus the Read of edit.txt", got)
	}
}

func readSetByTool(t *testing.T, db *sql.DB) map[string][]byte {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "select tool || ' ' || path, content_hash from read_set")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rows.Close() })
	got := map[string][]byte{}
	for rows.Next() {
		var key string
		var hash []byte
		if err := rows.Scan(&key, &hash); err != nil {
			t.Fatal(err)
		}
		got[key] = hash
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}
