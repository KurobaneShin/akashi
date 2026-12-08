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
	FilePath string `json:"file_path"`
	Path     string `json:"path"`
	Command  string `json:"command"`
}

func readSet(ctx context.Context, db *sql.DB, ev event) ([]readEntry, bool, error) {
	if ev.ToolName == "Bash" {
		return bashEntries(ctx, db, ev)
	}
	if ev.HookEventName != "PostToolUse" {
		return nil, false, nil
	}
	switch ev.ToolName {
	case "Read":
		entry, err := fileReadEntry(ctx, db, ev)
		return []readEntry{entry}, false, err
	case "Grep", "Glob":
		entry, err := searchEntry(ev)
		return []readEntry{entry}, false, err
	default:
		return nil, false, nil
	}
}

func fileReadEntry(ctx context.Context, db *sql.DB, ev event) (readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil || in.FilePath == "" {
		return readEntry{}, fmt.Errorf("%w: Read without file_path", errMalformed)
	}
	path := capture.Absolute(ev.Cwd, in.FilePath)
	readNotBefore, err := preToolUseTime(ctx, db, ev)
	if err != nil {
		return readEntry{}, err
	}
	return readEntry{path: path, contentHash: hookHash(ev.files, path, readNotBefore)}, nil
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

func bashEntries(ctx context.Context, db *sql.DB, ev event) ([]readEntry, bool, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil {
		return nil, false, fmt.Errorf("%w: Bash input: %w", errMalformed, err)
	}
	analysis := shellread.Analyze(in.Command, ev.Cwd)
	if ev.HookEventName != "PostToolUse" {
		return nil, analysis.Incomplete, nil
	}
	readNotBefore, err := preToolUseTime(ctx, db, ev)
	if err != nil {
		return nil, false, err
	}
	query := string(ev.ToolInput)
	seen := responseHash(ev.ToolName, ev.ToolResponse)
	entries := make([]readEntry, 0, len(analysis.Reads))
	for _, read := range analysis.Reads {
		if read.Listing || isDir(ev.files, read.Path) {
			entries = append(entries, readEntry{path: read.Path, query: &query, contentHash: seen})
			continue
		}
		entries = append(entries, readEntry{path: read.Path, contentHash: hookHash(ev.files, read.Path, readNotBefore)})
	}
	return entries, analysis.Incomplete, nil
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

func preToolUseTime(ctx context.Context, db *sql.DB, ev event) (*time.Time, error) {
	var ns int64
	err := db.QueryRowContext(ctx,
		`select captured_at_ns from events where session_id = ? and tool_use_id = ? and hook_event = 'PreToolUse'`,
		ev.SessionID, ev.ToolUseID).Scan(&ns)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find PreToolUse: %w", err)
	}
	at := time.Unix(0, ns)
	return &at, nil
}
