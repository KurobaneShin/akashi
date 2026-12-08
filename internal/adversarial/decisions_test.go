package adversarial_test

import (
	"testing"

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
