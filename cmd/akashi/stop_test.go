package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/filelock"
)

func runHook(t *testing.T, bin, home, payload string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, "hook", "claude")
	cmd.Env = append(os.Environ(), "AKASHI_HOME="+home)
	cmd.Stdin = strings.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("hook: %v %q", err, out)
	}
}

func waitForLogLines(t *testing.T, home string, n int) string {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		log, err := os.ReadFile(filepath.Join(home, "ingest.log")) //nolint:gosec // home is the test's own temp dir
		if err == nil && bytes.Count(log, []byte("\n")) >= n {
			return string(log)
		}
		if time.Now().After(deadline) {
			t.Fatalf("ingest.log after 30 s: %q (err %v), want %d line(s)", log, err, n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func backgroundHome(tb testing.TB) string {
	tb.Helper()
	home := filepath.Join(tb.TempDir(), "home")
	tb.Cleanup(func() { removeEventually(tb, home) })
	return home
}

func removeEventually(tb testing.TB, dir string) {
	tb.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := os.RemoveAll(dir)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			tb.Fatalf("remove %s: %v", dir, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStopHookIngestsInTheBackgroundOneAtATime(t *testing.T) {
	bin := buildBinary(t)
	home := backgroundHome(t)
	stop := `{"session_id":"s1","cwd":"/repo","hook_event_name":"Stop"}`
	runHook(t, bin, home, `{"session_id":"s1","cwd":"/repo","hook_event_name":"PostToolUse","tool_name":"Grep","tool_use_id":"t1","tool_input":{"pattern":"x"},"tool_response":""}`)

	held, err := filelock.TryLock(filepath.Join(home, "ingest.lock"))
	if err != nil {
		t.Fatal(err)
	}
	runHook(t, bin, home, stop)
	if log := waitForLogLines(t, home, 1); !strings.Contains(log, "another akashi ingest is running") {
		t.Fatalf("ingest while another holds the lock: %q", log)
	}
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}

	runHook(t, bin, home, stop)
	log := waitForLogLines(t, home, 2)
	if !strings.Contains(log, "ingested 1 event(s), rejected 0 (0 without tool_use_id)") {
		t.Fatalf("background ingest log %q", log)
	}
	left, err := filepath.Glob(filepath.Join(home, "spool", "*.json"))
	if err != nil || len(left) != 0 {
		t.Fatalf("spool after background ingest: %v (err %v); the Stop event itself must not be spooled", left, err)
	}
}
