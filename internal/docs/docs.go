// Package docs loads the Markdown documentation in docs/ and renders it to
// HTML for the in-app /docs pages.
package docs

import (
	"bytes"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// RepoURL is the GitHub repository that relative links to non-doc files point to.
const RepoURL = "https://github.com/gimmebytes/heidelguide"

// Order lists the files in docs/ in navigation order. Every *.md file in
// docs/ must be listed here, and every listed file must exist.
var Order = []string{
	"README.md",
	"architecture.md",
	"data-model.md",
	"frontend.md",
	"ratings.md",
	"i18n.md",
	"development.md",
	"deployment.md",
}

// Page is one rendered documentation page.
type Page struct {
	Slug      string // "" for README.md, else the file name without ".md"
	Title     string // plain text of the first H1
	File      string // file name in docs/
	URL       string // in-app URL: /docs or /docs/<slug>
	SourceURL string // the Markdown file on GitHub
	HTML      template.HTML
}

// Site holds all documentation pages in Order.
type Site struct {
	pages []Page
}

// Pages returns all pages in navigation order.
func (s *Site) Pages() []Page {
	return s.pages
}

// Page returns the page with the given slug.
func (s *Site) Page(slug string) (*Page, bool) {
	for i := range s.pages {
		if s.pages[i].Slug == slug {
			return &s.pages[i], true
		}
	}
	return nil, false
}

// Load reads and renders every file in Order from dir. It fails if a listed
// file is missing or has no H1, or if dir contains a *.md file not in Order.
func Load(dir string) (*Site, error) {
	listed := make(map[string]bool, len(Order))
	site := &Site{}
	for _, file := range Order {
		listed[file] = true
		src, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil, fmt.Errorf("docs: %w", err)
		}
		html, title, err := Render(src)
		if err != nil {
			return nil, fmt.Errorf("docs: render %s: %w", file, err)
		}
		if title == "" {
			return nil, fmt.Errorf("docs: %s has no H1 title", file)
		}
		slug := slugFor(file)
		site.pages = append(site.pages, Page{
			Slug:      slug,
			Title:     title,
			File:      file,
			URL:       pageURL(slug),
			SourceURL: RepoURL + "/blob/main/docs/" + file,
			HTML:      html,
		})
	}

	matches, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, fmt.Errorf("docs: %w", err)
	}
	for _, m := range matches {
		if name := filepath.Base(m); !listed[name] {
			return nil, fmt.Errorf("docs: %s is not listed in docs.Order", name)
		}
	}
	return site, nil
}

// Render converts Markdown to HTML (GFM, heading IDs, raw HTML omitted) and
// returns it together with the plain text of the first H1. Relative links
// are rewritten: docs/*.md files to their /docs URL, other repository files
// to their GitHub URL.
func Render(src []byte) (template.HTML, string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(linkRewriter{}, 100)),
		),
	)
	doc := md.Parser().Parse(text.NewReader(src))

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return "", "", err
	}
	return template.HTML(buf.String()), firstH1(doc, src), nil
}

// linkRewriter is a goldmark AST transformer that applies rewriteLink to
// every link destination.
type linkRewriter struct{}

func (linkRewriter) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if link, ok := n.(*ast.Link); ok && entering {
			link.Destination = []byte(rewriteLink(string(link.Destination)))
		}
		return ast.WalkContinue, nil
	})
}

// rewriteLink maps a link destination written relative to docs/ to its
// in-app or GitHub URL. Absolute URLs, fragments and paths starting with "/"
// are returned unchanged, as are paths that leave the repository.
func rewriteLink(dest string) string {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return dest
	}
	if u, err := url.Parse(dest); err != nil || u.Scheme != "" {
		return dest
	}
	frag := ""
	if i := strings.Index(dest, "#"); i >= 0 {
		dest, frag = dest[:i], dest[i:]
	}
	p := path.Clean(path.Join("docs", dest))
	if path.Dir(p) == "docs" && strings.HasSuffix(p, ".md") {
		return pageURL(slugFor(path.Base(p))) + frag
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return dest + frag
	}
	return RepoURL + "/blob/main/" + p + frag
}

func slugFor(file string) string {
	if file == "README.md" {
		return ""
	}
	return strings.TrimSuffix(file, ".md")
}

func pageURL(slug string) string {
	if slug == "" {
		return "/docs"
	}
	return "/docs/" + slug
}

// firstH1 returns the plain text of the first level-1 heading, or "".
func firstH1(doc ast.Node, src []byte) string {
	var title string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering && h.Level == 1 {
			title = plainText(h, src)
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return title
}

func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
