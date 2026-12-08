package shellread

import (
	"regexp"
	"slices"
	"strings"
)

type spec struct {
	flags flagSet
	run   func(a *analyzer, p *parsed, ps pos)
}

const grepName = "grep"

var sedPrint = regexp.MustCompile(`^(\d+|\$)(,(\d+|\$|\+\d+))?p$`)

func commands() map[string]spec {
	lenient := flagSet{lenient: true}
	return map[string]spec{
		"cd":     {flags: lenient, run: runCd},
		"cat":    {flags: lenient, run: runFiles},
		"head":   {flags: headTailFlags(), run: runFiles},
		"tail":   {flags: headTailFlags(), run: runFiles},
		"sed":    {flags: sedFlags(), run: runSed},
		"rg":     {flags: rgFlags(), run: runRg},
		grepName: {flags: grepFlags(), run: runGrep},
		"ls":     {flags: lenient, run: runLs},
		"echo":   {flags: lenient, run: runNothing},
		"wc":     {flags: flagSet{short: "lwcmL", long: "lines words bytes chars max-line-length"}, run: runStdinFilter},
		"cut":    {flags: cutFlags(), run: runStdinFilter},
		"sort":   {flags: sortFlags(), run: runStdinFilter},
		"uniq":   {flags: uniqFlags(), run: runStdinFilter},
		"tr":     {flags: flagSet{short: "cCdst", long: "complement delete squeeze-repeats truncate-set1"}, run: runTr},
	}
}

func headTailFlags() flagSet {
	return flagSet{
		short: "fFqv", shortValue: "nc", digits: true,
		long:      "quiet silent verbose follow retry",
		longValue: "lines bytes",
	}
}

func sedFlags() flagSet {
	return flagSet{
		short: "nEsr", shortValue: "e",
		long: "quiet silent regexp-extended separate", longValue: "expression",
	}
}

func rgFlags() flagSet {
	return flagSet{
		short:      "0LPSUVabcFHhIilNnopqsuvwxz",
		shortValue: "ABCEMTdefgjmrt",
		long: "hidden no-ignore no-ignore-vcs no-ignore-parent no-ignore-dot no-ignore-global " +
			"no-ignore-messages no-messages ignore-case case-sensitive smart-case fixed-strings " +
			"word-regexp line-regexp invert-match count count-matches files-with-matches " +
			"files-without-match files line-number no-line-number with-filename no-filename " +
			"only-matching quiet column heading no-heading pretty json stats follow multiline " +
			"multiline-dotall trim vimgrep no-config null sort-files text binary unrestricted " +
			"search-zip passthru pcre2 one-file-system line-buffered block-buffered crlf " +
			"no-unicode include-zero",
		longValue: "color colors context after-context before-context glob iglob type type-not " +
			"type-add max-count max-depth maxdepth max-filesize regexp file replace threads " +
			"sort sortr encoding",
	}
}

func grepFlags() flagSet {
	return flagSet{
		short:      "abcEFGHhIiLlnoPqRrsTUuVvwxZz",
		shortValue: "ABCDdefm",
		digits:     true,
		long: "basic-regexp extended-regexp fixed-strings perl-regexp ignore-case no-ignore-case " +
			"invert-match word-regexp line-regexp count color no-messages only-matching " +
			"quiet silent with-filename no-filename null-data null files-with-matches " +
			"files-without-match line-number initial-tab byte-offset text recursive " +
			"dereference-recursive no-group-separator line-buffered",
		longValue: "after-context before-context context binary-files devices directories " +
			"exclude exclude-dir include file regexp max-count label group-separator",
	}
}

func cutFlags() flagSet {
	return flagSet{
		short: "snz", shortValue: "dfcb",
		long:      "complement only-delimited zero-terminated",
		longValue: "delimiter fields characters bytes output-delimiter",
	}
}

func sortFlags() flagSet {
	return flagSet{
		short: "bdfgiMhnRrsuVzcC", shortValue: "ktTS",
		long:      "reverse numeric-sort unique ignore-case human-numeric-sort version-sort stable check",
		longValue: "key field-separator buffer-size temporary-directory",
	}
}

func uniqFlags() flagSet {
	return flagSet{
		short: "cdDiuz", shortValue: "fsw",
		long:      "count repeated unique ignore-case all-repeated",
		longValue: "skip-fields skip-chars check-chars",
	}
}

func runNothing(*analyzer, *parsed, pos) {}

func runCd(a *analyzer, p *parsed, ps pos) {
	if ps.piped || len(p.operands) != 1 || p.operands[0] == "-" {
		a.fail("unsupported cd")
		return
	}
	if dir, ok := a.resolve(p.operands[0]); ok {
		a.cwd = dir
		a.cwdUncertain = true
		a.cds++
	}
}

func runFiles(a *analyzer, p *parsed, _ pos) {
	a.readAll(p.operands, false)
}

func runLs(a *analyzer, p *parsed, _ pos) {
	if len(p.operands) == 0 {
		a.read(".", true)
		return
	}
	a.readAll(p.operands, true)
}

func runSed(a *analyzer, p *parsed, _ pos) {
	if !p.has("n", "quiet", "silent") {
		a.fail("sed without -n")
		return
	}
	scripts, files := p.values("e", "expression"), p.operands
	if len(scripts) == 0 && len(files) > 0 {
		scripts, files = files[:1], files[1:]
	}
	if len(scripts) == 0 || slices.ContainsFunc(scripts, notSedPrint) {
		a.fail("sed script is not a print address")
		return
	}
	a.readAll(files, false)
}

func notSedPrint(script string) bool {
	return !sedPrintOnly(script)
}

func sedPrintOnly(script string) bool {
	items := strings.FieldsFunc(script, func(r rune) bool { return r == ';' || r == '\n' })
	if len(items) == 0 {
		return false
	}
	return !slices.ContainsFunc(items, func(it string) bool {
		return !sedPrint.MatchString(strings.TrimSpace(it))
	})
}

func runRg(a *analyzer, p *parsed, ps pos) {
	skip := 1
	if p.has("e", "regexp", "f", "file", "files") {
		skip = 0
	}
	if len(a.searchPaths(p, skip)) == 0 && ps.first {
		a.read(".", false)
	}
}

func runGrep(a *analyzer, p *parsed, _ pos) {
	skip := 1
	if p.has("e", "regexp", "f", "file") {
		skip = 0
	}
	recursive := p.has("r", "R", "recursive", "dereference-recursive") ||
		slices.Contains(p.values("d", "directories"), "recurse")
	if len(a.searchPaths(p, skip)) == 0 && recursive {
		a.read(".", false)
	}
}

func (a *analyzer) searchPaths(p *parsed, skip int) []string {
	a.readAll(p.values("f", "file"), false)
	paths := p.operands[min(skip, len(p.operands)):]
	a.readAll(paths, false)
	return paths
}

func runStdinFilter(a *analyzer, p *parsed, ps pos) {
	if ps.first || len(p.operands) > 0 {
		a.fail("stdin filter with file operand or without upstream")
	}
}

func runTr(a *analyzer, _ *parsed, ps pos) {
	if ps.first {
		a.fail("stdin filter without upstream")
	}
}
