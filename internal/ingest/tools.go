package ingest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/KurobaneShin/akashi/internal/capture"
)

const (
	akashiServer   = "akashi"
	akashiRemember = "mcp__" + akashiServer + "__remember"
	akashiRecall   = "mcp__" + akashiServer + "__recall"
)

type editResult struct {
	OriginalFile *string `json:"originalFile"`
	OldString    string  `json:"oldString"`
	NewString    string  `json:"newString"`
	ReplaceAll   bool    `json:"replaceAll"`
}

func readSet(ctx context.Context, db *sql.DB, ev event) ([]readEntry, bool, error) {
	switch ev.ToolName {
	case "Bash":
		return bashEntries(ctx, db, ev)
	case "TodoWrite", "ExitPlanMode", "AskUserQuestion", "KillShell", "ToolSearch", akashiRemember, akashiRecall:
		return nil, false, nil
	case "Read", "NotebookRead", "Grep", "Glob", "Write", "Edit", "MultiEdit", "NotebookEdit":
		if ev.HookEventName != "PostToolUse" {
			return nil, false, nil
		}
		entry, err := postToolEntry(ctx, db, ev)
		return []readEntry{entry}, false, err
	default:
		return nil, true, nil
	}
}

func postToolEntry(ctx context.Context, db *sql.DB, ev event) (readEntry, error) {
	switch ev.ToolName {
	case "Read", "NotebookRead":
		return fileReadEntry(ctx, db, ev)
	case "Grep", "Glob":
		return searchEntry(ev)
	default:
		return writtenEntry(ev)
	}
}

func writtenEntry(ev event) (readEntry, error) {
	var in toolInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil || in.target() == "" {
		return readEntry{}, fmt.Errorf("%w: %s without a path", errMalformed, ev.ToolName)
	}
	entry := readEntry{path: capture.Absolute(ev.Cwd, in.target())}
	switch ev.ToolName {
	case "Write":
		sum := sha256.Sum256([]byte(in.Content))
		entry.contentHash = sum[:]
	case "Edit":
		entry.contentHash = editedHash(ev.ToolResponse)
	}
	return entry, nil
}

func editedHash(response json.RawMessage) []byte {
	var edit editResult
	if json.Unmarshal(response, &edit) != nil || edit.OriginalFile == nil || edit.OldString == "" {
		return nil
	}
	matches := strings.Count(*edit.OriginalFile, edit.OldString)
	if matches == 0 || (matches > 1 && !edit.ReplaceAll) {
		return nil
	}
	sum := sha256.Sum256([]byte(strings.ReplaceAll(*edit.OriginalFile, edit.OldString, edit.NewString)))
	return sum[:]
}
