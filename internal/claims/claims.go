package claims

import (
	"errors"
	"time"
)

type Kind string

const (
	Local      Kind = "local"
	Absence    Kind = "absence"
	Finding    Kind = "finding"
	Hypothesis Kind = "hypothesis"
)

const AgentTrustLevel = 3

type AnchorKind string

const (
	FileAnchor     AnchorKind = "file"
	SearchAnchor   AnchorKind = "search"
	CitationAnchor AnchorKind = "citation"
)

var (
	ErrTrustLevel  = errors.New("agents write only level 3 claims; levels 1 and 2 come from the runner or from promotion")
	ErrKind        = errors.New(`claim_kind must be "local", "absence", "finding" or "hypothesis"`)
	ErrEmptyText   = errors.New("claim text is empty")
	ErrUnknownCall = errors.New("no captured hook event for this call; is the akashi hook installed for this agent?")
	ErrCitation    = errors.New("citation needs a path and 1 <= start_line <= end_line")
	ErrEmptyQuery  = errors.New("query has no searchable words")
)

type Anchor struct {
	Kind        AnchorKind
	Path        string
	StartLine   int
	EndLine     int
	ContentHash []byte
}

type Claim struct {
	ID                string
	Project           string
	SessionID         string
	Agent             string
	TrustLevel        int
	Kind              Kind
	Body              string
	WriterTrust       string
	ReadSetIncomplete bool
	Commit            string
	ValidAt           time.Time
	Anchors           []Anchor
}

func (k Kind) valid() bool {
	switch k {
	case Local, Absence, Finding, Hypothesis:
		return true
	default:
		return false
	}
}
