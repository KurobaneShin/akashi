package shellread

import "strings"

type gitSpec struct {
	letters string
	longs   []string
}

func gitReader(sub string) (gitSpec, bool) {
	common := []string{"ext-diff", "textconv", "no-index", "output", "open-files-in-pager"}
	switch sub {
	case "status", "diff", "log", "show", "rev-parse":
		return gitSpec{"O", common}, true
	case grepName:
		return gitSpec{"Of", append(common, "file")}, true
	case "blame":
		return gitSpec{"OS", append(common, "contents", "ignore-revs-file")}, true
	case "ls-files":
		return gitSpec{"OX", append(common, "exclude-from")}, true
	default:
		return gitSpec{}, false
	}
}

func gitWriter(sub string) (gitSpec, bool) {
	interactive := []string{"patch", "interactive"}
	switch sub {
	case "fetch", "pull", "push":
		return gitSpec{"i", interactive}, true
	case "add", "commit", "checkout", "switch", "restore", "reset", "merge",
		"rebase", "cherry-pick", "revert", "rm", "mv":
		return gitSpec{"ip", interactive}, true
	default:
		return gitSpec{}, false
	}
}

func (a *analyzer) git(args []string) {
	dir, i, ok := a.gitGlobals(args)
	if !ok {
		return
	}
	if i == len(args) {
		a.fail("unsupported git without subcommand")
		return
	}
	sub, rest := args[i], args[i+1:]
	if spec, ok := gitReader(sub); ok {
		a.gitRead(spec, rest, dir)
		return
	}
	if spec, ok := gitWriter(sub); ok {
		a.gitCheck(spec, rest)
		return
	}
	a.fail("unsupported git subcommand " + sub)
}

func (a *analyzer) gitGlobals(args []string) (dir string, next int, ok bool) {
	for next < len(args) && strings.HasPrefix(args[next], "-") {
		used, d, ok := a.gitGlobal(args[next:], dir)
		if !ok {
			return "", 0, false
		}
		dir, next = d, next+used
	}
	return dir, next, true
}

func (a *analyzer) gitGlobal(args []string, dir string) (used int, newDir string, ok bool) {
	switch {
	case args[0] == "--no-pager":
		return 1, dir, true
	case args[0] == "-C" && len(args) > 1:
		return 2, composeDir(dir, args[1]), true
	case args[0] == "-c" && len(args) > 1:
		return 2, dir, a.gitConfig(args[1])
	}
	name, _, _ := strings.Cut(args[0], "=")
	a.fail("unsupported git option " + name)
	return 0, dir, false
}

func composeDir(dir, next string) string {
	switch {
	case next == "":
		return dir
	case dir == "" || isAbs(next):
		return next
	default:
		return dir + "/" + next
	}
}

func (a *analyzer) gitConfig(setting string) bool {
	key, _, _ := strings.Cut(setting, "=")
	lower := strings.ToLower(key)
	if strings.HasPrefix(lower, "color.") || lower == "core.quotepath" {
		return true
	}
	a.fail("unsupported git config " + key)
	return false
}

func (a *analyzer) gitRead(spec gitSpec, args []string, dir string) {
	if !a.gitCheck(spec, args) {
		return
	}
	if dir == "" {
		dir = "."
	}
	a.read(dir, true)
}

func (a *analyzer) gitCheck(spec gitSpec, args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return true
		}
		if refusedArg(arg, spec) {
			name, _, _ := strings.Cut(arg, "=")
			a.fail("unsupported git flag " + name)
			return false
		}
	}
	return true
}

func refusedArg(arg string, spec gitSpec) bool {
	if long, isLong := strings.CutPrefix(arg, "--"); isLong {
		name, _, _ := strings.Cut(long, "=")
		return abbreviates(name, spec.longs)
	}
	return len(arg) > 1 && arg[0] == '-' && strings.ContainsAny(arg[1:], spec.letters)
}

func abbreviates(name string, longs []string) bool {
	if name == "" {
		return false
	}
	for _, l := range longs {
		if strings.HasPrefix(l, name) {
			return true
		}
	}
	return false
}
