package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"

	"github.com/KurobaneShin/akashi/internal/shellread"
)

const topReasons = 15

type tally struct {
	total    int
	accepted int
	reasons  map[string]int
}

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: bashsample <file> [cwd]")
		os.Exit(2)
	}
	cwd := "/repo"
	if len(os.Args) == 3 {
		cwd = os.Args[2]
	}
	t, err := count(os.Args[1], cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	t.print()
}

func count(path, cwd string) (*tally, error) {
	file, err := os.Open(path) //nolint:gosec // the sample path is the tool's argument
	if err != nil {
		return nil, fmt.Errorf("open sample: %w", err)
	}
	defer func() { _ = file.Close() }()
	t := &tally{reasons: map[string]int{}}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for scanner.Scan() {
		t.add(shellread.Analyze(scanner.Text(), cwd))
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read sample: %w", err)
	}
	return t, nil
}

func (t *tally) add(res shellread.Result) {
	t.total++
	if res.Incomplete {
		t.reasons[res.Reason]++
		return
	}
	t.accepted++
}

func (t *tally) print() {
	pct := 0.0
	if t.total > 0 {
		pct = 100 * float64(t.accepted) / float64(t.total)
	}
	fmt.Printf("total %d\naccepted %d (%.1f%%)\ntop %d reasons\n", t.total, t.accepted, pct, topReasons)
	names := make([]string, 0, len(t.reasons))
	for r := range t.reasons {
		names = append(names, r)
	}
	sort.Slice(names, func(i, j int) bool {
		if t.reasons[names[i]] != t.reasons[names[j]] {
			return t.reasons[names[i]] > t.reasons[names[j]]
		}
		return names[i] < names[j]
	})
	for _, r := range names[:min(topReasons, len(names))] {
		fmt.Printf("%6d  %s\n", t.reasons[r], r)
	}
}
