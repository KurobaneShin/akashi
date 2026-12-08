package adversarial_test

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
	"github.com/KurobaneShin/akashi/internal/store"
)

type hookPayload struct {
	SessionID     string         `json:"session_id"`
	Cwd           string         `json:"cwd"`
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolUseID     string         `json:"tool_use_id"`
	ToolInput     map[string]any `json:"tool_input"`
	ToolResponse  any            `json:"tool_response,omitempty"`
}

type world struct {
	t     *testing.T
	db    *sql.DB
	home  string
	spool string
	opts  ingest.Options
}

func newWorld(t *testing.T) *world {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "akashi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	home := t.TempDir()
	return &world{t: t, db: db, home: home, spool: filepath.Join(home, "spool")}
}

func (w *world) ingest() ingest.Stats {
	w.t.Helper()
	stats, err := ingest.Run(w.t.Context(), w.db, w.spool, w.opts)
	if err != nil {
		w.t.Fatal(err)
	}
	return stats
}

func (w *world) appendRaw(agent string, payload []byte) {
	w.t.Helper()
	if err := spool.Append(w.spool, spool.Envelope{Agent: agent, CapturedAtNs: time.Now().UnixNano(), Payload: payload}); err != nil {
		w.t.Fatal(err)
	}
}

type session struct {
	w        *world
	agent    string
	id       string
	cwd      string
	at       time.Time
	calls    int
	inFlight func()
}

func (w *world) session(id, cwd string) *session {
	return &session{w: w, agent: "claude", id: id, cwd: cwd, at: time.Now()}
}

func (s *session) emit(hookEvent string, p hookPayload) {
	s.w.t.Helper()
	p.SessionID, p.Cwd, p.HookEventName = s.id, s.cwd, hookEvent
	raw, err := json.Marshal(p)
	if err != nil {
		s.w.t.Fatal(err)
	}
	s.at = s.at.Add(time.Millisecond)
	files, err := capture.Decode(raw).Files(s.w.spool)
	if err != nil {
		s.w.t.Fatal(err)
	}
	env := spool.Envelope{Agent: s.agent, CapturedAtNs: s.at.UnixNano(), Files: files, Payload: raw}
	if err := spool.Append(s.w.spool, env); err != nil {
		s.w.t.Fatal(err)
	}
}

func (s *session) start(tool string, input map[string]any) hookPayload {
	s.calls++
	p := hookPayload{ToolName: tool, ToolUseID: s.id + "-call-" + strconv.Itoa(s.calls), ToolInput: input}
	s.emit("PreToolUse", p)
	return p
}

func (s *session) call(tool string, input map[string]any, response any) string {
	p := s.start(tool, input)
	p.ToolResponse = response
	s.emit("PostToolUse", p)
	return p.ToolUseID
}

func (s *session) trust() string {
	s.w.t.Helper()
	var trust string
	err := s.w.db.QueryRowContext(s.w.t.Context(), "select writer_trust from sessions where id = ?", s.id).Scan(&trust)
	if err != nil {
		s.w.t.Fatal(err)
	}
	return trust
}

type readRow struct {
	path string
	hash []byte
}

func (w *world) readSet(sessionID string) map[string]readRow {
	w.t.Helper()
	rows, err := w.db.QueryContext(w.t.Context(),
		"select tool_use_id, path, content_hash from read_set where session_id = ?", sessionID)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string]readRow{}
	for rows.Next() {
		var id string
		var row readRow
		if err := rows.Scan(&id, &row.path, &row.hash); err != nil {
			w.t.Fatal(err)
		}
		got[id] = row
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return got
}

type gitRepo struct {
	t   *testing.T
	dir string
	env []string
}

func newRepo(t *testing.T) *gitRepo {
	t.Helper()
	noConfig := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(noConfig, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	repo := &gitRepo{
		t:   t,
		dir: t.TempDir(),
		env: append(os.Environ(), "GIT_CONFIG_GLOBAL="+noConfig, "GIT_CONFIG_NOSYSTEM=1"),
	}
	repo.git("init", "-q", "-b", "main")
	return repo
}

func (r *gitRepo) git(args ...string) string {
	r.t.Helper()
	full := append([]string{"-c", "user.name=gate", "-c", "user.email=gate@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(r.t.Context(), "git", full...) //nolint:gosec // fixed git binary; args come from the test itself
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *gitRepo) commit(files map[string]string, modTime time.Time) {
	r.t.Helper()
	for name, content := range files {
		path := filepath.Join(r.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "change")
}

func (r *gitRepo) path(name string) string {
	return filepath.Join(r.dir, filepath.FromSlash(name))
}

func (r *gitRepo) committedHash(name string) []byte {
	r.t.Helper()
	sum := sha256.Sum256([]byte(r.git("show", "HEAD:"+name)))
	return sum[:]
}
