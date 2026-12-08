package claims

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sum(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func TestVerifyFailsClosed(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.go")
	const content = "line one\nline two\nline three\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	fileAnchor := Anchor{Kind: FileAnchor, Path: file, ContentHash: sum(content)}
	cite := func(start, end int, text string) Anchor {
		return Anchor{Kind: CitationAnchor, Path: file, StartLine: start, EndLine: end, ContentHash: sum(text)}
	}
	cases := []struct {
		name   string
		claim  Claim
		status Status
	}{
		{"unchanged file", Claim{Kind: Local, Anchors: []Anchor{fileAnchor}}, Valid},
		{"unchanged cited lines", Claim{Kind: Local, Anchors: []Anchor{fileAnchor, cite(2, 3, "line two\nline three\n")}}, Valid},
		{"changed file", Claim{Kind: Local, Anchors: []Anchor{{Kind: FileAnchor, Path: file, ContentHash: sum("old")}}}, Stale},
		{"changed cited lines", Claim{Kind: Local, Anchors: []Anchor{cite(1, 1, "line 1\n")}}, Stale},
		{"cited lines past the end", Claim{Kind: Local, Anchors: []Anchor{cite(3, 9, "line three\n")}}, Stale},
		{"missing file", Claim{Kind: Local, Anchors: []Anchor{{Kind: FileAnchor, Path: file + ".gone", ContentHash: sum("x")}}}, Stale},
		{"unknown hash", Claim{Kind: Local, Anchors: []Anchor{fileAnchor, {Kind: FileAnchor, Path: file}}}, Unverifiable},
		{"search result", Claim{Kind: Local, Anchors: []Anchor{fileAnchor, {Kind: SearchAnchor, Path: dir, ContentHash: sum("r")}}}, Unverifiable},
		{"no anchors", Claim{Kind: Local}, Unverifiable},
		{"incomplete session", Claim{Kind: Local, ReadSetIncomplete: true, Anchors: []Anchor{fileAnchor}}, Unverifiable},
		{"stale wins over incomplete", Claim{Kind: Local, ReadSetIncomplete: true, Anchors: []Anchor{{Kind: FileAnchor, Path: file, ContentHash: sum("old")}}}, Stale},
		{"hypothesis", Claim{Kind: Hypothesis, Anchors: []Anchor{fileAnchor}}, Unverifiable},
		{"absence", Claim{Kind: Absence, Anchors: []Anchor{fileAnchor}}, Unverifiable},
		{"finding before its repro runs", Claim{Kind: Finding, Anchors: []Anchor{fileAnchor}}, Unverifiable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := verify(tc.claim, fileCache{}); got.Status != tc.status {
				t.Fatalf("verdict %+v, want %s", got, tc.status)
			}
		})
	}
}

func TestFTSQueryQuotesEveryTermOnce(t *testing.T) {
	cases := map[string]string{ //nolint:gosec // FTS query fixtures, not credentials
		`token "validation" OR -x`: `"token" OR "validation" OR "or" OR "x"`,
		"Token token TOKEN":        `"token"`,
		"ação_válida":              `"ação" OR "válida"`,
		"  ** ":                    "",
	}
	for query, want := range cases {
		if got := ftsQuery(query); got != want {
			t.Errorf("ftsQuery(%q) = %q, want %q", query, got, want)
		}
	}
}

func TestHashLinesCountsTheLastLineWithoutNewline(t *testing.T) {
	content := []byte("a\nb\nc")
	if got, ok := hashLines(content, 3, 3); !ok || !bytes.Equal(got, sum("c")) {
		t.Fatalf("line 3: %x %v", got, ok)
	}
	if _, ok := hashLines(content, 2, 4); ok {
		t.Fatal("range past the last line accepted")
	}
}

func TestMarkdownCarriesTheFrontmatterFields(t *testing.T) {
	c := Claim{
		ID: "c1", Project: "github.com/o/r", SessionID: "s1", Agent: "claude", TrustLevel: 3, Kind: Local,
		Body: "body text", WriterTrust: "local", Commit: "abc", ValidAt: time.Unix(0, 0).UTC(),
		Anchors: []Anchor{{Kind: FileAnchor, Path: "/r/a.go", ContentHash: sum("x")}, {Kind: CitationAnchor, Path: "/r/a.go", StartLine: 1, EndLine: 2}},
	}
	md := markdown(c)
	for _, want := range []string{
		`id: "c1"`, "trust_level: 3", "claim_kind: local", `project: "github.com/o/r"`, `commit: "abc"`,
		"writer_trust: local", "valid_at: 1970-01-01T00:00:00Z", "invalid_at: null", `path: "/r/a.go"`,
		"lines: 1-2", "sha256: null", "\n---\n\nbody text\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}
