package ingest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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

type toolClass int

const (
	unclassified toolClass = iota
	showsNoFile
	container
	fileRead
	search
	fileWrite
	shell
)

func builtinClass(toolName string) (toolClass, bool) {
	switch toolName {
	case "Bash":
		return shell, true
	case "Read", "NotebookRead":
		return fileRead, true
	case "Grep", "Glob":
		return search, true
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return fileWrite, true
	case "REPL", "Agent", "Task":
		return container, true
	case "TodoWrite", "ExitPlanMode", "AskUserQuestion", "KillShell", "ToolSearch", "Poll", akashiRemember, akashiRecall:
		return showsNoFile, true
	default:
		return unclassified, false
	}
}

func (o Options) classify(toolName string) toolClass {
	if class, ok := builtinClass(toolName); ok {
		return class
	}
	if server, ok := mcpServer(toolName); ok && slices.Contains(o.NoFileContentMCPServers, server) {
		return showsNoFile
	}
	return unclassified
}

func readSet(ctx context.Context, db *sql.DB, ev event, opts Options) ([]readEntry, string, error) {
	switch class := opts.classify(ev.ToolName); class {
	case shell:
		return bashEntries(ctx, db, ev)
	case showsNoFile:
		return nil, "", nil
	case container:
		return nil, replEscape(ev), nil
	case fileRead, search, fileWrite:
		if ev.HookEventName != "PostToolUse" {
			return nil, "", nil
		}
		entry, err := postToolEntry(ctx, db, ev, class)
		return []readEntry{entry}, "", err
	default:
		return nil, unclassifiedReason(ev.ToolName), nil
	}
}

var replOutsideTools = regexp.MustCompile(`\b(fetch|require|eval|Function)\s*\(|\bimport\s*\(|\b(process|Bun|Deno|Reflect)\.|\bglobalThis\s*\[|\bconstructor\b`)

type replInput struct {
	Code string `json:"code"`
}

func replEscape(ev event) string {
	if ev.ToolName != "REPL" {
		return ""
	}
	var in replInput
	if err := json.Unmarshal(ev.ToolInput, &in); err != nil {
		return "repl: unreadable input"
	}
	if found := replOutsideTools.FindString(in.Code); found != "" {
		return "repl: code may read outside tool calls: " + found
	}
	return ""
}

func unclassifiedReason(toolName string) string {
	if server, ok := mcpServer(toolName); ok {
		return "mcp server " + server + " may show file content"
	}
	return "unclassified tool " + toolName
}

func postToolEntry(ctx context.Context, db *sql.DB, ev event, class toolClass) (readEntry, error) {
	switch class {
	case fileRead:
		return fileReadEntry(ctx, db, ev)
	case search:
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
