package ingest_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
)

type hookEvent struct {
	agent         string
	SessionID     string         `json:"session_id"`
	Cwd           string         `json:"cwd"`
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolUseID     string         `json:"tool_use_id"`
	ToolInput     map[string]any `json:"tool_input"`
	ToolResponse  any            `json:"tool_response,omitempty"`
}

func appendEvent(t *testing.T, spoolDir string, ev hookEvent, at time.Time) {
	t.Helper()
	payload, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	files, err := capture.Decode(payload).Files(spoolDir)
	if err != nil {
		t.Fatal(err)
	}
	env := spool.Envelope{Agent: ev.agent, CapturedAtNs: at.UnixNano(), Files: files, Payload: payload}
	if err := spool.Append(spoolDir, env); err != nil {
		t.Fatal(err)
	}
}

func TestWriterTrustExternalAfterUntrustedInput(t *testing.T) {
	cases := []struct {
		name  string
		agent string
		tools []string
		want  string
	}{
		{"local reads only", "claude", []string{"Read", "Grep", "Glob", "Bash"}, "local"},
		{"web fetch", "claude", []string{"Read", "WebFetch", "Read"}, "external"},
		{"web search", "claude", []string{"WebSearch"}, "external"},
		{"mcp tool not in the allowlist", "claude", []string{"mcp__github__get_file_contents"}, "external"},
		{"external stays after later local reads", "claude", []string{"WebFetch", "Read", "Grep"}, "external"},
		{"codex hosted web search is invisible to hooks", "codex", []string{"Bash"}, "external"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStore(t)
			spoolDir := t.TempDir()
			at := time.Now()
			for i, tool := range tc.tools {
				appendEvent(t, spoolDir, hookEvent{
					agent: tc.agent, SessionID: "s1", Cwd: "/repo", HookEventName: "PreToolUse",
					ToolName: tool, ToolUseID: "t" + string(rune('a'+i)),
					ToolInput: map[string]any{},
				}, at.Add(time.Duration(i)*time.Millisecond))
			}
			if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
				t.Fatal(err)
			}
			if got := sessionTrust(t.Context(), t, db, "s1"); got != tc.want {
				t.Fatalf("writer_trust %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReadHashFailsClosed(t *testing.T) {
	content := []byte("package p\n")
	sum := sha256.Sum256(content)
	readAt := time.Now()
	cases := []struct {
		name    string
		mtime   time.Time
		withPre bool
		want    []byte
	}{
		{"unchanged since read", readAt.Add(-time.Hour), true, sum[:]},
		{"modified after read", readAt.Add(time.Second), true, nil},
		{"modified within mtime slack of read", readAt.Add(-time.Second), true, nil},
		{"no PreToolUse to bound the read", readAt.Add(-time.Hour), false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStore(t)
			spoolDir := t.TempDir()
			file := filepath.Join(t.TempDir(), "p.go")
			if err := os.WriteFile(file, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(file, tc.mtime, tc.mtime); err != nil {
				t.Fatal(err)
			}
			read := hookEvent{
				agent: "claude", SessionID: "s1", Cwd: "/repo", ToolName: "Read", ToolUseID: "t1",
				ToolInput: map[string]any{"file_path": file},
			}
			if tc.withPre {
				read.HookEventName = "PreToolUse"
				appendEvent(t, spoolDir, read, readAt)
			}
			read.HookEventName = "PostToolUse"
			appendEvent(t, spoolDir, read, readAt.Add(time.Millisecond))
			if _, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{}); err != nil {
				t.Fatal(err)
			}
			var got []byte
			if err := db.QueryRowContext(t.Context(), "select content_hash from read_set").Scan(&got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("content_hash %x, want %x", got, tc.want)
			}
		})
	}
}

func TestMalformedEventIsRejectedNotIngested(t *testing.T) {
	db := openStore(t)
	spoolDir := t.TempDir()
	if err := spool.Append(spoolDir, spool.Envelope{Agent: "claude", CapturedAtNs: time.Now().UnixNano(), Payload: []byte("not json")}); err != nil {
		t.Fatal(err)
	}
	appendEvent(t, spoolDir, hookEvent{
		agent: "claude", SessionID: "s1", Cwd: "/repo", HookEventName: "PreToolUse", ToolName: "Read", ToolUseID: "t1",
		ToolInput: map[string]any{"file_path": "/repo/a.go"},
	}, time.Now())

	stats, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stats, ingest.Stats{Ingested: 1, Rejected: 1, Incomplete: map[string]int{}}) {
		t.Fatalf("stats %+v", stats)
	}
	rejected, err := filepath.Glob(filepath.Join(spoolDir, "rejected", "*.json"))
	if err != nil || len(rejected) != 1 {
		t.Fatalf("rejected %v, err %v", rejected, err)
	}
}

func TestMCPAllowlistDecidesFromTheRawToolName(t *testing.T) {
	allowQMD := ingest.Options{LocalMCPServers: []string{"qmd", "ai-memory"}}
	cases := []struct {
		name string
		tool string
		opts ingest.Options
		want string
	}{
		{"allowlisted server", "mcp__qmd__query", allowQMD, "local"},
		{"server with a hyphen", "mcp__ai-memory__memory_query", allowQMD, "local"},
		{"no allowlist", "mcp__qmd__query", ingest.Options{}, "external"},
		{"server outside the allowlist", "mcp__github__get_file_contents", allowQMD, "external"},
		{"prefix of an allowlisted name", "mcp__qmdx__query", allowQMD, "external"},
		{"tool name without a server separator", "mcp__qmd", allowQMD, "external"},
		{"akashi's own server", "mcp__akashi__recall", ingest.Options{}, "local"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStore(t)
			spoolDir := t.TempDir()
			appendEvent(t, spoolDir, hookEvent{
				agent: "claude", SessionID: "s1", Cwd: "/repo", HookEventName: "PostToolUse",
				ToolName: tc.tool, ToolUseID: "t1", ToolInput: map[string]any{},
			}, time.Now())
			if _, err := ingest.Run(t.Context(), db, spoolDir, tc.opts); err != nil {
				t.Fatal(err)
			}
			if got := sessionTrust(t.Context(), t, db, "s1"); got != tc.want {
				t.Fatalf("writer_trust %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEventWithoutToolUseIDIsRejectedAndCounted(t *testing.T) {
	db := openStore(t)
	spoolDir := t.TempDir()
	at := time.Now()
	for i, id := range []string{"", "t1", ""} {
		appendEvent(t, spoolDir, hookEvent{
			agent: "claude", SessionID: "s1", Cwd: "/repo", HookEventName: "PostToolUse",
			ToolName: "Grep", ToolUseID: id, ToolInput: map[string]any{"pattern": "x"},
		}, at.Add(time.Duration(i)*time.Millisecond))
	}

	stats, err := ingest.Run(t.Context(), db, spoolDir, ingest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stats, ingest.Stats{Ingested: 1, Rejected: 2, MissingToolUseID: 2, Incomplete: map[string]int{}}) {
		t.Fatalf("stats %+v, want 1 ingested, 2 rejected without tool_use_id", stats)
	}
	var events, reads int
	err = db.QueryRowContext(t.Context(),
		"select (select count(*) from events), (select count(*) from read_set)").Scan(&events, &reads)
	if err != nil || events != 1 || reads != 1 {
		t.Fatalf("events %d, read_set %d (err %v); want only the event with a tool_use_id", events, reads, err)
	}
	rejected, err := filepath.Glob(filepath.Join(spoolDir, "rejected", "*.json"))
	if err != nil || len(rejected) != 2 {
		t.Fatalf("rejected %v, err %v", rejected, err)
	}
}
