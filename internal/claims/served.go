package claims

import (
	"context"
	"database/sql"
	"fmt"
)

const recallTool = "mcp__akashi__recall"

type CallRef struct {
	SessionID string
	ToolUseID string
}

func (s Store) RecordServed(ctx context.Context, ref CallRef, checked []Checked) error {
	var files []Anchor
	hint := false
	for i := range checked {
		switch checked[i].Verdict.Status {
		case Valid:
			files = append(files, checked[i].Claim.Anchors...)
		case Unverifiable:
			hint = true
		default:
		}
	}
	return withTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := recordAnchors(ctx, tx, ref, files); err != nil {
			return err
		}
		if !hint {
			return nil
		}
		return markIncomplete(ctx, tx, ref)
	})
}

func recordAnchors(ctx context.Context, tx *sql.Tx, ref CallRef, anchors []Anchor) error {
	for _, a := range anchors {
		if a.Kind != FileAnchor {
			continue
		}
		_, err := tx.ExecContext(ctx, `
insert or ignore into read_set (session_id, tool_use_id, tool, path, kind, query, content_hash)
values (?, ?, ?, ?, 'file', null, ?)`, ref.SessionID, ref.ToolUseID, recallTool, a.Path, a.ContentHash)
		if err != nil {
			return fmt.Errorf("insert served anchor: %w", err)
		}
	}
	return nil
}

func markIncomplete(ctx context.Context, tx *sql.Tx, ref CallRef) error {
	if _, err := tx.ExecContext(ctx, `update sessions set read_set_incomplete = 1 where id = ?`, ref.SessionID); err != nil {
		return fmt.Errorf("mark session incomplete: %w", err)
	}
	_, err := tx.ExecContext(ctx, `
update events set incomplete_reason = 'recall served an unverifiable claim'
where session_id = ? and tool_use_id = ? and hook_event = 'PreToolUse' and incomplete_reason = ''`,
		ref.SessionID, ref.ToolUseID)
	if err != nil {
		return fmt.Errorf("mark recall incomplete: %w", err)
	}
	return nil
}
