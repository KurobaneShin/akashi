package spool_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/spool"
)

func TestAppendPublishesOneDecodableEventPerCall(t *testing.T) {
	dir := t.TempDir()
	at := time.Unix(1700000000, 42)
	payload := []byte(`{"session_id":"s1","tool_name":"Read"}`)
	files := []spool.File{{Path: "/repo/a.go", SHA256: []byte{1, 2}, MtimeNs: 7}, {Path: "/repo", Dir: true}}
	for range 3 {
		if err := spool.Append(dir, spool.Envelope{Agent: "claude", CapturedAtNs: at.UnixNano(), Files: files, Payload: payload}); err != nil {
			t.Fatal(err)
		}
	}

	published, err := filepath.Glob(filepath.Join(dir, "*"+spool.FileSuffix))
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 3 {
		t.Fatalf("published %d events, want 3", len(published))
	}
	pending, err := os.ReadDir(filepath.Join(dir, "tmp"))
	if err != nil || len(pending) != 0 {
		t.Fatalf("unpublished temp files %v, err %v", pending, err)
	}
	raw, err := os.ReadFile(published[0])
	if err != nil {
		t.Fatal(err)
	}
	var env spool.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if env.Agent != "claude" || env.CapturedAtNs != at.UnixNano() || string(env.Payload) != string(payload) ||
		!reflect.DeepEqual(env.Files, files) {
		t.Fatalf("envelope %+v", env)
	}
}
