package claims

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const (
	DefaultRecallLimit = 5
	MaxRecallLimit     = 20
	maxQueryTerms      = 32
	candidateBudget    = 4 * MaxRecallLimit
)

type RecallInput struct {
	SessionID string
	Project   string
	Root      string
	Query     string
	Limit     int
}

type Checked struct {
	Claim   Claim
	Verdict Verdict
}

func (s Store) Recall(ctx context.Context, in RecallInput) ([]Checked, error) {
	match := ftsQuery(in.Query)
	if match == "" {
		return nil, ErrEmptyQuery
	}
	if in.Limit <= 0 {
		in.Limit = DefaultRecallLimit
	}
	in.Limit = min(in.Limit, MaxRecallLimit)
	found, err := candidates(ctx, s.DB, in, match)
	if err != nil {
		return nil, err
	}
	if err := loadAnchors(ctx, s.DB, found, in.Root); err != nil {
		return nil, err
	}
	files := fileCache{}
	checked := make([]Checked, 0, in.Limit)
	served := 0
	for i := range found {
		if served == in.Limit {
			break
		}
		v := verify(found[i], files)
		checked = append(checked, Checked{Claim: found[i], Verdict: v})
		if v.Status != Stale {
			served++
		}
	}
	return checked, nil
}

func ftsQuery(query string) string {
	terms := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := map[string]bool{}
	quoted := make([]string, 0, min(len(terms), maxQueryTerms))
	for _, term := range terms {
		if seen[term] || len(quoted) == maxQueryTerms {
			continue
		}
		seen[term] = true
		quoted = append(quoted, `"`+term+`"`)
	}
	return strings.Join(quoted, " OR ")
}

const candidateQuery = `
select c.id, c.project, coalesce(c.session_id, ''), c.produced_by, c.trust_level, c.claim_kind, c.body,
  c.writer_trust, c.read_set_incomplete, c.commit_sha, c.valid_at_ns
from claim_text t join claims c on c.id = t.claim_id
where claim_text match ?1 and c.project = ?2 and c.invalid_at_ns is null
  and (c.writer_trust <> 'external' or (?3 <> '' and c.session_id = ?3))
order by bm25(claim_text)
limit ?4`

func candidates(ctx context.Context, db *sql.DB, in RecallInput, match string) ([]Claim, error) {
	rows, err := db.QueryContext(ctx, candidateQuery, match, in.Project, in.SessionID, candidateBudget)
	if err != nil {
		return nil, fmt.Errorf("search claims: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var found []Claim
	for rows.Next() {
		var c Claim
		var validAt int64
		err := rows.Scan(&c.ID, &c.Project, &c.SessionID, &c.Agent, &c.TrustLevel, &c.Kind, &c.Body,
			&c.WriterTrust, &c.ReadSetIncomplete, &c.Commit, &validAt)
		if err != nil {
			return nil, fmt.Errorf("search claims: %w", err)
		}
		c.ValidAt = time.Unix(0, validAt).UTC()
		found = append(found, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search claims: %w", err)
	}
	return found, nil
}

func loadAnchors(ctx context.Context, db *sql.DB, found []Claim, root string) error {
	if len(found) == 0 {
		return nil
	}
	byID := make(map[string]*Claim, len(found))
	ids := make([]string, len(found))
	for i := range found {
		byID[found[i].ID], ids[i] = &found[i], found[i].ID
	}
	idList, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("anchors: %w", err)
	}
	rows, err := db.QueryContext(ctx, `
select claim_id, kind, path, start_line, end_line, content_hash
from anchors where claim_id in (select value from json_each(?))`, string(idList))
	if err != nil {
		return fmt.Errorf("anchors: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var a Anchor
		if err := rows.Scan(&id, &a.Kind, &a.Path, &a.StartLine, &a.EndLine, &a.ContentHash); err != nil {
			return fmt.Errorf("anchors: %w", err)
		}
		a.Path = inCheckout(root, a.Path)
		byID[id].Anchors = append(byID[id].Anchors, a)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("anchors: %w", err)
	}
	return nil
}
