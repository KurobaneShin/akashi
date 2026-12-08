package claims

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
)

type Status string

const (
	Valid        Status = "valid"
	Stale        Status = "stale"
	Unverifiable Status = "unverifiable"
)

type Verdict struct {
	Status Status
	Reason string
}

type fileState struct {
	content []byte
	sum     []byte
	err     error
}

type fileCache map[string]fileState

func (f fileCache) get(path string) fileState {
	if state, ok := f[path]; ok {
		return state
	}
	content, err := readCapped(path)
	state := fileState{content: content, err: err}
	if err == nil {
		sum := sha256.Sum256(content)
		state.sum = sum[:]
	}
	f[path] = state
	return state
}

func verify(c Claim, files fileCache) Verdict {
	reasons := claimReasons(c)
	for _, a := range c.Anchors {
		v := checkAnchor(a, files)
		switch v.Status {
		case Stale:
			return v
		case Unverifiable:
			reasons = append(reasons, v.Reason)
		default:
		}
	}
	if len(reasons) > 0 {
		return Verdict{Status: Unverifiable, Reason: reasons[0]}
	}
	return Verdict{Status: Valid}
}

func claimReasons(c Claim) []string {
	var reasons []string
	switch c.Kind {
	case Hypothesis:
		reasons = append(reasons, "hypothesis: a hint, never verified")
	case Absence:
		reasons = append(reasons, "absence claim: needs a graph of the current commit")
	case Finding:
		reasons = append(reasons, "finding: its repro has not run on the current commit")
	default:
	}
	if c.ReadSetIncomplete {
		reasons = append(reasons, "the session read files akashi could not track")
	}
	if len(c.Anchors) == 0 {
		reasons = append(reasons, "no anchors")
	}
	return reasons
}

func checkAnchor(a Anchor, files fileCache) Verdict {
	if a.Kind == SearchAnchor {
		return Verdict{Status: Unverifiable, Reason: "search result cannot be re-checked: " + a.Path}
	}
	if a.ContentHash == nil {
		return Verdict{Status: Unverifiable, Reason: "no hash recorded for " + a.Path}
	}
	state := files.get(a.Path)
	switch {
	case errors.Is(state.err, fs.ErrNotExist), errors.Is(state.err, errTooLarge):
		return Verdict{Status: Stale, Reason: a.Path + " is gone or grew past the hash cap"}
	case state.err != nil:
		return Verdict{Status: Unverifiable, Reason: "cannot read " + a.Path}
	}
	seen := state.sum
	if a.Kind == CitationAnchor {
		seen, _ = hashLines(state.content, a.StartLine, a.EndLine)
	}
	if !bytes.Equal(seen, a.ContentHash) {
		return Verdict{Status: Stale, Reason: a.Path + " changed"}
	}
	return Verdict{Status: Valid}
}
