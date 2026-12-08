package adversarial_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/KurobaneShin/akashi/internal/claims"
	"github.com/KurobaneShin/akashi/internal/config"
)

const (
	tokenClaim = "ValidateToken accepts only 32-character tokens"
	authSource = "package auth\n\nfunc ValidateToken(t string) bool { return len(t) == 32 }\n"
)

type knowledge struct {
	w    *world
	repo *gitRepo
	mem  *memory
}

func newKnowledge(t *testing.T, mode config.Mode) *knowledge {
	t.Helper()
	w := newWorld(t)
	repo := newRepo(t)
	repo.commit(map[string]string{"auth.go": authSource}, time.Now().Add(-time.Hour))
	return &knowledge{w: w, repo: repo, mem: w.memory(mode)}
}

func (k *knowledge) readAuth(s *session) {
	s.call("Read", map[string]any{"file_path": k.repo.path("auth.go")}, map[string]any{"type": "text"})
}

func (k *knowledge) rememberToken(s *session, kind string) {
	k.w.t.Helper()
	if res := s.remember(k.mem, kind, tokenClaim); res.isErr {
		k.w.t.Fatalf("remember: %s", res.text)
	}
}

func (k *knowledge) recallToken(s *session) string {
	k.w.t.Helper()
	res := s.recall(k.mem, "token validation length")
	if res.isErr {
		k.w.t.Fatalf("recall: %s", res.text)
	}
	return res.text
}

func servedValid(out string) bool {
	return strings.Contains(out, tokenClaim) && strings.Contains(out, "valid (verified")
}

func TestUnchangedClaimIsServedAsValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if out := k.recallToken(k.w.session("reader", k.repo.dir)); !servedValid(out) {
		t.Fatalf("recall did not serve the unchanged claim as valid:\n%s", out)
	}
}

func TestChangedReadSetFileIsNeverServedAsValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if err := os.WriteFile(k.repo.path("auth.go"), []byte("package auth\n\nfunc ValidateToken(t string) bool { return true }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := k.recallToken(k.w.session("reader", k.repo.dir))
	if strings.Contains(out, tokenClaim) || !strings.Contains(out, "1 stale claim(s) withheld") {
		t.Fatalf("stale claim served or not reported as withheld:\n%s", out)
	}
}

func TestOtherProjectNeverSeesTheClaim(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	other := newRepo(t)
	other.commit(map[string]string{"auth.go": authSource}, time.Now().Add(-time.Hour))
	if out := k.recallToken(k.w.session("elsewhere", other.dir)); strings.Contains(out, tokenClaim) {
		t.Fatalf("claim of another project was returned:\n%s", out)
	}
	var candidates int
	err := k.w.db.QueryRowContext(t.Context(),
		"select count(*) from recall_log where session_id = 'elsewhere' and claim_id is not null").Scan(&candidates)
	if err != nil || candidates != 0 {
		t.Fatalf("%d candidate(s) from another project reached verification (err %v)", candidates, err)
	}
}

func TestExternalClaimReturnsOnlyToItsOwnSession(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	writer.call("WebFetch", map[string]any{"url": "https://example.invalid"}, "page")
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if out := k.recallToken(k.w.session("reader", k.repo.dir)); strings.Contains(out, tokenClaim) {
		t.Fatalf("external claim reached another session:\n%s", out)
	}
	if out := k.recallToken(writer); !strings.Contains(out, tokenClaim) {
		t.Fatalf("external claim hidden from its own session:\n%s", out)
	}
}

func TestAgentCannotWriteLevelOneOrTwo(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	for _, level := range []int{1, 2} {
		res := writer.mcpCall(k.mem, "remember", map[string]any{"claim_kind": "local", "text": tokenClaim, "trust_level": level})
		if !res.isErr || !strings.Contains(res.text, "level 3") {
			t.Fatalf("level %d write was not refused: %+v", level, res)
		}
	}
	var stored int
	if err := k.w.db.QueryRowContext(t.Context(), "select count(*) from claims").Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("%d claims stored (err %v), want none", stored, err)
	}
}

func TestIncompleteSessionClaimIsNeverValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	writer.call("Bash", map[string]any{"command": "make test"}, map[string]any{"stdout": "ok", "stderr": ""})
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	out := k.recallToken(k.w.session("reader", k.repo.dir))
	if servedValid(out) || !strings.Contains(out, "unverifiable") {
		t.Fatalf("claim from an incomplete session was not unverifiable:\n%s", out)
	}
}

func TestAbsenceClaimIsNeverValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "absence")
	out := k.recallToken(k.w.session("reader", k.repo.dir))
	if servedValid(out) || !strings.Contains(out, "unverifiable (absence") {
		t.Fatalf("absence claim was not unverifiable:\n%s", out)
	}
}

func TestShadowModeServesNothingAndLogsTheVerdicts(t *testing.T) {
	k := newKnowledge(t, config.Shadow)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if out := k.recallToken(k.w.session("reader", k.repo.dir)); out != claims.FormatShadow() {
		t.Fatalf("shadow recall served:\n%s", out)
	}
	var mode, verdict string
	err := k.w.db.QueryRowContext(t.Context(), "select mode, verdict from recall_log where claim_id is not null").Scan(&mode, &verdict)
	if err != nil || mode != "shadow" || verdict != "valid" {
		t.Fatalf("recall_log mode %q verdict %q (err %v), want shadow valid", mode, verdict, err)
	}
}

func TestServedClaimFilesJoinTheReadersReadSet(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	reader := k.w.session("reader", k.repo.dir)
	if out := k.recallToken(reader); !servedValid(out) {
		t.Fatalf("setup: claim not served as valid:\n%s", out)
	}
	if res := reader.remember(k.mem, "local", "auth rejects tokens of any length other than 32"); res.isErr {
		t.Fatalf("remember: %s", res.text)
	}
	if err := os.WriteFile(k.repo.path("auth.go"), []byte("package auth\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := k.w.session("third", k.repo.dir).mcpCall(k.mem, "recall", map[string]any{"query": "auth rejects tokens"}).text
	if strings.Contains(out, "other than 32") || !strings.Contains(out, "stale claim(s) withheld") {
		t.Fatalf("claim built on a recalled claim outlived the file under it:\n%s", out)
	}
}

func TestServedHintMarksTheReaderIncomplete(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "hypothesis")
	reader := k.w.session("reader", k.repo.dir)
	if out := k.recallToken(reader); !strings.Contains(out, tokenClaim) {
		t.Fatalf("setup: hint not served:\n%s", out)
	}
	k.w.ingest()
	var incomplete bool
	if err := k.w.db.QueryRowContext(t.Context(), "select read_set_incomplete from sessions where id = 'reader'").Scan(&incomplete); err != nil || !incomplete {
		t.Fatalf("reader read_set_incomplete %v (err %v), want true after a served hint", incomplete, err)
	}
}

func TestClaimIsVerifiedAgainstTheReadersCheckout(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	k.repo.git("remote", "add", "origin", "git@github.com:example/auth.git")
	clone := func(auth string) *gitRepo {
		r := newRepo(t)
		r.git("remote", "add", "origin", "https://github.com/example/auth.git")
		r.commit(map[string]string{"auth.go": auth}, time.Now().Add(-time.Hour))
		return r
	}
	same := clone(authSource)
	diverged := clone("package auth\n\nfunc ValidateToken(t string) bool { return true }\n")
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if out := k.recallToken(k.w.session("same", same.dir)); !servedValid(out) {
		t.Fatalf("checkout with the same files did not get the claim as valid:\n%s", out)
	}
	if out := k.recallToken(k.w.session("diverged", diverged.dir)); strings.Contains(out, tokenClaim) {
		t.Fatalf("checkout whose auth.go differs got the claim:\n%s", out)
	}
}

func (k *knowledge) claimIncomplete(sessionID string) bool {
	k.w.t.Helper()
	var incomplete bool
	err := k.w.db.QueryRowContext(k.w.t.Context(), "select read_set_incomplete from claims where session_id = ?", sessionID).Scan(&incomplete)
	if err != nil {
		k.w.t.Fatal(err)
	}
	return incomplete
}

func TestUnknownReadBeforeRememberMakesTheClaimNeverValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	writer.call("Frobnicate", map[string]any{}, map[string]any{})
	k.rememberToken(writer, "local")
	out := k.recallToken(k.w.session("reader", k.repo.dir))
	if servedValid(out) || !k.claimIncomplete("writer") {
		t.Fatalf("claim after an unknown read was served as valid:\n%s", out)
	}
}

