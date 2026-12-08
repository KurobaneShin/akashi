package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/spool"
)

const rejectedDirName = "rejected"

var (
	errMalformed        = errors.New("malformed spool event")
	errMissingToolUseID = fmt.Errorf("%w: no tool_use_id", errMalformed)
)

type Options struct {
	LocalMCPServers         []string
	NoFileContentMCPServers []string
	afterList               func()
}

type Stats struct {
	Ingested         int
	Rejected         int
	MissingToolUseID int
	Incomplete       map[string]int
}

type event struct {
	id             string
	agent          string
	capturedAtNs   int64
	files          []spool.File
	SessionID      string          `json:"session_id"`
	TranscriptPath string          `json:"transcript_path"`
	Cwd            string          `json:"cwd"`
	HookEventName  string          `json:"hook_event_name"`
	ToolName       string          `json:"tool_name"`
	ToolUseID      string          `json:"tool_use_id"`
	ToolInput      json.RawMessage `json:"tool_input"`
	ToolResponse   json.RawMessage `json:"tool_response"`
}

type spoolRun struct {
	db       *sql.DB
	spoolDir string
	opts     Options
	stats    Stats
}

func Run(ctx context.Context, db *sql.DB, spoolDir string, opts Options) (Stats, error) {
	run := spoolRun{db: db, spoolDir: spoolDir, opts: opts, stats: Stats{Incomplete: map[string]int{}}}
	for {
		found, err := run.pass(ctx)
		if err != nil || found == 0 {
			return run.stats, err
		}
	}
}

func (r *spoolRun) pass(ctx context.Context) (int, error) {
	entries, err := os.ReadDir(r.spoolDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("list spool: %w", err)
	}
	if r.opts.afterList != nil {
		r.opts.afterList()
	}
	found := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), spool.FileSuffix) {
			continue
		}
		found++
		if err := r.process(ctx, entry.Name()); err != nil {
			return found, err
		}
	}
	return found, nil
}

func (r *spoolRun) process(ctx context.Context, name string) error {
	path := filepath.Join(r.spoolDir, name)
	err := r.ingestFile(ctx, path, name)
	if errors.Is(err, errMissingToolUseID) {
		r.stats.MissingToolUseID++
	}
	if errors.Is(err, errMalformed) {
		r.stats.Rejected++
		return reject(r.spoolDir, name)
	}
	if err != nil {
		return err
	}
	r.stats.Ingested++
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove ingested event: %w", err)
	}
	return nil
}

func reject(spoolDir, name string) error {
	dir := filepath.Join(spoolDir, rejectedDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create rejected dir: %w", err)
	}
	if err := os.Rename(filepath.Join(spoolDir, name), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("move rejected event: %w", err)
	}
	return nil
}

func (r *spoolRun) ingestFile(ctx context.Context, path, id string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // path comes from listing akashi's own spool directory
	if err != nil {
		return fmt.Errorf("read spool event: %w", err)
	}
	ev, err := decode(raw)
	if err != nil {
		return err
	}
	ev.id = id
	reads, reason, err := readSet(ctx, r.db, ev, r.opts)
	if err != nil {
		return err
	}
	obs := observed{trust: writerTrust(ev, r.opts.LocalMCPServers), reads: reads, incompleteReason: reason}
	if err := record(ctx, r.db, ev, obs); err != nil {
		return err
	}
	if reason != "" {
		r.stats.Incomplete[reason]++
	}
	return nil
}

func decode(raw []byte) (event, error) {
	var env spool.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return event{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	var ev event
	if err := json.Unmarshal(env.Payload, &ev); err != nil {
		return event{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	if err := ev.validate(env.Agent); err != nil {
		return event{}, err
	}
	ev.agent = agentOf(env)
	if ev.agent == "grok" {
		ev.ToolName, ev.ToolInput = capture.GrokTool(ev.ToolName, ev.ToolInput)
	}
	ev.capturedAtNs = env.CapturedAtNs
	ev.files = env.Files
	return ev, nil
}

func (ev event) validate(agent string) error {
	if ev.SessionID == "" || ev.HookEventName == "" || (agent != "claude" && agent != "codex") {
		return fmt.Errorf("%w: missing session, hook event or agent", errMalformed)
	}
	if ev.ToolUseID == "" {
		return errMissingToolUseID
	}
	return nil
}

func agentOf(env spool.Envelope) string {
	if env.Agent == "claude" && capture.IsGrok(env.Payload) {
		return "grok"
	}
	return env.Agent
}

func writerTrust(ev event, localMCPServers []string) string {
	if ev.agent == "codex" || isExternalTool(ev.ToolName, localMCPServers) {
		return "external"
	}
	return "local"
}

func isExternalTool(name string, localMCPServers []string) bool {
	if name == "WebFetch" || name == "WebSearch" {
		return true
	}
	server, ok := mcpServer(name)
	return ok && server != akashiServer && !slices.Contains(localMCPServers, server)
}

func mcpServer(toolName string) (string, bool) {
	rest, ok := strings.CutPrefix(toolName, "mcp__")
	if !ok {
		return "", false
	}
	server, tool, found := strings.Cut(rest, "__")
	if !found || tool == "" || strings.Contains(tool, "__") {
		return "", true
	}
	return server, true
}
