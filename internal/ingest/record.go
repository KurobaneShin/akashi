package ingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const upsertSession = `
insert into sessions (id, agent, project, transcript_path, writer_trust, read_set_incomplete, first_seen_ns, last_seen_ns)
values (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?7)
on conflict (id) do update set
  last_seen_ns        = max(last_seen_ns, excluded.last_seen_ns),
  transcript_path     = case when transcript_path = '' then excluded.transcript_path else transcript_path end,
  writer_trust        = case when excluded.writer_trust = 'external' then 'external' else writer_trust end,
  read_set_incomplete = max(read_set_incomplete, excluded.read_set_incomplete)`

const insertEvent = `
insert or ignore into events (id, session_id, hook_event, tool_name, tool_use_id, cwd, captured_at_ns, incomplete_reason)
values (?, ?, ?, ?, ?, ?, ?, ?)`

const upsertReadSet = `
insert or replace into read_set (session_id, tool_use_id, tool, path, kind, query, content_hash)
values (?, ?, ?, ?, ?, ?, ?)`

type observed struct {
	trust            string
	reads            []readEntry
	incompleteReason string
}

func record(ctx context.Context, db *sql.DB, ev event, obs observed) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ingest: %w", err)
	}
	if err := recordTx(ctx, tx, ev, obs); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ingest: %w", err)
	}
	return nil
}

func recordTx(ctx context.Context, tx *sql.Tx, ev event, obs observed) error {
	_, err := tx.ExecContext(ctx, upsertSession,
		ev.SessionID, ev.agent, ev.Cwd, ev.TranscriptPath, obs.trust, obs.incompleteReason != "", ev.capturedAtNs)
	if err != nil {
		return fmt.Errorf("record session: %w", err)
	}
	_, err = tx.ExecContext(ctx, insertEvent,
		ev.id, ev.SessionID, ev.HookEventName, ev.ToolName, ev.ToolUseID, ev.Cwd, ev.capturedAtNs, obs.incompleteReason)
	if err != nil {
		return fmt.Errorf("record event: %w", err)
	}
	for _, entry := range obs.reads {
		_, err = tx.ExecContext(ctx, upsertReadSet,
			ev.SessionID, ev.ToolUseID, ev.ToolName, entry.path, entry.kind(), entry.query, entry.contentHash)
		if err != nil {
			return fmt.Errorf("record read set: %w", err)
		}
	}
	return nil
}
