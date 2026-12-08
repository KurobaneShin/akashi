package project_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/KurobaneShin/akashi/internal/project"
)

func TestNormalizeRemote(t *testing.T) {
	cases := map[string]string{ //nolint:gosec // the user:token URL is a fake credential that normalization must drop
		"git@github.com:KurobaneShin/akashi.git":             "github.com/KurobaneShin/akashi",
		"https://github.com/KurobaneShin/akashi.git":         "github.com/KurobaneShin/akashi",
		"https://user:token@GitHub.com/KurobaneShin/akashi/": "github.com/KurobaneShin/akashi",
		"ssh://git@gitlab.example.com:2222/team/app.git":     "gitlab.example.com/team/app",
		"git://example.org/mirror/repo":                      "example.org/mirror/repo",
		"https://dev.azure.com/org/proj/_git/repo":           "dev.azure.com/org/proj/_git/repo",
		"github.com:KurobaneShin/akashi":                     "github.com/KurobaneShin/akashi",
		"http://github.com/KurobaneShin/akashi?ref=x#readme": "github.com/KurobaneShin/akashi",
	}
	for remote, want := range cases {
		if got := project.NormalizeRemote(remote); got != want {
			t.Errorf("NormalizeRemote(%q) = %q, want %q", remote, got, want)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // fixed git binary; args come from the test itself
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestResolveUsesTheOriginRemoteFromAnySubdirectory(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		git(t, dir, "init", "-q")
		git(t, dir, "remote", "add", "origin", "git@github.com:KurobaneShin/akashi.git")
		git(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	}
	idA := project.Resolve(t.Context(), filepath.Join(a, "."))
	idB := project.Resolve(t.Context(), b)
	if idA.ID != "github.com/KurobaneShin/akashi" || idA.ID != idB.ID {
		t.Fatalf("ids %q and %q, want both github.com/KurobaneShin/akashi", idA.ID, idB.ID)
	}
	if len(idA.Commit) != 40 {
		t.Fatalf("commit %q, want a full sha", idA.Commit)
	}
}

func TestResolveWithoutRemoteUsesTheRepositoryRoot(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	sub := filepath.Join(root, "sub")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "x")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	got := project.Resolve(t.Context(), sub)
	want := project.Resolve(t.Context(), root)
	if got.ID == "" || got.ID != want.ID || got.Root != want.Root {
		t.Fatalf("from sub %+v, from root %+v; want the same root identity", got, want)
	}
}

func TestResolveOutsideGitUsesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	got := project.Resolve(t.Context(), dir)
	if got.ID != filepath.Clean(dir) || got.Commit != "" {
		t.Fatalf("outside git: %+v, want id %q and no commit", got, dir)
	}
}
