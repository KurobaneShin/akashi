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

const MaxHashBytes = 4 << 20

type Hook struct {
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
	return hook
}

func (h Hook) Files() []spool.File {
	if h.HookEventName != "PostToolUse" {
		return nil
	}
	var in toolInput
	if err := json.Unmarshal(h.ToolInput, &in); err != nil {
		return nil
	}
	switch h.ToolName {
	case "Bash":
		return bashFiles(in.Command, h.Cwd)
	case "Read":
		return fileSnapshot(h.Cwd, in.FilePath)
	case "NotebookRead":
		return fileSnapshot(h.Cwd, in.NotebookPath)
	default:
		return nil
	}
}

func fileSnapshot(cwd, path string) []spool.File {
	if path == "" {
		return nil
	}
	return []spool.File{Snapshot(Absolute(cwd, path))}
}

func bashFiles(command, cwd string) []spool.File {
	var files []spool.File
	for _, read := range shellread.Analyze(command, cwd).Reads {
		if !read.Listing {
			files = append(files, Snapshot(read.Path))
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

func Snapshot(path string) spool.File {
	before, err := os.Stat(path)
	if err != nil {
		return spool.File{Path: path}
	}
	if before.IsDir() {
		return spool.File{Path: path, Dir: true}
	}
	return spool.File{Path: path, MtimeNs: before.ModTime().UnixNano(), SHA256: hashIfStable(path, before)}
}

func hashIfStable(path string, before os.FileInfo) []byte {
	if !before.Mode().IsRegular() || before.Size() > MaxHashBytes {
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
