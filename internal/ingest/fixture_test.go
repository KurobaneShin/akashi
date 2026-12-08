package ingest_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestRealCodeModeSessionKeepsTheReadSetComplete(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture was captured with POSIX paths")
	}
	files := map[string]string{
		"sh.txt": "shell-content\n", "t1.txt": "text-one\n", "t2.json": "{\"k\":1}\n", "t3.txt": "l1\nl2\n",
		"t4.txt": "slice-content\n", "t5.txt": "exists\n", "e.txt": "old line\n", "r.txt": "read-tool\n",
		"b.txt": "bash-tool\n", "grep.txt": "needle\n", "sub.txt": "subagent-file\n",
	}
	for _, tc := range []struct {
		name          string
		noFileContent []string
		reason        string
	}{
		{name: "hiraishin shows no file content", noFileContent: []string{"hiraishin"}},
		{name: "hiraishin unclassified", reason: "mcp server hiraishin may show file content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			for name, content := range files {
				writeOld(t, filepath.Join(project, name), content)
			}
			db := openStore(t)
			spoolDir := replayFixture(t, "testdata/claude-repl", project)
			opts := ingest.Options{LocalMCPServers: []string{"hiraishin"}, NoFileContentMCPServers: tc.noFileContent}
			if _, err := ingest.Run(t.Context(), db, spoolDir, opts); err != nil {
				t.Fatal(err)
			}
			var reasons string
			err := db.QueryRowContext(t.Context(),
				`select coalesce(group_concat(distinct incomplete_reason), '') from events where incomplete_reason <> ''`).Scan(&reasons)
			if err != nil {
				t.Fatal(err)
			}
			if reasons != tc.reason {
				t.Fatalf("incomplete reasons %q, want %q", reasons, tc.reason)
			}
			got := readSetByTool(t, db)
			want := map[string]string{
				"Bash sh.txt": "shell-content\n", "Read t1.txt": "text-one\n", "Read t2.json": "{\"k\":1}\n",
				"Read t3.txt": "l1\nl2\n", "Read t4.txt": "slice-content\n", "Read t5.txt": "exists\n",
				"Read e.txt": "old line\n", "Edit e.txt": "new line\n", "Write w.txt": "written\n",
				"Read r.txt": "read-tool\n", "Bash b.txt": "bash-tool\n", "Read sub.txt": "subagent-file\n",
			}
			for key, content := range want {
				tool, name, _ := strings.Cut(key, " ")
				if hash := got[tool+" "+filepath.Join(project, name)]; !bytes.Equal(hash, hashOf(content)) {
					t.Errorf("%s: hash %x, want %x", key, hash, hashOf(content))
				}
			}
			if len(got) != len(want)+2 {
				t.Errorf("read_set has %d rows, want the %d above plus the Glob and Grep searches: %x", len(got), len(want), got)
			}
		})
	}
}

func TestRealGrokSessionMapsItsToolsOntoClaudeClasses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture was captured with POSIX paths")
	}
	project := t.TempDir()
	writeOld(t, filepath.Join(project, "gr.txt"), "grok-read\n")
	writeOld(t, filepath.Join(project, "gc.txt"), "grok-cat\n")
	writeOld(t, filepath.Join(project, "sub", "x.txt"), "x\n")
	db := openStore(t)
	spoolDir := replayFixture(t, "testdata/grok-session", project)
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{NoFileContentMCPServers: []string{"ai-memory"}}); err != nil {
		t.Fatal(err)
	}
	var summary string
	err := db.QueryRowContext(t.Context(), `select
  (select group_concat(distinct agent) from sessions) || '|' ||
  (select count(*) from sessions where read_set_incomplete = 1) || '|' ||
  (select group_concat(distinct tool_name) from (select tool_name from events order by tool_name))`).Scan(&summary)
	if err != nil {
		t.Fatal(err)
	}
	if want := "grok|0|Bash,Glob,Read,Write,mcp__ai-memory__memory_handoff_list"; summary != want {
		t.Fatalf("agent|incomplete sessions|tools = %s, want %s", summary, want)
	}
	got := readSetByTool(t, db)
	want := map[string][]byte{
		"Read " + filepath.Join(project, "gr.txt"):  hashOf("grok-read\n"),
		"Bash " + filepath.Join(project, "gc.txt"):  hashOf("grok-cat\n"),
		"Write " + filepath.Join(project, "gw.txt"): hashOf("written"),
		"Glob " + filepath.Join(project, "sub"):     nil,
	}
	if len(got) != len(want) {
		t.Fatalf("read_set %x, want %d rows", got, len(want))
	}
	for key, hash := range want {
		if h, ok := got[key]; !ok || !bytes.Equal(h, hash) {
			t.Errorf("%s: hash %x (present %v), want %x", key, h, ok, hash)
		}
	}
}
