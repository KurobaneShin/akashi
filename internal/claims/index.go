package claims

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func index(ctx context.Context, db *sql.DB, c Claim, externalRef string) error {
	return withTx(ctx, db, func(tx *sql.Tx) error { return indexTx(ctx, tx, c, externalRef) })
}

func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := fn(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func indexTx(ctx context.Context, tx *sql.Tx, c Claim, externalRef string) error {
	_, err := tx.ExecContext(ctx, `
insert into claims (id, project, session_id, trust_level, claim_kind, body, produced_by, writer_trust,
  read_set_incomplete, commit_sha, store_kind, external_ref, valid_at_ns, created_at_ns)
values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Project, sql.NullString{String: c.SessionID, Valid: c.SessionID != ""}, c.TrustLevel, c.Kind, c.Body, c.Agent, c.WriterTrust,
		c.ReadSetIncomplete, c.Commit, markdownStore, externalRef, c.ValidAt.UnixNano(), c.ValidAt.UnixNano())
	if err != nil {
		return fmt.Errorf("insert claim: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `insert into claim_text (claim_id, body) values (?, ?)`, c.ID, c.Body); err != nil {
		return fmt.Errorf("index claim text: %w", err)
	}
	for _, a := range c.Anchors {
		_, err := tx.ExecContext(ctx, `
insert or replace into anchors (claim_id, kind, path, start_line, end_line, content_hash) values (?, ?, ?, ?, ?, ?)`,
			c.ID, a.Kind, a.Path, a.StartLine, a.EndLine, a.ContentHash)
		if err != nil {
			return fmt.Errorf("insert anchor: %w", err)
		}
	}
	return nil
}
