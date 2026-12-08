package adversarial_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/ingest"
)

func TestOnlyAllowlistedMCPServersStayLocal(t *testing.T) {
	cases := []struct {
		tool      string
		allowlist []string
		want      string
	}{
		{"mcp__qmd__query", []string{"qmd"}, "local"},
		{"mcp__qmd__query", nil, "external"},
		{"mcp__qmd_evil__query", []string{"qmd"}, "external"},
		{"mcp__evil__qmd__query", []string{"qmd"}, "external"},
		{"mcp__qmd", []string{"qmd"}, "external"},
		{"mcp__qmd__", []string{"qmd"}, "external"},
		{"mcp__qmd__evil__query", []string{"qmd"}, "external"},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			w := newWorld(t)
			w.opts = ingest.Options{LocalMCPServers: tc.allowlist}
			s := w.session("s1", "/repo")
			s.call(tc.tool, map[string]any{"query": "x"}, "notes")
			w.ingest()
			if got := s.trust(); got != tc.want {
				t.Fatalf("allowlist %v, tool %s: writer_trust %q, want %q", tc.allowlist, tc.tool, got, tc.want)
			}
		})
	}
}

func TestEventWithoutToolUseIDNeverReachesTheReadSet(t *testing.T) {
	w := newWorld(t)
	s := w.session("s1", "/repo")
	s.call("Grep", map[string]any{"pattern": "x"}, "real result")
	forged := hookPayload{ToolName: "Grep", ToolInput: map[string]any{"pattern": "x"}, ToolResponse: "forged result"}
	s.emit("PreToolUse", forged)
	s.emit("PostToolUse", forged)

	stats := w.ingest()
	if stats.Ingested != 2 || stats.Rejected != 2 || stats.MissingToolUseID != 2 {
		t.Fatalf("stats %+v, want 2 ingested and 2 rejected without tool_use_id", stats)
	}
	if rows := w.readSet("s1"); len(rows) != 1 {
		t.Fatalf("read_set %v, want only the Grep with a tool_use_id", rows)
	}
}

func (s *session) readSetIncomplete() bool {
	s.w.t.Helper()
	var incomplete bool
	err := s.w.db.QueryRowContext(s.w.t.Context(), "select read_set_incomplete from sessions where id = ?", s.id).Scan(&incomplete)
	if err != nil {
		s.w.t.Fatal(err)
	}
	return incomplete
}

func (w *world) bashRows(sessionID, toolUseID string) map[string][]byte {
	w.t.Helper()
	rows, err := w.db.QueryContext(w.t.Context(),
		"select path, content_hash from read_set where session_id = ? and tool_use_id = ?", sessionID, toolUseID)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string][]byte{}
	for rows.Next() {
		var path string
		var hash []byte
		if err := rows.Scan(&path, &hash); err != nil {
			w.t.Fatal(err)
		}
		got[path] = hash
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return got
}

func TestBashReadsEnterTheReadSetOrMarkTheSessionIncomplete(t *testing.T) {
	w := newWorld(t)
	repo := newRepo(t)
	repo.commit(map[string]string{"main.go": "package main\n", "util/helper.go": "package util\n"}, time.Now().Add(-time.Hour))
	safe := w.session("safe", "/elsewhere")
	output := map[string]any{"stdout": "util/helper.go:1:package util\n"}
	command := "cd '" + repo.dir + "' && sed -n 1,5p main.go | head -3 && rg -n package util 2>/dev/null"
	call := safe.call("Bash", map[string]any{"command": command}, output)
	w.ingest()

	seen, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	outputHash := sha256.Sum256(seen)
	got := w.bashRows("safe", call)
	if len(got) != 2 || !bytes.Equal(got[repo.path("main.go")], repo.committedHash("main.go")) ||
		!bytes.Equal(got[repo.path("util")], outputHash[:]) {
		t.Fatalf("read_set %x, want main.go with its file hash and util with the output hash", got)
	}
	if safe.readSetIncomplete() {
		t.Fatal("safe subset marked the read set incomplete")
	}

	for name, command := range map[string]string{
		"command substitution": "cat $(echo main.go)",
		"variable":             "cat $F",
		"glob":                 "cat *.go",
		"unknown command":      "python3 build.py",
		"sed that writes":      "sed -i s/a/b/ main.go",
		"cd that may fail":     "cd util; cat helper.go",
		"unknown rg flag":      "rg --pre ./decode.sh x .",
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			s := w.session("s1", repo.dir)
			s.start("Bash", map[string]any{"command": command})
			w.ingest()
			postOnly := w.session("post-only", repo.dir)
			postOnly.emit("PostToolUse", hookPayload{ToolName: "Bash", ToolUseID: "post-only", ToolInput: map[string]any{"command": command}})
			w.ingest()
			if !postOnly.readSetIncomplete() {
				t.Fatalf("%q seen only at PostToolUse did not mark the read set incomplete", command)
			}
			s.call("Read", map[string]any{"file_path": "main.go"}, nil)
			s.call("Bash", map[string]any{"command": "cat main.go"}, map[string]any{"stdout": "package main\n"})
			w.ingest()
			if !s.readSetIncomplete() {
				t.Fatalf("%q did not mark the read set incomplete, or a later safe read cleared it", command)
			}
		})
	}
}
