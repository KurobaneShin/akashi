package main_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func buildBinary(b *testing.B) string {
	b.Helper()
	bin := filepath.Join(b.TempDir(), "akashi")
	out, err := exec.CommandContext(b.Context(), "go", "build", "-o", bin, ".").CombinedOutput() //nolint:gosec // bin is a path in the benchmark temp dir
	if err != nil {
		b.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func largeReadPayload(b *testing.B, size int) []byte {
	b.Helper()
	payload, err := json.Marshal(map[string]any{
		"session_id": "bench", "cwd": "/repo", "hook_event_name": "PostToolUse",
		"tool_name": "Read", "tool_use_id": "toolu_bench",
		"tool_input":    map[string]string{"file_path": "/repo/big.go"},
		"tool_response": map[string]any{"type": "text", "file": map[string]string{"content": strings.Repeat("x", size)}},
	})
	if err != nil {
		b.Fatal(err)
	}
	return payload
}

func BenchmarkHookProcess(b *testing.B) {
	bin := buildBinary(b)
	b.Run("fixture", func(b *testing.B) { measureHook(b, bin, largestFixturePayload(b)) })
	b.Run("read-256KiB", func(b *testing.B) { measureHook(b, bin, largeReadPayload(b, 256<<10)) })
}

func measureHook(b *testing.B, bin string, payload []byte) {
	b.Helper()
	home := b.TempDir()
	latencies := make([]time.Duration, 0, b.N)
	for b.Loop() {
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
