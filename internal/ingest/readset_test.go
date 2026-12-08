package ingest_test

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/ingest"
)

func searchHash(t *testing.T, tool string, response map[string]any) []byte {
	t.Helper()
	db := openStore(t)
	spoolDir := t.TempDir()
	appendEvent(t, spoolDir, hookEvent{
		agent: "claude", SessionID: "s1", Cwd: "/repo", HookEventName: "PostToolUse", ToolName: tool, ToolUseID: "t1",
		ToolInput: map[string]any{"pattern": "Validate"}, ToolResponse: response,
	}, time.Now())
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
		t.Fatal(err)
	}
	var got []byte
	if err := db.QueryRowContext(t.Context(), "select content_hash from read_set").Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSearchHashIgnoresVolatileResponseFields(t *testing.T) {
	glob := func(ms int, files ...string) map[string]any {
		return map[string]any{"filenames": files, "durationMs": ms, "numFiles": len(files), "truncated": false}
	}
	grep := func(ms int, content string) map[string]any {
		return map[string]any{"mode": "content", "filenames": []string{}, "numFiles": 0, "content": content, "numLines": 1, "durationMs": ms}
	}
	cases := []struct {
		name     string
		tool     string
		a, b     map[string]any
		sameHash bool
	}{
		{"glob, different duration", "Glob", glob(5, "a.go"), glob(97, "a.go"), true},
		{"glob, different files", "Glob", glob(5, "a.go"), glob(5, "b.go"), false},
		{"grep, different duration", "Grep", grep(3, "a.go:1:x"), grep(40, "a.go:1:x"), true},
		{"grep, different matches", "Grep", grep(3, "a.go:1:x"), grep(3, "a.go:2:x"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, b := searchHash(t, tc.tool, tc.a), searchHash(t, tc.tool, tc.b)
			if a == nil || b == nil {
				t.Fatalf("hash missing: %x, %x", a, b)
			}
			if bytes.Equal(a, b) != tc.sameHash {
				t.Fatalf("hashes %x and %x, want equal=%v", a, b, tc.sameHash)
			}
		})
	}
}

func TestSearchHashIsNullForAnUnknownResponseShape(t *testing.T) {
	if got := searchHash(t, "Grep", map[string]any{"durationMs": 4}); got != nil {
		t.Fatalf("content_hash %x for a response without results, want NULL", got)
	}
}

func TestFileReadAndListingOfTheSamePathKeepBothEntries(t *testing.T) {
	db := openStore(t)
	spoolDir := t.TempDir()
	dir := t.TempDir()
	content := []byte("package a\n")
	file := filepath.Join(dir, "a")
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	call := hookEvent{
		agent: "claude", SessionID: "s1", Cwd: dir, HookEventName: "PreToolUse", ToolName: "Bash", ToolUseID: "t1",
		ToolInput: map[string]any{"command": "cat a && ls a"},
	}
	at := time.Now()
	appendEvent(t, spoolDir, call, at)
	call.HookEventName = "PostToolUse"
	call.ToolResponse = map[string]any{"stdout": "package a\na\n", "stderr": ""}
	appendEvent(t, spoolDir, call, at.Add(time.Millisecond))
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
		t.Fatal(err)
	}
	var fileHash, listingHash []byte
	err := db.QueryRowContext(t.Context(), `select
  (select content_hash from read_set where path = ?1 and query is null),
  (select content_hash from read_set where path = ?1 and query is not null)`, file).Scan(&fileHash, &listingHash)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(content); !bytes.Equal(fileHash, sum[:]) {
		t.Fatalf("file entry hash %x, want %x", fileHash, sum)
	}
	if listingHash == nil {
		t.Fatal("listing entry missing or without the output hash")
	}
}

func TestBashWithoutPreToolUseMarksTheSessionIncomplete(t *testing.T) {
	db := openStore(t)
	spoolDir := t.TempDir()
	appendEvent(t, spoolDir, hookEvent{
		agent: "claude", SessionID: "s1", Cwd: "/repo/sub", HookEventName: "PostToolUse", ToolName: "Bash", ToolUseID: "t1",
		ToolInput: map[string]any{"command": "cd sub && cat x"}, ToolResponse: map[string]any{"stdout": "x\n"},
	}, time.Now())
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
		t.Fatal(err)
	}
	var incomplete bool
	var reads int
	err := db.QueryRowContext(t.Context(),
		"select read_set_incomplete, (select count(*) from read_set) from sessions where id = 's1'").Scan(&incomplete, &reads)
	if err != nil {
		t.Fatal(err)
	}
	if !incomplete || reads != 0 {
		t.Fatalf("read_set_incomplete %v with %d read(s); want incomplete and no guessed paths", incomplete, reads)
	}
}
