package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func isDirective(text string) bool {
	return strings.HasPrefix(text, "//go:") ||
		strings.HasPrefix(text, "//nolint") ||
		strings.HasPrefix(text, "//line ") ||
		strings.HasPrefix(text, "// SPDX-License-Identifier:")
}

func findComments(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}
	var found []string
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if !isDirective(comment.Text) {
				found = append(found, fmt.Sprintf("%s: %s", fset.Position(comment.Pos()), comment.Text))
			}
		}
	}
	return found, nil
}

func skipDir(path, name string) bool {
	if path == "." {
		return false
	}
	return name == "vendor" || name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".")
}

func scanFile(fsys fs.FS, root, path string) ([]string, error) {
	src, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return findComments(filepath.Join(root, path), src)
}

func scan(root string) ([]string, error) {
	fsys := os.DirFS(root)
	var violations []string
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && skipDir(path, entry.Name()) {
			return fs.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		found, err := scanFile(fsys, root, path)
		violations = append(violations, found...)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}
	return violations, nil
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	violations, err := scan(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if len(violations) > 0 {
		for _, violation := range violations {
			fmt.Println(violation)
		}
		fmt.Fprintf(os.Stderr, "%d comment(s) found; see AGENTS.md\n", len(violations))
		os.Exit(1)
	}
}
