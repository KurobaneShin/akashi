package claims

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func writeMarkdown(dir string, c Claim) (string, error) {
	if err := os.MkdirAll(filepath.Join(dir, "tmp"), 0o700); err != nil {
		return "", fmt.Errorf("create claims dir: %w", err)
	}
	name := c.ID + ".md"
	tmp := filepath.Join(dir, "tmp", name)
	if err := os.WriteFile(tmp, []byte(markdown(c)), 0o600); err != nil {
		return "", fmt.Errorf("write claim: %w", err)
	}
	path := filepath.Join(dir, name)
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("publish claim: %w", err)
	}
	return path, nil
}

func markdown(c Claim) string {
	var b strings.Builder
	field := func(key, value string) { b.WriteString(key + ": " + value + "\n") }
	b.WriteString("---\n")
	field("id", strconv.Quote(c.ID))
	field("trust_level", strconv.Itoa(c.TrustLevel))
	field("claim_kind", string(c.Kind))
	field("project", strconv.Quote(c.Project))
	field("commit", strconv.Quote(c.Commit))
	field("session", strconv.Quote(c.SessionID))
	field("produced_by", strconv.Quote(c.Agent))
	field("writer_trust", c.WriterTrust)
	field("read_set_incomplete", strconv.FormatBool(c.ReadSetIncomplete))
	field("valid_at", c.ValidAt.Format(time.RFC3339Nano))
	field("invalid_at", "null")
	b.WriteString("anchors:\n")
	for _, a := range c.Anchors {
		b.WriteString("  - kind: " + string(a.Kind) + "\n")
		b.WriteString("    path: " + strconv.Quote(a.Path) + "\n")
		if a.Kind == CitationAnchor {
			fmt.Fprintf(&b, "    lines: %d-%d\n", a.StartLine, a.EndLine)
		}
		b.WriteString("    sha256: " + hashField(a.ContentHash) + "\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimSpace(c.Body) + "\n")
	return b.String()
}

func hashField(sum []byte) string {
	if sum == nil {
		return "null"
	}
	return hex.EncodeToString(sum)
}
