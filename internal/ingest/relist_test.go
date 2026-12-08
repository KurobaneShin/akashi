package ingest

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/spool"
	"github.com/KurobaneShin/akashi/internal/store"
)

func appendTodo(t *testing.T, spoolDir, toolUseID string) {
	t.Helper()
	payload := `{"session_id":"s1","cwd":"/repo","hook_event_name":"PostToolUse","tool_name":"TodoWrite","tool_use_id":"` + toolUseID + `","tool_input":{}}`
	env := spool.Envelope{Agent: "claude", CapturedAtNs: time.Now().UnixNano(), Payload: []byte(payload)}
	if err := spool.Append(spoolDir, env); err != nil {
		t.Fatal(err)
	}
}

func TestEventsSpooledDuringAPassAreIngestedBeforeRunReturns(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "akashi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	spoolDir := t.TempDir()
	appendTodo(t, spoolDir, "t1")
	lists := 0
	opts := Options{afterList: func() {
		lists++
		if lists == 1 {
			appendTodo(t, spoolDir, "t2")
		}
	}}
	stats, err := Run(t.Context(), db, spoolDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Ingested != 2 {
		t.Fatalf("ingested %d, want 2: the event spooled after the first listing waits for another Stop", stats.Ingested)
	}
	left, err := filepath.Glob(filepath.Join(spoolDir, "*"+spool.FileSuffix))
	if err != nil || len(left) != 0 {
		t.Fatalf("spool still holds %v (err %v)", left, err)
	}
}
