package ingest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	slashpath "path"
	"path/filepath"
	"time"
)

const mtimeSlack = 2 * time.Second

type readEntry struct {
	path        string
	query       *string
	contentHash []byte
}

type toolInput struct {
	FilePath string `json:"file_path"`
	Path     string `json:"path"`
}

func readSetEntry(ctx context.Context, db *sql.DB, ev event) (*readEntry, error) {
	if ev.HookEventName != "PostToolUse" {
		return nil, nil
	}
	switch ev.ToolName {
	case "Read":
		return fileReadEntry(ctx, db, ev)
	case "Grep", "Glob":
		return searchEntry(ev)
	default:
		return nil, nil
	}
}

func fileReadEntry(ctx context.Context, db *sql.DB, ev event) (*readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil || in.FilePath == "" {
		return nil, fmt.Errorf("%w: Read without file_path", errMalformed)
	}
	path := absolute(ev.Cwd, in.FilePath)
	readNotBefore, err := preToolUseTime(ctx, db, ev)
	if err != nil {
		return nil, err
	}
	var hash []byte
	if readNotBefore != nil {
		hash = hashIfUnchangedSince(path, *readNotBefore)
	}
	return &readEntry{path: path, contentHash: hash}, nil
}

func searchEntry(ev event) (*readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil {
		return nil, fmt.Errorf("%w: %s input: %w", errMalformed, ev.ToolName, err)
	}
	root := ev.Cwd
	if in.Path != "" {
		root = absolute(ev.Cwd, in.Path)
	}
	query := string(ev.ToolInput)
	seen := sha256.Sum256(ev.ToolResponse)
	return &readEntry{path: root, query: &query, contentHash: seen[:]}, nil
}

func absolute(cwd, p string) string {
	if filepath.IsAbs(p) || slashpath.IsAbs(p) {
		return p
	}
	return filepath.Join(cwd, p)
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

func hashIfUnchangedSince(path string, readNotBefore time.Time) []byte {
	before, err := os.Stat(path)
	if err != nil || !before.ModTime().Before(readNotBefore.Add(-mtimeSlack)) {
		return nil
	}
	hash, err := hashFile(path)
	if err != nil {
		return nil
	}
	after, err := os.Stat(path)
	if err != nil || !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		return nil
	}
	return hash
}

func hashFile(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // hashing the files the agent read is the purpose of the read set
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("hash %s: %w", path, err)
	}
	return h.Sum(nil), nil
}
