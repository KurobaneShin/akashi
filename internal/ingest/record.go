package ingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const upsertSession = `
insert into sessions (id, agent, project, transcript_path, writer_trust, first_seen_ns, last_seen_ns)
values (?1, ?2, ?3, ?4, ?5, ?6, ?6)
on conflict (id) do update set
  last_seen_ns    = max(last_seen_ns, excluded.last_seen_ns),
  transcript_path = case when transcript_path = '' then excluded.transcript_path else transcript_path end,
  writer_trust    = case when excluded.writer_trust = 'external' then 'external' else writer_trust end`

const insertEvent = `
insert or ignore into events (id, session_id, hook_event, tool_name, tool_use_id, captured_at_ns)
values (?, ?, ?, ?, ?, ?)`

const upsertReadSet = `
insert or replace into read_set (session_id, tool_use_id, tool, path, query, content_hash)
values (?, ?, ?, ?, ?, ?)`

func record(ctx context.Context, db *sql.DB, ev event, entry *readEntry) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ingest: %w", err)
	}
	if err := recordTx(ctx, tx, ev, entry); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ingest: %w", err)
	}
	return nil
}

func recordTx(ctx context.Context, tx *sql.Tx, ev event, entry *readEntry) error {
	_, err := tx.ExecContext(ctx, upsertSession,
		ev.SessionID, ev.agent, ev.Cwd, ev.TranscriptPath, writerTrust(ev), ev.capturedAtNs)
	if err != nil {
		return fmt.Errorf("record session: %w", err)
	}
	_, err = tx.ExecContext(ctx, insertEvent,
		ev.id, ev.SessionID, ev.HookEventName, ev.ToolName, ev.ToolUseID, ev.capturedAtNs)
	if err != nil {
		return fmt.Errorf("record event: %w", err)
	}
	if entry == nil {
		return nil
	}
	_, err = tx.ExecContext(ctx, upsertReadSet,
		ev.SessionID, ev.ToolUseID, ev.ToolName, entry.path, entry.query, entry.contentHash)
	if err != nil {
		return fmt.Errorf("record read set: %w", err)
	}
	return nil
}
