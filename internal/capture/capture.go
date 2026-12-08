package capture

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	slashpath "path"
	"path/filepath"

	"github.com/KurobaneShin/akashi/internal/shellread"
	"github.com/KurobaneShin/akashi/internal/spool"
)

const (
	MaxHashBytes     = 4 << 20
	MaxFilesPerEvent = 32
	MaxBytesPerEvent = 8 << 20
)

type Hook struct {
	SessionID     string          `json:"session_id"`
	ToolUseID     string          `json:"tool_use_id"`
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name"`
	Cwd           string          `json:"cwd"`
	ToolInput     json.RawMessage `json:"tool_input"`
}

type toolInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Command      string `json:"command"`
}

func Decode(payload []byte) Hook {
	var hook Hook
	if err := json.Unmarshal(payload, &hook); err != nil {
		return Hook{}
	}
	if IsGrok(payload) {
		hook.ToolName, hook.ToolInput = GrokTool(hook.ToolName, hook.ToolInput)
	}
	return hook
}

func (h Hook) Files(spoolDir string) ([]spool.File, error) {
	in := h.input()
	if h.ToolName == "Bash" {
		return h.bashFiles(spoolDir, in.Command)
	}
	if h.HookEventName != "PostToolUse" {
		return nil, nil
	}
	switch h.ToolName {
	case "Read":
		return fileSnapshot(h.Cwd, in.FilePath), nil
	case "NotebookRead":
		return fileSnapshot(h.Cwd, in.NotebookPath), nil
	default:
		return nil, nil
	}
}

func (h Hook) input() toolInput {
	var in toolInput
	if json.Unmarshal(h.ToolInput, &in) != nil {
		return toolInput{}
	}
	return in
}

func (h Hook) bashFiles(spoolDir, command string) ([]spool.File, error) {
	if h.ToolUseID == "" {
		return nil, nil
	}
	switch h.HookEventName {
	case "PreToolUse":
		if err := spool.SaveStartCwd(spoolDir, h.SessionID, h.ToolUseID, h.Cwd); err != nil {
			return nil, fmt.Errorf("bash start cwd: %w", err)
		}
		return nil, nil
	case "PostToolUse":
		startCwd, ok := spool.TakeStartCwd(spoolDir, h.SessionID, h.ToolUseID)
		if !ok {
			return nil, nil
		}
		return commandFiles(command, startCwd), nil
	default:
		return nil, nil
	}
}

func fileSnapshot(cwd, path string) []spool.File {
	if path == "" {
		return nil
	}
	return []spool.File{Snapshot(Absolute(cwd, path))}
}

func commandFiles(command, cwd string) []spool.File {
	budget := hashBudget{files: MaxFilesPerEvent, bytes: MaxBytesPerEvent}
	var files []spool.File
	for _, read := range shellread.Analyze(command, cwd).Reads {
		if !read.Listing {
			files = append(files, budget.snapshot(read.Path))
		}
	}
	return files
}

func Absolute(cwd, p string) string {
	if filepath.IsAbs(p) || slashpath.IsAbs(p) {
		return p
	}
	return filepath.Join(cwd, p)
}

type hashBudget struct {
	files int
	bytes int64
}

func Snapshot(path string) spool.File {
	budget := hashBudget{files: 1, bytes: MaxHashBytes}
	return budget.snapshot(path)
}

func (b *hashBudget) snapshot(path string) spool.File {
	if b.files == 0 {
		return spool.File{Path: path}
	}
	b.files--
	before, err := os.Stat(path)
	if err != nil {
		return spool.File{Path: path}
	}
	if before.IsDir() {
		return spool.File{Path: path, Dir: true}
	}
	file := spool.File{Path: path, MtimeNs: before.ModTime().UnixNano()}
	if before.Size() <= min(b.bytes, MaxHashBytes) {
		file.SHA256 = hashIfStable(path, before)
		b.bytes -= before.Size()
	}
	return file
}

func hashIfStable(path string, before os.FileInfo) []byte {
	if !before.Mode().IsRegular() {
		return nil
	}
	sum, err := hashFile(path)
	if err != nil {
		return nil
	}
	after, err := os.Stat(path)
	if err != nil || !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		return nil
	}
	return sum
}

func hashFile(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // hashing the file the agent just read is the purpose of the hook
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(f, MaxHashBytes+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("hash %s: %w", path, err)
	}
	return h.Sum(nil), nil
}
