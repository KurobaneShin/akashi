package shellread_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/KurobaneShin/akashi/internal/shellread"
)

func f(p string) shellread.Read { return shellread.Read{Path: filepath.FromSlash(p)} }

func l(p string) shellread.Read { return shellread.Read{Path: filepath.FromSlash(p), Listing: true} }

type testCase struct {
	name       string
	cmd        string
	cwd        string
	reads      []shellread.Read
	incomplete bool
}

func run(t *testing.T, cases []testCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := tc.cwd
			if cwd == "" {
				cwd = "/repo"
			}
			got := shellread.Analyze(tc.cmd, cwd)
			if got.Incomplete != tc.incomplete {
				t.Errorf("Incomplete = %v (%s), want %v", got.Incomplete, got.Reason, tc.incomplete)
			}
			if got.Incomplete != (got.Reason != "") {
				t.Errorf("Reason %q does not match Incomplete %v", got.Reason, got.Incomplete)
			}
			if tc.reads != nil && !slices.Equal(got.Reads, tc.reads) {
				t.Errorf("Reads = %v, want %v", got.Reads, tc.reads)
			}
		})
	}
}

func TestAccepted(t *testing.T) {
	run(t, []testCase{
		{name: "cat", cmd: "cat a.go", reads: []shellread.Read{f("/repo/a.go")}},
		{name: "cat flags and stdin dash", cmd: "cat -n - a.go", reads: []shellread.Read{f("/repo/a.go")}},
		{name: "cat absolute cleaned", cmd: "cat /x/./y//z.go", reads: []shellread.Read{f("/x/y/z.go")}},
		{name: "dedupe keeps first order", cmd: "cat b a b a", reads: []shellread.Read{f("/repo/b"), f("/repo/a")}},
		{name: "quoted words", cmd: `cat 'my file.go' "other \"x\".go" a\ b`, reads: []shellread.Read{f("/repo/my file.go"), f(`/repo/other "x".go`), f("/repo/a b")}},
		{name: "cd then read", cmd: "cd /repo/sub && cat a.go", reads: []shellread.Read{f("/repo/sub/a.go")}},
		{name: "cd relative chain", cmd: "cd sub && cd .. && cat a", reads: []shellread.Read{f("/repo/a")}},
		{name: "cd as the last statement", cmd: "cat a; cd sub", reads: []shellread.Read{f("/repo/a")}},
		{name: "absolute path after an unguarded cd", cmd: "cd sub; cat /repo/a", reads: []shellread.Read{f("/repo/a")}},
		{name: "cd guards a nested && chain", cmd: "cd /repo/sub && cat a && cat b", reads: []shellread.Read{f("/repo/sub/a"), f("/repo/sub/b")}},
		{name: "head -n", cmd: "head -n 5 a; head -n5 b; head -5 c; head --lines=3 d; head -c 10 e; head --bytes 4 g", reads: []shellread.Read{f("/repo/a"), f("/repo/b"), f("/repo/c"), f("/repo/d"), f("/repo/e"), f("/repo/g")}},
		{name: "tail -f", cmd: "tail -f -n 20 log", reads: []shellread.Read{f("/repo/log")}},
		{name: "tail plus offset", cmd: "tail -n +5 a", reads: []shellread.Read{f("/repo/a")}},
		{name: "sed print range", cmd: "sed -n 1,80p a.go", reads: []shellread.Read{f("/repo/a.go")}},
		{name: "sed two files", cmd: "sed -n 1,80p a.go; sed -n 1,80p b.go", reads: []shellread.Read{f("/repo/a.go"), f("/repo/b.go")}},
		{name: "sed -nE and -En", cmd: "sed -nE 5p a; sed -En '$p' b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "sed --quiet -e", cmd: "sed --quiet -e '1,3p;5p' -e '$p' a", reads: []shellread.Read{f("/repo/a")}},
		{name: "sed relative range", cmd: "sed -n '10,+5p' a", reads: []shellread.Read{f("/repo/a")}},
		{name: "sed on stdin", cmd: "cat a | sed -n 1,5p", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep file", cmd: "grep -n 'x' a.go", reads: []shellread.Read{f("/repo/a.go")}},
		{name: "grep clustered", cmd: "grep -rnA3 foo src lib", reads: []shellread.Read{f("/repo/src"), f("/repo/lib")}},
		{name: "grep -nA separate value", cmd: "grep -nA 3 foo a", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep long value", cmd: "grep --max-count=2 --include '*.go' foo a", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep -e makes operands paths", cmd: "grep -e foo a b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "grep -f reads pattern file", cmd: "grep -f pats a", reads: []shellread.Read{f("/repo/pats"), f("/repo/a")}},
		{name: "grep double dash", cmd: "grep -- -x a", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep numeric context", cmd: "grep -5 foo a", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep recursive no path reads cwd", cmd: "grep -rn foo", reads: []shellread.Read{f("/repo")}},
		{name: "grep directories recurse", cmd: "grep -d recurse foo", reads: []shellread.Read{f("/repo")}},
		{name: "grep no path reads stdin", cmd: "cat a | grep foo", reads: []shellread.Read{f("/repo/a")}},
		{name: "grep alone reads stdin", cmd: "grep foo", reads: []shellread.Read{}},
		{name: "rg dir", cmd: "rg -n foo internal", reads: []shellread.Read{f("/repo/internal")}},
		{name: "rg first reads cwd", cmd: "rg -n foo | head", reads: []shellread.Read{f("/repo")}},
		{name: "rg after cd reads new cwd", cmd: "cd /repo/sub && rg foo", reads: []shellread.Read{f("/repo/sub")}},
		{name: "rg later in pipeline reads stdin", cmd: "cat a | rg foo", reads: []shellread.Read{f("/repo/a")}},
		{name: "rg -r is a value flag", cmd: "rg -r bar foo a", reads: []shellread.Read{f("/repo/a")}},
		{name: "rg value flags", cmd: "rg -g '*.go' -t go --max-count 3 --color never foo a b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "rg -e", cmd: "rg -e foo -e bar a", reads: []shellread.Read{f("/repo/a")}},
		{name: "rg --files", cmd: "rg --files src", reads: []shellread.Read{f("/repo/src")}},
		{name: "ls operands are listings", cmd: "ls -la internal docs", reads: []shellread.Read{l("/repo/internal"), l("/repo/docs")}},
		{name: "ls without operand lists cwd", cmd: "ls", reads: []shellread.Read{l("/repo")}},
		{name: "ls then cat same path keeps both", cmd: "ls a; cat a", reads: []shellread.Read{l("/repo/a"), f("/repo/a")}},
		{name: "filters in pipeline", cmd: "cat a | cut -d: -f1 | sort -u | uniq -c | wc -l", reads: []shellread.Read{f("/repo/a")}},
		{name: "sort key", cmd: "cat a | sort -k2,2 -t, -rn", reads: []shellread.Read{f("/repo/a")}},
		{name: "tr character sets", cmd: "cat a | tr -d '\\r' | tr 'a-z' 'A-Z'", reads: []shellread.Read{f("/repo/a")}},
		{name: "echo", cmd: "echo -n hello 'a b'", reads: []shellread.Read{}},
		{name: "cat echo cat", cmd: "cat a.md; echo ----; cat b.md 2>/dev/null", reads: []shellread.Read{f("/repo/a.md"), f("/repo/b.md")}},
		{name: "or list", cmd: "cat a || cat b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "newline list", cmd: "cat a\ncat b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "stderr redirects", cmd: "cat a 2>&1 >/dev/null; cat b >&2", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "output redirect is not a read", cmd: "cat a > out.txt; cat b >> out.txt", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}},
		{name: "input redirect is a read", cmd: "grep foo < a.txt", reads: []shellread.Read{f("/repo/a.txt")}},
		{name: "heredoc quoted", cmd: "cat > f.go <<'EOF'\npackage x\nfunc $a() {}\nEOF", reads: []shellread.Read{}},
		{name: "heredoc literal body", cmd: "cat > f.go <<EOF\nplain text\nEOF", reads: []shellread.Read{}},
		{name: "empty command", cmd: "", reads: []shellread.Read{}},
		{name: "real: cd grep head", cmd: "cd /repo && grep -n 'x' a.go | head", reads: []shellread.Read{f("/repo/a.go")}},
		{name: "real: sed pipe cut", cmd: "sed -n 219,226p docs/gotchas.md | cut -c1-80", reads: []shellread.Read{f("/repo/docs/gotchas.md")}},
		{name: "real: cat pipe head", cmd: "cat engine/render/src/targets.cpp | sed -n 1,215p", reads: []shellread.Read{f("/repo/engine/render/src/targets.cpp")}},
		{name: "real: tail log", cmd: "tail -30 /tmp/x/g1.log", reads: []shellread.Read{f("/tmp/x/g1.log")}},
		{name: "real: ls then cat redirect", cmd: "ls bpf; cat bpf/probe.c 2>/dev/null | head -200", reads: []shellread.Read{l("/repo/bpf"), f("/repo/bpf/probe.c")}},
		{name: "real: ls glob-free pipe wc", cmd: "ls internal | wc -l", reads: []shellread.Read{l("/repo/internal")}},
	})
}

func TestRefused(t *testing.T) {
	run(t, []testCase{
		{name: "unknown command", cmd: "git log --oneline -5", incomplete: true},
		{name: "interpreter heredoc", cmd: "python3 - <<'EOF'\nprint(1)\nEOF", incomplete: true},
		{name: "glob star", cmd: "ls internal internal/*", reads: []shellread.Read{}, incomplete: true},
		{name: "glob question", cmd: "cat a?.go", reads: []shellread.Read{}, incomplete: true},
		{name: "glob bracket", cmd: "cat a[12].go", reads: []shellread.Read{}, incomplete: true},
		{name: "escaped glob is literal", cmd: `cat a\*.go`, reads: []shellread.Read{f("/repo/a*.go")}},
		{name: "quoted glob is literal", cmd: `cat 'a*.go'`, reads: []shellread.Read{f("/repo/a*.go")}},
		{name: "tilde", cmd: "cat ~/a", incomplete: true},
		{name: "tilde after equals", cmd: "echo a=~/x", incomplete: true},
		{name: "tilde after colon", cmd: "cat a:~/x", incomplete: true},
		{name: "tilde behind line continuation", cmd: "cat \\\n~/x", incomplete: true},
		{name: "brace expansion", cmd: "cat {a,b}.go", incomplete: true},
		{name: "variable", cmd: "cat $F", incomplete: true},
		{name: "variable in double quotes", cmd: `cat "$F/a"`, incomplete: true},
		{name: "command substitution", cmd: "cat $(echo a)", incomplete: true},
		{name: "backticks", cmd: "cat `echo a`", incomplete: true},
		{name: "process substitution", cmd: "cat <(echo a)", incomplete: true},
		{name: "arithmetic", cmd: "cat $((1+1))", incomplete: true},
		{name: "ansi-c quote", cmd: "cat $'a\\nb'", incomplete: true},
		{name: "env prefix", cmd: "FOO=bar cat a", incomplete: true},
		{name: "bare assignment", cmd: "FOO=bar", incomplete: true},
		{name: "background", cmd: "cat a &", incomplete: true},
		{name: "negation", cmd: "! cat a", incomplete: true},
		{name: "subshell", cmd: "(cat a)", incomplete: true},
		{name: "group", cmd: "{ cat a; }", incomplete: true},
		{name: "if", cmd: "if true; then cat a; fi", incomplete: true},
		{name: "for", cmd: "for x in a; do cat $x; done", incomplete: true},
		{name: "while", cmd: "while true; do cat a; done", incomplete: true},
		{name: "case", cmd: "case a in a) cat a;; esac", incomplete: true},
		{name: "function", cmd: "f() { cat a; }", incomplete: true},
		{name: "cd without arg", cmd: "cd && cat a", incomplete: true},
		{name: "cd dash", cmd: "cd - && cat a", incomplete: true},
		{name: "cd two args", cmd: "cd a b", incomplete: true},
		{name: "cd variable", cmd: "cd $D", incomplete: true},
		{name: "cd in pipeline", cmd: "cd a | cat b", incomplete: true},
		{name: "dot-dot in a read path may cross a symlink", cmd: "cat link/../a.go", incomplete: true},
		{name: "dot-dot in an absolute read path", cmd: "rg x /repo/link/..", incomplete: true},
		{name: "relative read after cd and ;", cmd: "cd sub; cat a", incomplete: true},
		{name: "relative read after cd and ||", cmd: "cd sub || cat a", incomplete: true},
		{name: "cd on the right of || then &&", cmd: "(cat a || cd sub) && cat b", incomplete: true},
		{name: "cd on the right of || without parentheses", cmd: "cat /repo/a || cd sub && cat b", incomplete: true},
		{name: "cd on the left of || then &&", cmd: "cd sub || true && cat b", incomplete: true},
		{name: "relative read after a guarded chain ends", cmd: "cd sub && cat a; cat b", incomplete: true},
		{name: "cd after cd and ;", cmd: "cd /a; cd b", incomplete: true},
		{name: "relative path without cwd", cmd: "cat a", cwd: "rel", incomplete: true},
		{name: "parse error", cmd: "cat 'a", incomplete: true},
		{name: "sed without -n", cmd: "sed 1,5p a", incomplete: true},
		{name: "sed -i", cmd: "sed -n -i 1p a", incomplete: true},
		{name: "sed -i suffix", cmd: "sed -ni.bak 1p a", incomplete: true},
		{name: "sed -f", cmd: "sed -n -f script a", incomplete: true},
		{name: "sed regex address", cmd: "sed -n '/foo/p' a", incomplete: true},
		{name: "sed write command", cmd: "sed -n '1w out' a", incomplete: true},
		{name: "sed read command", cmd: "sed -n '1r other' a", incomplete: true},
		{name: "sed exec command", cmd: "sed -n '1e ls' a", incomplete: true},
		{name: "sed mixed items", cmd: "sed -n '1p;/x/p' a", incomplete: true},
		{name: "sed no script", cmd: "sed -n", incomplete: true},
		{name: "sed unknown flag", cmd: "sed -n --follow-symlinks 1p a", incomplete: true},
		{name: "rg unknown flag", cmd: "rg --pre cat foo a", incomplete: true},
		{name: "rg unknown short", cmd: "rg -Y foo a", incomplete: true},
		{name: "rg value flag without value", cmd: "rg foo -g", incomplete: true},
		{name: "grep unknown flag", cmd: "grep --exclude-from=x foo a", incomplete: true},
		{name: "grep unknown short", cmd: "grep -Y foo a", incomplete: true},
		{name: "head unknown flag", cmd: "head --zzz a", incomplete: true},
		{name: "filter first in pipeline", cmd: "wc -l", incomplete: true},
		{name: "filter after semicolon", cmd: "cat a; sort", reads: []shellread.Read{f("/repo/a")}, incomplete: true},
		{name: "filter with file operand", cmd: "cat a | sort b", reads: []shellread.Read{f("/repo/a")}, incomplete: true},
		{name: "wc with file", cmd: "cat a | wc -l b", incomplete: true},
		{name: "sort -o", cmd: "cat a | sort -o out", incomplete: true},
		{name: "cut unknown flag", cmd: "cat a | cut --foo", incomplete: true},
		{name: "tr first", cmd: "tr a b", incomplete: true},
		{name: "append fd", cmd: "cat a 3<&0", incomplete: true},
		{name: "here-string", cmd: "cat <<< foo", incomplete: true},
		{name: "heredoc with expansion", cmd: "cat <<EOF\n$HOME\nEOF", incomplete: true},
		{name: "redirect non-literal", cmd: "cat a > $OUT", incomplete: true},
		{name: "redirect all", cmd: "cat a &> out", incomplete: true},
		{name: "clobber redirect", cmd: "cat a >| out", incomplete: true},
		{name: "dup to other fd", cmd: "cat a 2>&3", incomplete: true},
		{name: "reason names first cause", cmd: "git log; cat $F", incomplete: true},
		{name: "reads kept alongside failure", cmd: "cat a; git log; cat b", reads: []shellread.Read{f("/repo/a"), f("/repo/b")}, incomplete: true},
	})
}

func TestFirstReasonWins(t *testing.T) {
	got := shellread.Analyze("git log; cat $F", "/repo")
	if got.Reason != "unsupported command git" {
		t.Fatalf("Reason = %q", got.Reason)
	}
}
