package shellread

import (
	slashpath "path"
	"path/filepath"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type Read struct {
	Path    string
	Listing bool
}

type Result struct {
	Reads      []Read
	Incomplete bool
	Reason     string
}

type pos struct {
	first bool
	piped bool
}

type analyzer struct {
	res          Result
	cwd          string
	cwdUncertain bool
	cds          int
	seen         map[Read]bool
	cmds         map[string]spec
}

func Analyze(command, cwd string) Result {
	a := &analyzer{cwd: cwd, seen: map[Read]bool{}, cmds: commands()}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		a.fail("parse error")
		return a.res
	}
	for _, st := range file.Stmts {
		a.stmt(st, pos{first: true})
	}
	return a.res
}

func (a *analyzer) fail(reason string) {
	if a.res.Incomplete {
		return
	}
	a.res.Incomplete = true
	a.res.Reason = reason
}

func (a *analyzer) resolve(p string) (string, bool) {
	if isAbs(p) {
		return filepath.Clean(p), true
	}
	if !isAbs(a.cwd) {
		a.fail("relative path without absolute cwd")
		return "", false
	}
	if a.cwdUncertain {
		a.fail("relative path after a cd that may have failed")
		return "", false
	}
	return filepath.Join(a.cwd, p), true
}

func isAbs(p string) bool {
	return filepath.IsAbs(p) || slashpath.IsAbs(filepath.ToSlash(p))
}

func (a *analyzer) read(p string, listing bool) {
	if slices.Contains(strings.Split(filepath.ToSlash(p), "/"), "..") {
		a.fail("read path with .. may cross a symlink")
		return
	}
	abs, ok := a.resolve(p)
	if !ok || filepath.ToSlash(abs) == "/dev/null" {
		return
	}
	r := Read{Path: abs, Listing: listing}
	if a.seen[r] {
		return
	}
	a.seen[r] = true
	a.res.Reads = append(a.res.Reads, r)
}

func (a *analyzer) readAll(paths []string, listing bool) {
	for _, p := range paths {
		if p != "-" {
			a.read(p, listing)
		}
	}
}

func (a *analyzer) stmt(st *syntax.Stmt, ps pos) {
	if st.Background || st.Negated || st.Coprocess {
		a.fail("background, negation or coprocess")
		return
	}
	for _, r := range st.Redirs {
		a.redirect(r)
	}
	switch c := st.Cmd.(type) {
	case *syntax.CallExpr:
		a.call(c, ps)
	case *syntax.BinaryCmd:
		a.binary(c, ps)
	default:
		a.fail("unsupported construct")
	}
}

func (a *analyzer) binary(b *syntax.BinaryCmd, ps pos) {
	switch b.Op {
	case syntax.AndStmt:
		before := a.cwdUncertain
		a.stmt(b.X, ps)
		cdInX := a.cwdUncertain && !before
		a.cwdUncertain = before
		a.stmt(b.Y, ps)
		a.cwdUncertain = a.cwdUncertain || cdInX
	case syntax.OrStmt:
		cds := a.cds
		a.stmt(b.X, ps)
		a.stmt(b.Y, ps)
		if a.cds != cds {
			a.fail("cd inside || may not run")
		}
	case syntax.Pipe, syntax.PipeAll:
		a.stmt(b.X, pos{first: ps.first, piped: true})
		a.stmt(b.Y, pos{piped: true})
	default:
		a.fail("unsupported operator")
	}
}

func (a *analyzer) call(c *syntax.CallExpr, ps pos) {
	args, wrapped, ok := a.callArgs(c)
	if !ok {
		return
	}
	if wrapped && args[0] == "cd" {
		a.fail("unsupported cd")
		return
	}
	a.command(args, ps)
}

func (a *analyzer) callArgs(c *syntax.CallExpr) (args []string, wrapped, ok bool) {
	if len(c.Assigns) > 0 && len(c.Args) == 0 {
		a.fail("environment assignment")
		return nil, false, false
	}
	if !a.assigns(c.Assigns) {
		return nil, false, false
	}
	words, ok := a.words(c.Args)
	if !ok || len(words) == 0 {
		return nil, false, false
	}
	args, wrapped, ok = a.unwrapAll(words)
	return args, wrapped || len(c.Assigns) > 0, ok
}

func (a *analyzer) command(args []string, ps pos) {
	if args[0] == "git" {
		a.git(args[1:])
		return
	}
	sp, known := a.cmds[args[0]]
	if !known {
		a.fail("unsupported command " + args[0])
		return
	}
	p, ok := parseArgs(args[1:], sp.flags)
	if !ok {
		a.fail("unsupported flags for " + args[0])
		return
	}
	sp.run(a, p, ps)
}

func (a *analyzer) redirect(r *syntax.Redirect) {
	switch r.Op {
	case syntax.RdrOut, syntax.AppOut:
		a.literal(r.Word)
	case syntax.DplOut:
		a.dupTarget(r.Word)
	case syntax.RdrIn:
		if s, ok := a.literal(r.Word); ok {
			a.read(s, false)
		}
	case syntax.Hdoc, syntax.DashHdoc:
		a.heredoc(r.Hdoc)
	default:
		a.fail("unsupported redirect")
	}
}

func (a *analyzer) dupTarget(w *syntax.Word) {
	s, ok := a.literal(w)
	if ok && s != "1" && s != "2" {
		a.fail("unsupported descriptor duplication")
	}
}

func (a *analyzer) heredoc(w *syntax.Word) {
	if w == nil {
		return
	}
	for _, part := range w.Parts {
		if _, ok := part.(*syntax.Lit); !ok {
			a.fail("here-document with expansion")
			return
		}
	}
}
