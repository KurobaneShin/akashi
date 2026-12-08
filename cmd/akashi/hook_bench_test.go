package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/spool"
)

const readPayloadFixture = "../../internal/ingest/testdata/claude-session/spool"

func largestFixturePayload(b *testing.B) []byte {
	b.Helper()
	files, err := filepath.Glob(filepath.Join(readPayloadFixture, "*.json"))
	if err != nil || len(files) == 0 {
		b.Fatalf("fixture spool: %v", err)
	}
	var largest []byte
	for _, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // file comes from globbing the checked-in fixture spool
		if err != nil {
			b.Fatal(err)
		}
		var env spool.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			b.Fatal(err)
		}
		if len(env.Payload) > len(largest) {
			largest = env.Payload
		}
	}
	return largest
}

func buildBinary(tb testing.TB) string {
	tb.Helper()
	bin := filepath.Join(tb.TempDir(), "akashi")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.CommandContext(tb.Context(), "go", "build", "-o", bin, ".").CombinedOutput() //nolint:gosec // bin is a path in the test temp dir
	if err != nil {
		tb.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func largeReadPayload(b *testing.B, size int) []byte {
	b.Helper()
	repo := b.TempDir()
	file := filepath.Join(repo, "big.go")
	if err := os.WriteFile(file, bytes.Repeat([]byte("x"), size), 0o600); err != nil {
		b.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"session_id": "bench", "cwd": repo, "hook_event_name": "PostToolUse",
		"tool_name": "Read", "tool_use_id": "toolu_bench",
		"tool_input":    map[string]string{"file_path": file},
		"tool_response": map[string]any{"type": "text", "file": map[string]string{"content": strings.Repeat("x", min(size, 256<<10))}},
	})
	if err != nil {
		b.Fatal(err)
	}
	return payload
}

func manyFilesBashPayload(b *testing.B, home string, count, size int) (payload []byte, saveStartCwd func()) {
	b.Helper()
	repo := b.TempDir()
	names := make([]string, count)
	content := bytes.Repeat([]byte("x"), size)
	for i := range names {
		names[i] = fmt.Sprintf("f%03d.go", i)
		if err := os.WriteFile(filepath.Join(repo, names[i]), content, 0o600); err != nil {
			b.Fatal(err)
		}
	}
	payload, err := json.Marshal(map[string]any{
		"session_id": "bench", "cwd": repo, "hook_event_name": "PostToolUse",
		"tool_name": "Bash", "tool_use_id": "toolu_bench",
		"tool_input":    map[string]string{"command": "cat " + strings.Join(names, " ")},
		"tool_response": map[string]any{"stdout": strings.Repeat("x", 256<<10), "stderr": ""},
	})
	if err != nil {
		b.Fatal(err)
	}
	saveStartCwd = func() {
		if err := spool.SaveStartCwd(filepath.Join(home, "spool"), "bench", "toolu_bench", repo); err != nil {
			b.Fatal(err)
		}
	}
	return payload, saveStartCwd
}

func BenchmarkHookProcess(b *testing.B) {
	bin := buildBinary(b)
	b.Run("fixture", func(b *testing.B) {
		measureHook(b, bin, hookCase{home: b.TempDir(), payload: largestFixturePayload(b)})
	})
	b.Run("read-256KiB", func(b *testing.B) {
		measureHook(b, bin, hookCase{home: b.TempDir(), payload: largeReadPayload(b, 256<<10)})
	})
	b.Run("read-4MiB", func(b *testing.B) {
		measureHook(b, bin, hookCase{home: b.TempDir(), payload: largeReadPayload(b, 4<<20)})
	})
	b.Run("bash-cat-200x1MiB", func(b *testing.B) {
		home := b.TempDir()
		payload, saveStartCwd := manyFilesBashPayload(b, home, 200, 1<<20)
		measureHook(b, bin, hookCase{home: home, payload: payload, setup: saveStartCwd})
	})
	b.Run("stop", func(b *testing.B) {
		home := backgroundHome(b)
		measureHook(b, bin, hookCase{home: home, payload: []byte(`{"session_id":"bench","cwd":"/repo","hook_event_name":"Stop"}`)})
		waitForBackgroundIngests(b, home)
	})
}

func waitForBackgroundIngests(b *testing.B, home string) {
	b.Helper()
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		log, err := os.ReadFile(filepath.Join(home, "ingest.log")) //nolint:gosec // home is the benchmark's own temp dir
		if err == nil && bytes.Count(log, []byte("\n")) >= b.N {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.Fatal("background ingests did not all finish within a minute")
}

type hookCase struct {
	home    string
	payload []byte
	setup   func()
}

func measureHook(b *testing.B, bin string, c hookCase) {
	b.Helper()
	home, payload, setup := c.home, c.payload, c.setup
	latencies := make([]time.Duration, 0, b.N)
	for b.Loop() {
		if setup != nil {
			b.StopTimer()
			setup()
			b.StartTimer()
		}
		cmd := exec.CommandContext(b.Context(), bin, "hook", "claude")
		cmd.Env = append(os.Environ(), "AKASHI_HOME="+home)
		cmd.Stdin = bytes.NewReader(payload)
		start := time.Now()
		out, err := cmd.CombinedOutput()
		latencies = append(latencies, time.Since(start))
		if err != nil || len(out) != 0 {
			b.Fatalf("hook: %v %s", err, out)
		}
	}
	b.StopTimer()
	slices.Sort(latencies)
	percentile := func(p float64) float64 {
		return float64(latencies[int(p*float64(len(latencies)-1))].Microseconds()) / 1000
	}
	b.ReportMetric(percentile(0.50), "p50-ms")
	b.ReportMetric(percentile(0.95), "p95-ms")
	b.ReportMetric(percentile(1), "max-ms")
	b.ReportMetric(float64(len(payload)), "payload-bytes")
}
