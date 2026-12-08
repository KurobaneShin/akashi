package claims

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/project"
)

const markdownStore = "markdown"

type Store struct {
	DB  *sql.DB
	Dir string
}

type Citation struct {
	Path      string
	StartLine int
	EndLine   int
}

type RememberInput struct {
	ToolUseID  string
	Kind       Kind
	Text       string
	Citations  []Citation
	TrustLevel int
}

type call struct {
	sessionID         string
	cwd               string
	at                int64
	agent             string
	writerTrust       string
	readSetIncomplete bool
}

func (in RememberInput) validate() error {
	if in.TrustLevel != 0 && in.TrustLevel != AgentTrustLevel {
		return fmt.Errorf("%w: got level %d", ErrTrustLevel, in.TrustLevel)
	}
	if !in.Kind.valid() {
		return fmt.Errorf("%w: got %q", ErrKind, in.Kind)
	}
	if len(bytes.TrimSpace([]byte(in.Text))) == 0 {
		return ErrEmptyText
	}
	return validCitations(in.Citations)
}

func validCitations(citations []Citation) error {
	for _, c := range citations {
		if c.Path == "" || c.StartLine < 1 || c.EndLine < c.StartLine {
			return fmt.Errorf("%w: %s:%d-%d", ErrCitation, c.Path, c.StartLine, c.EndLine)
		}
	}
	return nil
}

func (s Store) Remember(ctx context.Context, in RememberInput) (Claim, error) {
	if err := in.validate(); err != nil {
		return Claim{}, err
	}
	c, err := findCall(ctx, s.DB, in.ToolUseID)
	if err != nil {
		return Claim{}, err
	}
	anchors, err := readSetAnchors(ctx, s.DB, c)
	if err != nil {
		return Claim{}, err
	}
	cited, err := citationAnchors(c.cwd, in.Citations, anchors)
	if err != nil {
		return Claim{}, err
	}
	repo := project.Resolve(ctx, c.cwd)
	anchors = relativeTo(repo.Root, append(anchors, cited...))
	claim := Claim{
		ID: newID(), Project: repo.ID, SessionID: c.sessionID, Agent: c.agent, TrustLevel: AgentTrustLevel,
		Kind: in.Kind, Body: in.Text, WriterTrust: c.writerTrust, ReadSetIncomplete: c.readSetIncomplete,
		Commit: repo.Commit, ValidAt: time.Now().UTC(), Anchors: anchors,
	}
	path, err := writeMarkdown(s.Dir, claim)
	if err != nil {
		return Claim{}, err
	}
	if err := index(ctx, s.DB, claim, filepath.Base(path)); err != nil {
		return Claim{}, errors.Join(err, os.Remove(path))
	}
	return claim, nil
}

func newID() string {
	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	return fmt.Sprintf("c%016x%s", time.Now().UnixNano(), hex.EncodeToString(suffix[:]))
}

func findCall(ctx context.Context, db *sql.DB, toolUseID string) (call, error) {
	if toolUseID == "" {
		return call{}, ErrUnknownCall
	}
	rows, err := db.QueryContext(ctx, `
select e.session_id, e.cwd, e.captured_at_ns, s.agent, s.writer_trust,
  exists (select 1 from events p where p.session_id = e.session_id and p.incomplete_reason <> ''
    and p.captured_at_ns < e.captured_at_ns)
from events e join sessions s on s.id = e.session_id
where e.tool_use_id = ? and e.hook_event = 'PreToolUse' limit 2`, toolUseID)
	if err != nil {
		return call{}, fmt.Errorf("find call: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var found []call
	for rows.Next() {
		var c call
		if err := rows.Scan(&c.sessionID, &c.cwd, &c.at, &c.agent, &c.writerTrust, &c.readSetIncomplete); err != nil {
			return call{}, fmt.Errorf("find call: %w", err)
		}
		found = append(found, c)
	}
	if err := rows.Err(); err != nil {
		return call{}, fmt.Errorf("find call: %w", err)
	}
	if len(found) != 1 {
		return call{}, fmt.Errorf("%w (tool_use_id %q matched %d events)", ErrUnknownCall, toolUseID, len(found))
	}
	return found[0], nil
}

func readSetAnchors(ctx context.Context, db *sql.DB, c call) ([]Anchor, error) {
	rows, err := db.QueryContext(ctx, `
select r.kind, r.path, r.content_hash
from read_set r
join events e on e.session_id = r.session_id and e.tool_use_id = r.tool_use_id and e.hook_event = 'PostToolUse'
where r.session_id = ? and e.captured_at_ns < ?
order by e.captured_at_ns`, c.sessionID, c.at)
	if err != nil {
		return nil, fmt.Errorf("read set: %w", err)
	}
	defer func() { _ = rows.Close() }()
	latest := map[[2]string]int{}
	var anchors []Anchor
	for rows.Next() {
		var a Anchor
		if err := rows.Scan(&a.Kind, &a.Path, &a.ContentHash); err != nil {
			return nil, fmt.Errorf("read set: %w", err)
		}
		key := [2]string{string(a.Kind), a.Path}
		if i, seen := latest[key]; seen {
			anchors[i] = a
			continue
		}
		latest[key] = len(anchors)
		anchors = append(anchors, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read set: %w", err)
	}
	return anchors, nil
}

func citationAnchors(cwd string, citations []Citation, readSet []Anchor) ([]Anchor, error) {
	anchors := make([]Anchor, 0, len(citations))
	for _, c := range citations {
		a := Anchor{Kind: CitationAnchor, Path: capture.Absolute(cwd, c.Path), StartLine: c.StartLine, EndLine: c.EndLine}
		content, ok := contentAsRead(a.Path, readSet)
		if ok {
			sum, inRange := hashLines(content, c.StartLine, c.EndLine)
			if !inRange {
				return nil, fmt.Errorf("%w: %s has fewer than %d lines", ErrCitation, c.Path, c.EndLine)
			}
			a.ContentHash = sum
		}
		anchors = append(anchors, a)
	}
	return anchors, nil
}

func contentAsRead(path string, readSet []Anchor) ([]byte, bool) {
	for _, a := range readSet {
		if a.Kind != FileAnchor || a.Path != path || a.ContentHash == nil {
			continue
		}
		content, err := readCapped(path)
		if err != nil {
			return nil, false
		}
		sum := sha256.Sum256(content)
		return content, bytes.Equal(sum[:], a.ContentHash)
	}
	return nil, false
}

type Caller struct {
	SessionID string
	Cwd       string
}

func (s Store) Caller(ctx context.Context, toolUseID string) (Caller, error) {
	c, err := findCall(ctx, s.DB, toolUseID)
	if err != nil {
		return Caller{}, err
	}
	return Caller{SessionID: c.sessionID, Cwd: c.cwd}, nil
}

func relativeTo(root string, anchors []Anchor) []Anchor {
	for i := range anchors {
		path := anchors[i].Path
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		anchors[i].Path = filepath.ToSlash(rel)
	}
	return anchors
}

func inCheckout(root, path string) string {
	if filepath.IsAbs(path) || strings.HasPrefix(path, "/") {
		return path
	}
	return filepath.Join(root, filepath.FromSlash(path))
}
