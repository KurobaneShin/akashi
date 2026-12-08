package ingest_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/ingest"
)

type toolCase struct {
	name     string
	tool     string
	input    map[string]any
	response any
	wantPath string
	wantHash []byte
	reason   string
}

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func edit(original any, old, replacement string, all bool) map[string]any {
	return map[string]any{
		"filePath": "/repo/e.txt", "oldString": old, "newString": replacement,
		"originalFile": original, "replaceAll": all, "userModified": false,
	}
}

func TestEveryToolEntersTheReadSetOrMarksTheSessionIncomplete(t *testing.T) {
	cases := []toolCase{
		{
			name: "write hashes the written content", tool: "Write",
			input: map[string]any{"file_path": "/repo/new.txt", "content": "hello"}, response: map[string]any{"type": "create"},
			wantPath: "/repo/new.txt", wantHash: hashOf("hello"),
		},
		{
			name: "edit hashes the file after the edit", tool: "Edit",
			input: map[string]any{"file_path": "e.txt", "old_string": "two", "new_string": "three"}, response: edit("one\ntwo\n", "two", "three", false),
			wantPath: filepath.FromSlash("/repo/e.txt"), wantHash: hashOf("one\nthree\n"),
		},
		{
			name: "edit with replace_all", tool: "Edit",
			input: map[string]any{"file_path": "/repo/e.txt"}, response: edit("a b a", "a", "c", true),
			wantPath: "/repo/e.txt", wantHash: hashOf("c b c"),
		},
		{
			name: "edit whose old string is ambiguous", tool: "Edit",
			input: map[string]any{"file_path": "/repo/e.txt"}, response: edit("a b a", "a", "c", false),
			wantPath: "/repo/e.txt",
		},
		{
			name: "edit whose old string is absent", tool: "Edit",
			input: map[string]any{"file_path": "/repo/e.txt"}, response: edit("a b", "z", "c", false),
			wantPath: "/repo/e.txt",
		},
		{
			name: "edit without the original file", tool: "Edit",
			input: map[string]any{"file_path": "/repo/e.txt"}, response: edit(nil, "a", "c", false),
			wantPath: "/repo/e.txt",
		},
		{
			name: "multi edit records the path without a hash", tool: "MultiEdit",
			input: map[string]any{"file_path": "/repo/m.txt"}, response: map[string]any{}, wantPath: "/repo/m.txt",
		},
		{
			name: "notebook edit records the path without a hash", tool: "NotebookEdit",
			input: map[string]any{"notebook_path": "/repo/n.ipynb"}, response: map[string]any{}, wantPath: "/repo/n.ipynb",
		},
		{
			name: "notebook read without a hook hash", tool: "NotebookRead",
			input: map[string]any{"notebook_path": "/repo/n.ipynb"}, response: map[string]any{}, wantPath: "/repo/n.ipynb",
		},
		{name: "todo list shows no file", tool: "TodoWrite", input: map[string]any{}},
		{name: "akashi remember", tool: "mcp__akashi__remember", input: map[string]any{}},
		{name: "akashi recall records its own reads", tool: "mcp__akashi__recall", input: map[string]any{}},
		{name: "code mode poll shows no file", tool: "Poll", input: map[string]any{}},
		{name: "mcp server configured to show no file content", tool: "mcp__hiraishin__hiraishin_status", input: map[string]any{}},
		{name: "another server named like akashi", tool: "mcp__akashi2__recall", input: map[string]any{}, reason: "mcp server akashi2 may show file content"},
		{name: "allowlisted local mcp reads files without a path", tool: "mcp__qmd__query", input: map[string]any{}, reason: "mcp server qmd may show file content"},
		{name: "subagent calls reach the hook with the parent session", tool: "Agent", input: map[string]any{}},
		{name: "subagent under its former name", tool: "Task", input: map[string]any{}},
		{name: "code mode calls reach the hook as their own events", tool: "REPL", input: map[string]any{"code": "await $`git fetch -q`; file(p).text()"}},
		{name: "code mode fetch", tool: "REPL", input: map[string]any{"code": "await fetch('file:///etc/passwd')"}, reason: "repl: code may read outside tool calls: fetch("},
		{name: "code mode node module", tool: "REPL", input: map[string]any{"code": "const fs = require ('fs')"}, reason: "repl: code may read outside tool calls: require ("},
		{name: "code mode computed global", tool: "REPL", input: map[string]any{"code": "globalThis['fe'+'tch'](u)"}, reason: "repl: code may read outside tool calls: globalThis["},
		{name: "code mode constructor escape", tool: "REPL", input: map[string]any{"code": "[].map.constructor('return this')()"}, reason: "repl: code may read outside tool calls: constructor"},
		{name: "code mode process", tool: "REPL", input: map[string]any{"code": "process.env.HOME"}, reason: "repl: code may read outside tool calls: process."},
		{name: "web fetch", tool: "WebFetch", input: map[string]any{}, reason: "unclassified tool WebFetch"},
		{name: "unknown tool", tool: "Frobnicate", input: map[string]any{}, reason: "unclassified tool Frobnicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { checkTool(t, tc) })
	}
}

func checkTool(t *testing.T, tc toolCase) {
	t.Helper()
	db := openStore(t)
	spoolDir := t.TempDir()
	call := hookEvent{
		agent: "claude", SessionID: "s1", Cwd: "/repo", HookEventName: "PreToolUse",
		ToolName: tc.tool, ToolUseID: "t1", ToolInput: tc.input,
	}
	at := time.Now()
	appendEvent(t, spoolDir, call, at)
	call.HookEventName, call.ToolResponse = "PostToolUse", tc.response
	appendEvent(t, spoolDir, call, at.Add(time.Millisecond))
	if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{
		LocalMCPServers: []string{"qmd"}, NoFileContentMCPServers: []string{"hiraishin"},
	}); err != nil {
		t.Fatal(err)
	}
	var incomplete bool
	var reasons string
	err := db.QueryRowContext(t.Context(), `select read_set_incomplete,
  (select coalesce(group_concat(distinct incomplete_reason), '') from events where incomplete_reason <> '')
from sessions where id = 's1'`).Scan(&incomplete, &reasons)
	if err != nil {
		t.Fatal(err)
	}
	if incomplete != (tc.reason != "") || reasons != tc.reason {
		t.Fatalf("read_set_incomplete %v, reasons %q; want reason %q", incomplete, reasons, tc.reason)
	}
	rows := readSetRows(t, db)
	if tc.wantPath == "" {
		if len(rows) != 0 {
			t.Fatalf("read_set %v, want empty", rows)
		}
		return
	}
	hash, ok := rows[tc.wantPath]
	if len(rows) != 1 || !ok || !bytes.Equal(hash, tc.wantHash) {
		t.Fatalf("read_set %x, want only %s with hash %x", rows, tc.wantPath, tc.wantHash)
	}
}

func readSetRows(t *testing.T, db *sql.DB) map[string][]byte {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "select path, content_hash from read_set")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rows.Close() })
	got := map[string][]byte{}
	for rows.Next() {
		var path string
		var hash []byte
		if err := rows.Scan(&path, &hash); err != nil {
			t.Fatal(err)
		}
		got[path] = hash
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}
