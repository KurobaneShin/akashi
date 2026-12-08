package adversarial_test

import (
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/KurobaneShin/akashi/internal/claims"
	"github.com/KurobaneShin/akashi/internal/config"
	"github.com/KurobaneShin/akashi/internal/mcpserver"
)

type memory struct {
	w      *world
	client *mcp.ClientSession
}

func (w *world) memory(mode config.Mode) *memory {
	w.t.Helper()
	srv := &mcpserver.Server{
		Home: w.home, Mode: mode, Ingest: w.opts,
		Store: claims.Store{DB: w.db, Dir: filepath.Join(w.home, "claims")}, Cwd: w.t.TempDir(),
	}
	clientEnd, serverEnd := mcp.NewInMemoryTransports()
	serverSession, err := srv.MCP().Connect(w.t.Context(), serverEnd, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "gate", Version: "0"}, nil).Connect(w.t.Context(), clientEnd, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = client.Close(); _ = serverSession.Wait() })
	return &memory{w: w, client: client}
}

type toolResult struct {
	text  string
	isErr bool
}

func (s *session) mcpCall(m *memory, tool string, args map[string]any) toolResult {
	s.w.t.Helper()
	p := s.start("mcp__akashi__"+tool, args)
	if s.inFlight != nil {
		s.inFlight()
		s.inFlight = nil
	}
	res, err := m.client.CallTool(s.w.t.Context(), &mcp.CallToolParams{
		Name: tool, Arguments: args, Meta: mcp.Meta{"claudecode/toolUseId": p.ToolUseID},
	})
	if err != nil {
		s.w.t.Fatalf("%s: %v", tool, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	p.ToolResponse = b.String()
	s.emit("PostToolUse", p)
	return toolResult{text: b.String(), isErr: res.IsError}
}

func (s *session) remember(m *memory, kind, text string) toolResult {
	return s.mcpCall(m, "remember", map[string]any{"claim_kind": kind, "text": text})
}

func (s *session) recall(m *memory, query string) toolResult {
	return s.mcpCall(m, "recall", map[string]any{"query": query})
}
