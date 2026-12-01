// Command docgen keeps the documentation in README.md and docs/*.md in sync
// with the code.
//
// It regenerates the content between
// "<!-- BEGIN GENERATED: <name> ... -->" and "<!-- END GENERATED: <name> -->"
// markers from the Makefile, go.mod, the route table, a freshly bootstrapped
// database and the i18n labels, and checks that file paths, internal Go
// symbols and relative links in the hand-written parts exist.
//
// Usage:
//
//	go run ./cmd/docgen          # rewrite generated sections, then check references
//	go run ./cmd/docgen -check   # fail if sections are stale or references are broken
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "report stale generated sections instead of rewriting them")
	flag.Parse()

	problems, err := run(*root, !*check)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}

// run regenerates (write) or checks the generated sections and checks
// references. It returns the problems found; err is set for failures that
// prevent the check itself.
func run(root string, write bool) ([]string, error) {
	files, err := docFiles(root)
	if err != nil {
		return nil, err
	}
	sections, err := generateSections(root)
	if err != nil {
		return nil, err
	}
	problems, err := syncDocs(root, files, sections, write)
	if err != nil {
		return nil, err
	}
	refs, err := checkReferences(root, files)
	if err != nil {
		return nil, err
	}
	return append(problems, refs...), nil
}

// docFiles returns README.md and the sorted docs/*.md files, relative to root
// with forward slashes.
func docFiles(root string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(root, "README.md")); err != nil {
		return nil, err
	}
	matches, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		return nil, err
	}
	files := []string{"README.md"}
	var docs []string
	for _, m := range matches {
		docs = append(docs, "docs/"+filepath.Base(m))
	}
	sort.Strings(docs)
	return append(files, docs...), nil
}

// syncDocs replaces the generated sections in files. With write it rewrites
// changed files; otherwise it reports each stale file. It fails on malformed
// markers, unknown section names and sections that appear in no file.
func syncDocs(root string, files []string, sections map[string]string, write bool) ([]string, error) {
	used := map[string]bool{}
	updates := map[string]string{}
	var stale []string
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		names, err := sectionNames(string(raw))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, n := range names {
			used[n] = true
		}
		updated, err := replaceSections(string(raw), sections)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if updated != string(raw) {
			updates[file] = updated
			stale = append(stale, file)
		}
	}

	var unused []string
	for name := range sections {
		if !used[name] {
			unused = append(unused, name)
		}
	}
	if len(unused) > 0 {
		sort.Strings(unused)
		return nil, fmt.Errorf("generated sections not used in any file: %s", strings.Join(unused, ", "))
	}

	if !write {
		problems := make([]string, len(stale))
		for i, file := range stale {
			problems[i] = file + " is stale; run make docs"
		}
		return problems, nil
	}
	for _, file := range stale {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte(updates[file]), 0o644); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
