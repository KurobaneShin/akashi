package ingest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/shellread"
	"github.com/KurobaneShin/akashi/internal/spool"
)

const mtimeSlack = 2 * time.Second

type readEntry struct {
	path        string
	query       *string
	contentHash []byte
}

func (e readEntry) kind() string {
	if e.query == nil {
		return "file"
	}
	return "search"
}

type toolInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Path         string `json:"path"`
	Command      string `json:"command"`
	Content      string `json:"content"`
}

func (in toolInput) target() string {
	if in.FilePath != "" {
		return in.FilePath
	}
	return in.NotebookPath
}

func fileReadEntry(ctx context.Context, db *sql.DB, ev event) (readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil || in.target() == "" {
		return readEntry{}, fmt.Errorf("%w: %s without a path", errMalformed, ev.ToolName)
	}
	path := capture.Absolute(ev.Cwd, in.target())
	pre, err := preToolUse(ctx, db, ev)
	if err != nil || pre == nil {
		return readEntry{path: path}, err
	}
	return readEntry{path: path, contentHash: hookHash(ev.files, path, &pre.at)}, nil
}

func searchEntry(ev event) (readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil {
		return readEntry{}, fmt.Errorf("%w: %s input: %w", errMalformed, ev.ToolName, err)
	}
	root := ev.Cwd
	if in.Path != "" {
		root = capture.Absolute(ev.Cwd, in.Path)
	}
	query := string(ev.ToolInput)
	return readEntry{path: root, query: &query, contentHash: responseHash(ev.ToolName, ev.ToolResponse)}, nil
}

type searchResult struct {
	Filenames []string `json:"filenames"`
	Content   string   `json:"content"`
	NumFiles  *int     `json:"numFiles"`
}

type shellOutput struct {
	Stdout *string `json:"stdout"`
	Stderr string  `json:"stderr"`
}

func responseHash(toolName string, response json.RawMessage) []byte {
	var projection any
	if toolName == "Bash" {
		var out shellOutput
		if json.Unmarshal(response, &out) != nil || out.Stdout == nil {
			return nil
		}
		projection = out
	} else {
		var out searchResult
		if json.Unmarshal(response, &out) != nil || out.NumFiles == nil {
			return nil
		}
		projection = out
	}
	canonical, err := json.Marshal(projection)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(canonical)
	return sum[:]
}

func bashReason(analysis shellread.Result) string {
	if !analysis.Incomplete {
		return ""
	}
	return "bash: " + analysis.Reason
}

func bashEntries(ctx context.Context, db *sql.DB, ev event) ([]readEntry, string, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil {
		return nil, "", fmt.Errorf("%w: Bash input: %w", errMalformed, err)
	}
	if ev.HookEventName != "PostToolUse" {
		return nil, bashReason(shellread.Analyze(in.Command, ev.Cwd)), nil
	}
	pre, err := preToolUse(ctx, db, ev)
	if err != nil {
		return nil, "", err
	}
	if pre == nil {
		return nil, "bash: PostToolUse without PreToolUse", nil
	}
	analysis := shellread.Analyze(in.Command, pre.cwd)
	seen := responseHash(ev.ToolName, ev.ToolResponse)
	query := string(ev.ToolInput)
	entries := make([]readEntry, 0, len(analysis.Reads))
	for _, read := range analysis.Reads {
		if read.Listing || isDir(ev.files, read.Path) {
			entries = append(entries, readEntry{path: read.Path, query: &query, contentHash: seen})
			continue
		}
		entries = append(entries, readEntry{path: read.Path, contentHash: hookHash(ev.files, read.Path, &pre.at)})
	}
	return entries, bashReason(analysis), nil
}

func isDir(files []spool.File, path string) bool {
	return slices.ContainsFunc(files, func(f spool.File) bool { return f.Path == path && f.Dir })
}

func hookHash(files []spool.File, path string, readNotBefore *time.Time) []byte {
	if readNotBefore == nil {
		return nil
	}
	for _, f := range files {
		if f.Path != path {
			continue
		}
		if f.Dir || len(f.SHA256) != sha256.Size || !time.Unix(0, f.MtimeNs).Before(readNotBefore.Add(-mtimeSlack)) {
			return nil
		}
		return f.SHA256
	}
	return nil
}

type preToolUseEvent struct {
	at  time.Time
	cwd string
}

func preToolUse(ctx context.Context, db *sql.DB, ev event) (*preToolUseEvent, error) {
	var ns int64
	var cwd string
	err := db.QueryRowContext(ctx,
		`select captured_at_ns, cwd from events where session_id = ? and tool_use_id = ? and hook_event = 'PreToolUse'`,
		ev.SessionID, ev.ToolUseID).Scan(&ns, &cwd)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find PreToolUse: %w", err)
	}
	return &preToolUseEvent{at: time.Unix(0, ns), cwd: cwd}, nil
}