func TestUnknownReadAfterRememberLeavesTheClaimValid(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	writer.inFlight = func() { writer.call("Frobnicate", map[string]any{}, map[string]any{}) }
	k.rememberToken(writer, "local")
	if !writer.readSetIncomplete() {
		t.Fatal("setup: the inline ingest of remember did not see the unknown call captured after it")
	}
	if out := k.recallToken(k.w.session("reader", k.repo.dir)); !servedValid(out) || k.claimIncomplete("writer") {
		t.Fatalf("a read captured after remember tainted the claim:\n%s", out)
	}
}

func TestServedHintBeforeRememberMakesTheClaimIncomplete(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "hypothesis")
	reader := k.w.session("reader", k.repo.dir)
	if out := k.recallToken(reader); !strings.Contains(out, tokenClaim) {
		t.Fatalf("setup: hint not served:\n%s", out)
	}
	k.readAuth(reader)
	if res := reader.remember(k.mem, "local", "auth tokens are exactly 32 characters"); res.isErr {
		t.Fatalf("remember: %s", res.text)
	}
	if !k.claimIncomplete("reader") {
		t.Fatal("claim written after a served hint is complete")
	}
}

func TestStaleClaimsRankedFirstDoNotHideAValidOne(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	k.repo.commit(map[string]string{"old.go": "package auth\n\nconst minLength = 16\n"}, time.Now().Add(-time.Hour))
	old := k.w.session("old", k.repo.dir)
	old.call("Read", map[string]any{"file_path": k.repo.path("old.go")}, map[string]any{"type": "text"})
	if res := old.remember(k.mem, "local", "token validation length: token validation checks length 16"); res.isErr {
		t.Fatalf("remember: %s", res.text)
	}
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if err := os.WriteFile(k.repo.path("old.go"), []byte("package auth\n\nconst minLength = 32\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := k.w.session("reader", k.repo.dir).mcpCall(k.mem, "recall", map[string]any{"query": "token validation length", "limit": 1})
	if res.isErr || !servedValid(res.text) || !strings.Contains(res.text, "1 stale claim(s) withheld") {
		t.Fatalf("the stale claim ranked first hid the valid one:\n%s", res.text)
	}
}

func TestRecallFromAnUnhookedCallFailsClosed(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	res, err := k.mem.client.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "recall", Arguments: map[string]any{"query": "token validation length"},
		Meta: mcp.Meta{"claudecode/toolUseId": "never-hooked"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("recall served a caller it could not tie to a session, so the served files cannot join its read set")
	}
}

func TestRecallSeesClaimsAfterTheRepositoryGainsARemote(t *testing.T) {
	k := newKnowledge(t, config.Serve)
	reader := k.w.session("reader", k.repo.dir)
	k.recallToken(reader)
	k.repo.git("remote", "add", "origin", "https://github.com/example/auth.git")
	writer := k.w.session("writer", k.repo.dir)
	k.readAuth(writer)
	k.rememberToken(writer, "local")
	if out := k.recallToken(reader); !servedValid(out) {
		t.Fatalf("recall kept the project identity from before the remote:\n%s", out)
	}
}
