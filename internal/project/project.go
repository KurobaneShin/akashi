package project

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
)

type Identity struct {
	ID     string
	Root   string
	Commit string
}

func Resolve(ctx context.Context, dir string) Identity {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	root := gitOutput(ctx, abs, "rev-parse", "--show-toplevel")
	if root == "" {
		return Identity{ID: abs, Root: abs}
	}
	root = filepath.Clean(root)
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	id := Identity{ID: root, Root: root, Commit: gitOutput(ctx, root, "rev-parse", "--verify", "-q", "HEAD")}
	if remote := NormalizeRemote(gitOutput(ctx, root, "config", "--get", "remote.origin.url")); remote != "" {
		id.ID = remote
	}
	return id
}

func gitOutput(ctx context.Context, dir string, args ...string) string {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output() //nolint:gosec // fixed git binary; args are constants and the session's directory
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func NormalizeRemote(remote string) string {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return ""
	}
	host, path := splitRemote(remote)
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" {
		return path
	}
	return strings.ToLower(host) + "/" + path
}

func splitRemote(remote string) (host, path string) {
	if u, err := url.Parse(remote); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Hostname(), u.Path
	}
	if before, after, found := strings.Cut(remote, ":"); found && len(before) > 1 && !strings.Contains(before, "/") {
		_, host, _ = strings.Cut(before, "@")
		if host == "" {
			host = before
		}
		return host, after
	}
	return "", remote
}
