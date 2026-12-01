package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repoRoot = "../.."

func TestDocsUpToDate(t *testing.T) {
	files, err := docFiles(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	sections, err := generateSections(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := syncDocs(repoRoot, files, sections, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stale {
		t.Errorf("%s (run `make docs` and commit the result)", s)
	}
}

func TestDocReferences(t *testing.T) {
	files, err := docFiles(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	problems, err := checkReferences(repoRoot, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Errorf("%s (fix the docs, then run `make docs`)", p)
	}
}

func TestParseMakeTargets(t *testing.T) {
	makefile := `.PHONY: run build

# URLs for frontend dependencies
HTMX_URL := https://example.com/htmx.js

## run: Compile and start the application
run:
	go run ./cmd/server

##build: missing space is not a target comment
## build: Compile the Go binary to bin/server
build:
	go build
`
	got := parseMakeTargets(makefile)
	want := []makeTarget{
		{"run", "Compile and start the application"},
		{"build", "Compile the Go binary to bin/server"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d targets %v, want %v", len(got), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("target %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestReplaceSections(t *testing.T) {
	sections := map[string]string{"a": "alpha", "b": "beta\nline 2\n"}
	in := "# Title\n\n<!-- BEGIN GENERATED: a -->\nold\n<!-- END GENERATED: a -->\n\ntext\n\n<!-- BEGIN GENERATED: b -->\n<!-- END GENERATED: b -->\n"
	want := "# Title\n\n" +
		beginLine("a") + "\n\nalpha\n\n" + endLine("a") + "\n\ntext\n\n" +
		beginLine("b") + "\n\nbeta\nline 2\n\n" + endLine("b") + "\n"

	got, err := replaceSections(in, sections)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	again, err := replaceSections(got, sections)
	if err != nil {
		t.Fatal(err)
	}
	if again != got {
		t.Errorf("second run changed the output:\n%s", again)
	}

	stripped := stripGenerated(got)
	if strings.Contains(stripped, "alpha") || strings.Contains(stripped, "GENERATED") || !strings.Contains(stripped, "text") {
		t.Errorf("stripGenerated kept generated content or dropped prose:\n%s", stripped)
	}
	if strings.Count(stripped, "\n") != strings.Count(got, "\n") {
		t.Errorf("stripGenerated changed the line count")
	}

	errCases := map[string]string{
		"unknown name": "<!-- BEGIN GENERATED: nope -->\n<!-- END GENERATED: nope -->\n",
		"missing END":  "<!-- BEGIN GENERATED: a -->\nold\n",
		"nested BEGIN": "<!-- BEGIN GENERATED: a -->\n<!-- BEGIN GENERATED: b -->\n<!-- END GENERATED: b -->\n<!-- END GENERATED: a -->\n",
		"wrong END":    "<!-- BEGIN GENERATED: a -->\n<!-- END GENERATED: b -->\n",
		"stray END":    "<!-- END GENERATED: a -->\n",
	}
	for name, in := range errCases {
		if _, err := replaceSections(in, sections); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCheckReferences(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/store/store.go", `package store

type Store struct{ db int }

func Open(path string) (*Store, error) { return nil, nil }

func (s *Store) Close() error { return nil }
`)
	write("docs/other.md", "# Other\n")
	write("README.md", "# Readme\n")
	write("docs/page.md", "# Page\n\n"+
		"Exists: `internal/store/store.go`, `./README.md`, `store.Open`, `store.Store.Close()`, `store.Store.db`, `bin/server`, `/landmarks/{id}`, `.go`, `net/http`, `github.com/yuin/goldmark`, `http.Handler`.\n\n"+
		"Missing: `internal/nope.go`, `store.Nope`, `store.go`, `internal/trace` and `cmd/go`.\n\n"+
		"Links: [ok](other.md#top), [root](../README.md), [web](https://example.com), [broken](missing.md).\n\n"+
		"<!-- BEGIN GENERATED: x -->\n`internal/generated-only.go`\n<!-- END GENERATED: x -->\n\n"+
		"```go\n`internal/in-fence.go`\n```\n")

	problems, err := checkReferences(root, []string{"README.md", "docs/page.md"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"docs/page.md:5: path `internal/nope.go` does not exist",
		"docs/page.md:5: symbol `store.Nope` not found in internal/store",
		"docs/page.md:5: symbol `store.go` not found in internal/store",
		"docs/page.md:5: path `internal/trace` does not exist",
		"docs/page.md:5: path `cmd/go` does not exist",
		"docs/page.md:7: link `missing.md` points to a missing file",
	}
	if strings.Join(problems, "\n") != strings.Join(want, "\n") {
		t.Errorf("got problems:\n%s\nwant:\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
}
