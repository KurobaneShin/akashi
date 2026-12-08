package main

import (
	"bufio"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
	"github.com/KurobaneShin/akashi/internal/store"
)

type sourceEvent struct {
	sessionID, hookEvent, toolName, toolUseID, cwd, transcript string
	capturedAtNs                                               int64
}

type replay struct {
	inputs  map[string]map[string]json.RawMessage
	missing map[string]int
}

func main() {
	local := flag.String("local", "qmd,graphify,ai-memory,hiraishin", "comma-separated [mcp] local servers")
	noFile := flag.String("no-file-content", "hiraishin", "comma-separated [mcp] no_file_content servers")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: replaydb [-local a,b] [-no-file-content a,b] <source.db> <empty out dir>")
		os.Exit(2)
	}
	opts := ingest.Options{LocalMCPServers: split(*local), NoFileContentMCPServers: split(*noFile)}
	if err := run(context.Background(), flag.Arg(0), flag.Arg(1), opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func split(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(list, ",")
}

func run(ctx context.Context, source, out string, opts ingest.Options) error {
	events, err := sourceEvents(ctx, source)
	if err != nil {
		return err
	}
	r := replay{inputs: map[string]map[string]json.RawMessage{}, missing: map[string]int{}}
	spoolDir := filepath.Join(out, "spool")
	for _, ev := range events {
		env, err := r.envelope(ev)
		if err != nil {
			return err
		}
		if err := spool.Append(spoolDir, env); err != nil {
			return fmt.Errorf("append: %w", err)
		}
	}
	db, err := store.Open(ctx, filepath.Join(out, "akashi.db"))
	if err != nil {
		return fmt.Errorf("open replay db: %w", err)
	}
	stats, err := ingest.Run(ctx, db, spoolDir, opts)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	fmt.Printf("events %d ingested, %d rejected; tool calls without a transcript input: %v\n", stats.Ingested, stats.Rejected, r.missing)
	printCounts("event reasons", stats.Incomplete)
	return errors.Join(printSessions(ctx, db), db.Close())
}

func sourceEvents(ctx context.Context, source string) ([]sourceEvent, error) {
	db, err := sql.Open("sqlite", "file:"+source+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", source, err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(ctx, `
select e.session_id, e.hook_event, e.tool_name, e.tool_use_id, e.cwd, s.transcript_path, e.captured_at_ns
from events e join sessions s on s.id = e.session_id order by e.captured_at_ns`)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var events []sourceEvent
	for rows.Next() {
		var ev sourceEvent
		if err := rows.Scan(&ev.sessionID, &ev.hookEvent, &ev.toolName, &ev.toolUseID, &ev.cwd, &ev.transcript, &ev.capturedAtNs); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	return events, nil
}

func (r *replay) envelope(ev sourceEvent) (spool.Envelope, error) {
	inputs, ok := r.inputs[ev.transcript]
	if !ok {
		inputs = transcriptInputs(ev.transcript)
		r.inputs[ev.transcript] = inputs
	}
	input, found := inputs[ev.toolUseID]
	if !found {
		r.missing[ev.toolName]++
		input = json.RawMessage(`{}`)
	}
	payload := map[string]any{
		"session_id": ev.sessionID, "hook_event_name": ev.hookEvent, "tool_name": ev.toolName,
		"tool_use_id": ev.toolUseID, "cwd": ev.cwd, "transcript_path": ev.transcript,
		"tool_input": input, "tool_response": map[string]any{},
	}
	if strings.Contains(ev.transcript, "/.grok/sessions/") {
		payload["workspaceRoot"], payload["hookEventName"] = ev.cwd, ev.hookEvent
		if strings.Contains(ev.toolName, "__") {
			payload["tool_input"] = map[string]any{"tool_name": ev.toolName, "tool_input": input}
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return spool.Envelope{}, fmt.Errorf("payload: %w", err)
	}
	return spool.Envelope{Agent: "claude", CapturedAtNs: ev.capturedAtNs, Payload: raw}, nil
}

func transcriptInputs(path string) map[string]json.RawMessage {
	inputs := map[string]json.RawMessage{}
	f, err := os.Open(path) //nolint:gosec // transcript paths come from the source database
	if err != nil {
		return inputs
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		var v any
		if json.Unmarshal(scanner.Bytes(), &v) == nil {
			collect(v, inputs)
		}
	}
	return inputs
}

func collect(v any, inputs map[string]json.RawMessage) {
	switch node := v.(type) {
	case map[string]any:
		record(node, inputs)
		for _, child := range node {
			collect(child, inputs)
		}
	case []any:
		for _, child := range node {
			collect(child, inputs)
		}
	}
}

func record(node map[string]any, inputs map[string]json.RawMessage) {
	id, input := toolCall(node)
	if id == "" {
		return
	}
	if raw, err := json.Marshal(input); err == nil {
		inputs[id] = raw
	}
}

func toolCall(node map[string]any) (id string, input any) {
	if id, ok := node["id"].(string); ok && node["type"] == "tool_use" && node["input"] != nil {
		return id, node["input"]
	}
	if id, ok := node["toolCallId"].(string); ok && node["rawInput"] != nil {
		return id, node["rawInput"]
	}
	return "", nil
}

func printCounts(title string, counts map[string]int) {
	keys := slices.Collect(maps.Keys(counts))
	slices.SortFunc(keys, func(a, b string) int { return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b)) })
	fmt.Println(title + ":")
	for _, k := range keys {
		fmt.Printf("  %5d  %s\n", counts[k], k)
	}
}

func printSessions(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `
select s.id, s.agent, s.read_set_incomplete,
  coalesce((select group_concat(distinct e.incomplete_reason) from events e where e.session_id = s.id and e.incomplete_reason <> ''), '')
from sessions s order by s.first_seen_ns`)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	total, complete := 0, 0
	for rows.Next() {
		var id, agent, reasons string
		var incomplete bool
		if err := rows.Scan(&id, &agent, &incomplete, &reasons); err != nil {
			return fmt.Errorf("scan session: %w", err)
		}
		total++
		if !incomplete {
			complete++
		}
		fmt.Printf("session %.8s %-6s incomplete=%-5v %s\n", id, agent, incomplete, reasons)
	}
	fmt.Printf("sessions %d, complete %d (%.0f%%)\n", total, complete, 100*float64(complete)/float64(max(total, 1)))
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}
	return nil
}
