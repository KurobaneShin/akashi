package shellread

import (
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var (
	timeoutDuration = regexp.MustCompile(`^\d+(\.\d+)?[smhd]?$`)
	signalName      = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	envAssignment   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

func harmlessName(name string) bool {
	switch name {
	case "LANG", "LANGUAGE", "TZ", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "FORCE_COLOR",
		"TERM", "COLUMNS", "LINES", "GREP_COLOR", "GREP_COLORS", "GIT_PAGER", "PAGER":
		return true
	default:
		return strings.HasPrefix(name, "LC_") && len(name) > len("LC_")
	}
}

func harmlessValue(name, value string) bool {
	if name == "GIT_PAGER" || name == "PAGER" {
		return value == "" || value == "cat"
	}
	return true
}

func (a *analyzer) assignment(name, value string) bool {
	if !harmlessName(name) || !harmlessValue(name, value) {
		a.fail("environment assignment " + name)
		return false
	}
	return true
}

func (a *analyzer) assigns(list []*syntax.Assign) bool {
	for _, as := range list {
		if !a.assign(as) {
			return false
		}
	}
	return true
}

func (a *analyzer) assign(as *syntax.Assign) bool {
	if as.Name == nil || as.Append || as.Array != nil || as.Index != nil {
		a.fail("environment assignment")
		return false
	}
	name := as.Name.Value
	if !harmlessName(name) {
		a.fail("environment assignment " + name)
		return false
	}
	if as.Value == nil {
		return a.assignment(name, "")
	}
	value, ok := a.literal(as.Value)
	return ok && a.assignment(name, value)
}

func (a *analyzer) unwrapAll(args []string) (inner []string, wrapped, ok bool) {
	for {
		rest, isWrapper, ok := a.unwrap(args)
		if !ok || len(rest) == 0 {
			return nil, wrapped, false
		}
		if !isWrapper {
			return rest, wrapped, true
		}
		args, wrapped = rest, true
	}
}

func (a *analyzer) unwrap(args []string) (rest []string, isWrapper, ok bool) {
	switch args[0] {
	case "env":
		rest, ok = a.unwrapEnv(args[1:])
		return rest, true, ok
	case "timeout":
		rest, ok = a.unwrapTimeout(args[1:])
		return rest, true, ok
	default:
		return args, false, true
	}
}

func (a *analyzer) unwrapEnv(args []string) ([]string, bool) {
	i := 0
	for i < len(args) && (args[i] == "-i" || args[i] == "--ignore-environment") {
		i++
	}
	i, ok := a.envAssignments(args, i)
	if !ok {
		return nil, false
	}
	if i < len(args) && strings.HasPrefix(args[i], "-") {
		a.fail("unsupported flags for env")
		return nil, false
	}
	return args[i:], true
}

func (a *analyzer) envAssignments(args []string, i int) (int, bool) {
	for i < len(args) && envAssignment.MatchString(args[i]) {
		name, value, _ := strings.Cut(args[i], "=")
		if !a.assignment(name, value) {
			return i, false
		}
		i++
	}
	return i, true
}

func (a *analyzer) unwrapTimeout(args []string) ([]string, bool) {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		n, ok := timeoutFlag(args[i:])
		if !ok {
			a.fail("unsupported flags for timeout")
			return nil, false
		}
		i += n
	}
	if i+1 >= len(args) || !timeoutDuration.MatchString(args[i]) {
		a.fail("unsupported flags for timeout")
		return nil, false
	}
	return args[i+1:], true
}

func timeoutFlag(args []string) (int, bool) {
	arg := args[0]
	switch arg {
	case "--preserve-status", "--foreground", "-v", "--verbose":
		return 1, true
	case "-s":
		return timeoutValue(args, signalName)
	case "-k":
		return timeoutValue(args, timeoutDuration)
	}
	if v, ok := strings.CutPrefix(arg, "--signal="); ok {
		return 1, signalName.MatchString(v)
	}
	if v, ok := strings.CutPrefix(arg, "--kill-after="); ok {
		return 1, timeoutDuration.MatchString(v)
	}
	return 0, false
}

func timeoutValue(args []string, valid *regexp.Regexp) (int, bool) {
	return 2, len(args) > 1 && valid.MatchString(args[1])
}
