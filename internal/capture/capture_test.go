package capture_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/spool"
)

func readPayload(t *testing.T, hookEvent, cwd string, input map[string]string) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"session_id": "s1", "cwd": cwd, "hook_event_name": hookEvent, "tool_name": "Read",
		"tool_use_id": "t1", "tool_input": input,
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func writeFile(t *testing.T, dir, name string, size int) []byte {
	t.Helper()
	content := bytes.Repeat([]byte("x"), size)
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestReadIsHashedInTheHookUpToTheCap(t *testing.T) {
	dir := t.TempDir()
	atCap := writeFile(t, dir, "at-cap.txt", capture.MaxHashBytes)
	writeFile(t, dir, "over-cap.txt", capture.MaxHashBytes+1)
	atCapSum := sha256.Sum256(atCap)
	cases := []struct {
		name     string
		filePath string
		want     []byte
	}{
		{"relative path at the 4 MiB cap", "at-cap.txt", atCapSum[:]},
		{"over the cap", "over-cap.txt", nil},
		{"missing file", "missing.txt", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := hookFiles(t, readPayload(t, "PostToolUse", dir, map[string]string{"file_path": tc.filePath}))
			if len(files) != 1 {
				t.Fatalf("files %+v, want one", files)
			}
			if files[0].Path != filepath.Join(dir, tc.filePath) || !bytes.Equal(files[0].SHA256, tc.want) {
				t.Fatalf("file %s %x, want %s %x", files[0].Path, files[0].SHA256, filepath.Join(dir, tc.filePath), tc.want)
			}
		})
	}
}

func TestOnlyPostToolUseReadIsHashed(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.go", 10)
	for name, payload := range map[string][]byte{
		"PreToolUse Read":   readPayload(t, "PreToolUse", dir, map[string]string{"file_path": "a.go"}),
		"not json":          []byte("not json"),
		"Read without path": readPayload(t, "PostToolUse", dir, map[string]string{"path": "a.go"}),
	} {
		t.Run(name, func(t *testing.T) {
			if files := hookFiles(t, payload); files != nil {
				t.Fatalf("files %+v, want none", files)
			}
		})
	}
}

func hookFiles(t *testing.T, payload []byte) []spool.File {
	t.Helper()
	files, err := capture.Decode(payload).Files(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func bashFiles(t *testing.T, dir, command string) []spool.File {
	t.Helper()
	spoolDir := t.TempDir()
	var files []spool.File
	for _, event := range []string{"PreToolUse", "PostToolUse"} {
		payload, err := json.Marshal(map[string]any{
			"session_id": "s1", "cwd": dir, "hook_event_name": event, "tool_name": "Bash",
			"tool_use_id": "t1", "tool_input": map[string]string{"command": command},
		})
		if err != nil {
			t.Fatal(err)
		}
		if files, err = capture.Decode(payload).Files(spoolDir); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestBashHashesAtMostTheFileCapPerEvent(t *testing.T) {
	dir := t.TempDir()
	names := make([]string, capture.MaxFilesPerEvent+8)
	for i := range names {
		names[i] = fmt.Sprintf("f%03d", i)
		writeFile(t, dir, names[i], 10)
	}
	files := bashFiles(t, dir, "cat "+strings.Join(names, " "))
	if len(files) != len(names) {
		t.Fatalf("%d files, want %d", len(files), len(names))
	}
	for i, f := range files {
		if hashed := f.SHA256 != nil; hashed != (i < capture.MaxFilesPerEvent) {
			t.Fatalf("file %d hashed=%v; want only the first %d hashed", i, hashed, capture.MaxFilesPerEvent)
		}
	}
}

func TestBashHashesAtMostTheByteCapPerEvent(t *testing.T) {
	dir := t.TempDir()
	const mib = 1 << 20
	sizes := map[string]int{"a": 4 * mib, "b": 3 * mib, "c": 2 * mib, "d": 1 * mib}
	for name, size := range sizes {
		writeFile(t, dir, name, size)
	}
	files := bashFiles(t, dir, "cat a b c d")
	got := make([]bool, len(files))
	for i, f := range files {
		got[i] = f.SHA256 != nil
	}
	if want := []bool{true, true, false, true}; !slices.Equal(got, want) {
		t.Fatalf("hashed a, b, c, d = %v, want %v under a %d-byte cap", got, want, capture.MaxBytesPerEvent)
	}
}
