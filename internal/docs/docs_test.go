package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteLink(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"architecture.md", "/docs/architecture"},
		{"README.md", "/docs"},
		{"README.md#x", "/docs#x"},
		{"data-model.md#schema", "/docs/data-model#schema"},
		{"../internal/store/seed.go", RepoURL + "/blob/main/internal/store/seed.go"},
		{"../Makefile#L1", RepoURL + "/blob/main/Makefile#L1"},
		{"https://htmx.org", "https://htmx.org"},
		{"#top", "#top"},
		{"/docs/frontend", "/docs/frontend"},
	}
	for _, tt := range tests {
		if got := rewriteLink(tt.in); got != tt.want {
			t.Errorf("rewriteLink(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRender_RewritesLinksInHTML(t *testing.T) {
	html, _, err := Render([]byte("See [arch](architecture.md) and [seed](../internal/store/seed.go).\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="/docs/architecture"`, `href="` + RepoURL + `/blob/main/internal/store/seed.go"`} {
		if !strings.Contains(string(html), want) {
			t.Errorf("rendered HTML missing %s:\n%s", want, html)
		}
	}
}

func TestRender_Title(t *testing.T) {
	_, title, err := Render([]byte("Intro\n\n# Data `Model` *Guide*\n\n## Sub\n\n# Second\n"))
	if err != nil {
		t.Fatal(err)
	}
	if title != "Data Model Guide" {
		t.Errorf("title = %q, want %q", title, "Data Model Guide")
	}

	_, title, err = Render([]byte("## Only H2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if title != "" {
		t.Errorf("title = %q, want empty", title)
	}
}

func TestRender_GFMTable(t *testing.T) {
	src := "<!-- BEGIN GENERATED: x -->\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	html, _, err := Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "<table>") {
		t.Errorf("expected <table> in:\n%s", html)
	}
}

func TestRender_MermaidFence(t *testing.T) {
	html, _, err := Render([]byte("```mermaid\nflowchart LR\n  A --> B\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `<code class="language-mermaid">`) {
		t.Errorf("expected mermaid code block in:\n%s", html)
	}
}

func TestLoad_RealDocs(t *testing.T) {
	site, err := Load(filepath.Join("..", "..", "docs"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	pages := site.Pages()
	if len(pages) != len(Order) {
		t.Fatalf("got %d pages, want %d", len(pages), len(Order))
	}
	if pages[0].Slug != "" || pages[0].URL != "/docs" {
		t.Errorf("first page slug %q URL %q, want \"\" and /docs", pages[0].Slug, pages[0].URL)
	}
	p, ok := site.Page("data-model")
	if !ok {
		t.Fatal("page data-model not found")
	}
	if p.Title != "Data Model" || p.SourceURL != RepoURL+"/blob/main/docs/data-model.md" {
		t.Errorf("data-model page = %+v", *p)
	}
	if _, ok := site.Page("nope"); ok {
		t.Error("unexpected page nope")
	}
}

// writeDocs creates a temp dir with one "# Title" file per name.
func writeDocs(t *testing.T, names []string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("# "+n+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoad_MissingListedFile(t *testing.T) {
	dir := writeDocs(t, Order[1:])
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "README.md") {
		t.Errorf("expected error naming README.md, got %v", err)
	}
}

func TestLoad_UnlistedFile(t *testing.T) {
	dir := writeDocs(t, append(append([]string{}, Order...), "extra.md"))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "extra.md") {
		t.Errorf("expected error naming extra.md, got %v", err)
	}
}

func TestLoad_PageWithoutTitle(t *testing.T) {
	dir := writeDocs(t, Order)
	if err := os.WriteFile(filepath.Join(dir, "ratings.md"), []byte("no heading\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "ratings.md") {
		t.Errorf("expected error naming ratings.md, got %v", err)
	}
}
