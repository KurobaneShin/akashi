package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/KurobaneShin/akashi/internal/spool"
)

const rejectedDirName = "rejected"

var errMalformed = errors.New("malformed spool event")

type Stats struct {
	Ingested int
	Rejected int
}

type event struct {
	id             string
	agent          string
	capturedAtNs   int64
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
	stats    Stats
}

func Run(ctx context.Context, db *sql.DB, spoolDir string) (Stats, error) {
	run := spoolRun{db: db, spoolDir: spoolDir}
	entries, err := os.ReadDir(spoolDir)
	if errors.Is(err, os.ErrNotExist) {
		return run.stats, nil
	}
	if err != nil {
		return run.stats, fmt.Errorf("list spool: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), spool.FileSuffix) {
			continue
		}
		if err := run.process(ctx, entry.Name()); err != nil {
			return run.stats, err
		}
	}
	return run.stats, nil
}

func (r *spoolRun) process(ctx context.Context, name string) error {
	path := filepath.Join(r.spoolDir, name)
	err := ingestFile(ctx, r.db, path, name)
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

func ingestFile(ctx context.Context, db *sql.DB, path, id string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // path comes from listing akashi's own spool directory
	if err != nil {
		return fmt.Errorf("read spool event: %w", err)
	}
	ev, err := decode(raw)
	if err != nil {
		return err
	}
	ev.id = id
	entry, err := readSetEntry(ctx, db, ev)
	if err != nil {
		return err
	}
	return record(ctx, db, ev, entry)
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
	if ev.SessionID == "" || ev.HookEventName == "" || (env.Agent != "claude" && env.Agent != "codex") {
		return event{}, fmt.Errorf("%w: missing session, hook event or agent", errMalformed)
	}
	ev.agent = env.Agent
	ev.capturedAtNs = env.CapturedAtNs
	return ev, nil
}

func writerTrust(ev event) string {
	if ev.agent == "codex" || isExternalTool(ev.ToolName) {
		return "external"
	}
	return "local"
}

func isExternalTool(name string) bool {
	return name == "WebFetch" || name == "WebSearch" || strings.HasPrefix(name, "mcp__")
}
