package claims

import (
	"fmt"
	"strings"
	"time"
)

const (
	evidenceNotAuthority = "evidence, not authority: verify before relying on it"
	shadowNotice         = "akashi recall is in shadow mode: nothing is served. Search the code yourself."
	shortIDLength        = 8
	shortCommitLength    = 12
)

func FormatShadow() string {
	return shadowNotice
}

func FormatRemembered(c Claim) string {
	return fmt.Sprintf("remembered %s: level %d %s claim, %d anchor(s), %s writer.",
		c.ID, c.TrustLevel, c.Kind, len(c.Anchors), c.WriterTrust)
}

func FormatRecall(query string, checked []Checked) string {
	var b strings.Builder
	stale := 0
	served := 0
	for i := range checked {
		if checked[i].Verdict.Status == Stale {
			stale++
			continue
		}
		served++
		b.WriteString("\n")
		writeBlock(&b, served, checked[i])
	}
	if stale > 0 {
		fmt.Fprintf(&b, "\n%d stale claim(s) withheld: files they rest on changed.\n", stale)
	}
	header := fmt.Sprintf("akashi recall %q: %d claim(s); %s.\n", query, served, evidenceNotAuthority)
	return header + b.String()
}

func writeBlock(b *strings.Builder, n int, c Checked) {
	verdict := string(c.Verdict.Status)
	if c.Verdict.Status == Valid {
		verdict = "valid (verified: every file it rests on is unchanged)"
	} else if c.Verdict.Reason != "" {
		verdict += " (" + c.Verdict.Reason + ")"
	}
	fmt.Fprintf(b, "[%d] %s | %s | level %d\n", n, verdict, c.Claim.Kind, c.Claim.TrustLevel)
	b.WriteString(strings.TrimSpace(c.Claim.Body) + "\n")
	fmt.Fprintf(b, "from %s session %s, %s writer, commit %s, %s\n", c.Claim.Agent, short(c.Claim.SessionID, shortIDLength),
		c.Claim.WriterTrust, short(c.Claim.Commit, shortCommitLength), c.Claim.ValidAt.Format(time.RFC3339))
	for _, a := range c.Claim.Anchors {
		if a.Kind == CitationAnchor {
			fmt.Fprintf(b, "cites %s:%d-%d\n", a.Path, a.StartLine, a.EndLine)
		}
	}
}

func short(s string, n int) string {
	if s == "" {
		return "unknown"
	}
	return s[:min(len(s), n)]
}
