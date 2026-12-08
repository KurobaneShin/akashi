package claims

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/store"
)

const (
	benchClaims      = 10000
	benchFiles       = 200
	benchFileBytes   = 8 << 10
	benchAnchorCount = 5
)

func seedClaims(b *testing.B) Store {
	b.Helper()
	db, err := store.Open(b.Context(), filepath.Join(b.TempDir(), "akashi.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	dir := b.TempDir()
	anchors := make([]Anchor, benchFiles)
	for i := range anchors {
		content := bytes.Repeat([]byte{byte('a' + i%26)}, benchFileBytes)
		path := filepath.Join(dir, fmt.Sprintf("f%03d.go", i))
		if err := os.WriteFile(path, content, 0o600); err != nil {
			b.Fatal(err)
		}
		h := sha256.Sum256(content)
		anchors[i] = Anchor{Kind: FileAnchor, Path: path, ContentHash: h[:]}
	}
	err = withTx(b.Context(), db, func(tx *sql.Tx) error {
		for i := range benchClaims {
			c := Claim{
				ID: fmt.Sprintf("c%05d", i), Project: "bench", Agent: "claude", TrustLevel: AgentTrustLevel, Kind: Local,
				Body: fmt.Sprintf("module%d validates tokens in handler%d", i, i%97), WriterTrust: "local", ValidAt: time.Now(),
			}
			for j := range benchAnchorCount {
				c.Anchors = append(c.Anchors, anchors[(i*benchAnchorCount+j)%benchFiles])
			}
			if err := indexTx(b.Context(), tx, c, c.ID+".md"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	return Store{DB: db}
}

func BenchmarkRecall10kClaims20Hits(b *testing.B) {
	s := seedClaims(b)
	in := RecallInput{Project: "bench", Query: "tokens", Limit: MaxRecallLimit}
	latencies := make([]time.Duration, 0, b.N)
	for b.Loop() {
		start := time.Now()
		checked, err := s.Recall(b.Context(), in)
		if err == nil {
			err = s.LogRecall(b.Context(), RecallLog{Mode: "shadow", Input: in, Checked: checked})
		}
		latencies = append(latencies, time.Since(start))
		if err != nil {
			b.Fatal(err)
		}
		if len(checked) != MaxRecallLimit || checked[0].Verdict.Status != Valid {
			b.Fatalf("%d hits, first %+v; want %d valid hits", len(checked), checked[0].Verdict, MaxRecallLimit)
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
}
