package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/KurobaneShin/akashi/internal/claims"
	"github.com/KurobaneShin/akashi/internal/config"
	"github.com/KurobaneShin/akashi/internal/filelock"
	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/project"
)

const (
	toolUseIDKey = "claudecode/toolUseId"
	lockWait     = 5 * time.Second
	lockRetry    = 20 * time.Millisecond
)

var errIngestBusy = errors.New("another akashi ingest held the lock for too long; try again")

type Server struct {
	Home   string
	Mode   config.Mode
	Ingest ingest.Options
	Store  claims.Store
	Cwd    string

	projects sync.Map
}

func (s *Server) MCP() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "akashi", Version: "0.1.0"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "remember", Description: rememberDescription}, s.remember)
	mcp.AddTool(srv, &mcp.Tool{Name: "recall", Description: recallDescription, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, s.recall)
	return srv
}

func toolUseID(req *mcp.CallToolRequest) string {
	if req == nil || req.Params == nil {
		return ""
	}
	id, _ := req.Params.Meta[toolUseIDKey].(string)
	return id
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func (s *Server) syncSpool(ctx context.Context) error {
	lockPath := filepath.Join(s.Home, "ingest.lock")
	deadline := time.Now().Add(lockWait)
	for {
		lock, err := filelock.TryLock(lockPath)
		if err == nil {
			_, runErr := ingest.Run(ctx, s.Store.DB, filepath.Join(s.Home, "spool"), s.Ingest)
			return errors.Join(runErr, lock.Unlock())
		}
		if !errors.Is(err, filelock.ErrLocked) {
			return fmt.Errorf("ingest lock: %w", err)
		}
		if time.Now().After(deadline) {
			return errIngestBusy
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for ingest lock: %w", ctx.Err())
		case <-time.After(lockRetry):
		}
	}
}

func (s *Server) project(ctx context.Context, cwd string) project.Identity {
	if cached, ok := s.projects.Load(cwd); ok {
		if id, isIdentity := cached.(project.Identity); isIdentity {
			return id
		}
	}
	id := project.Resolve(ctx, cwd)
	s.projects.Store(cwd, id)
	return id
}
