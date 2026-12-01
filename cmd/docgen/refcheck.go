package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	mdast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var (
	pathSpanRe   = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	symbolSpanRe = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[A-Za-z_][A-Za-z0-9_]*){1,2}(\(\))?$`)
	// modulePathRe matches a first path element that looks like a domain,
	// as in third-party Go import paths (github.com/..., modernc.org/...).
	modulePathRe = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)

	knownExts = map[string]bool{
		".go": true, ".mod": true, ".sum": true, ".html": true, ".md": true, ".toml": true,
		".js": true, ".ts": true, ".json": true, ".css": true, ".svg": true, ".jpg": true,
		".png": true, ".db": true, ".yml": true, ".yaml": true,
	}
	knownFiles = map[string]bool{
		"Makefile": true, "Dockerfile": true, "LICENSE": true,
		".dockerignore": true, ".gitignore": true, ".air.toml": true,
	}
	// buildOutputs are paths created by the build that need not exist in a checkout.
	buildOutputs = map[string]bool{"bin/": true, "bin/server": true, "tmp/": true, "tmp/main": true}
)

// symbolIndex holds the declarations of the packages under internal/:
// "pkg.Name" for package-level declarations and "pkg.Type.Member" for
// methods, struct fields and interface methods.
type symbolIndex struct {
	packages map[string]bool
	symbols  map[string]bool
}

// buildSymbolIndex parses every non-test .go file under root/internal.
func buildSymbolIndex(root string) (*symbolIndex, error) {
	idx := &symbolIndex{packages: map[string]bool{}, symbols: map[string]bool{}}
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		idx.addFile(f)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return idx, nil
}

func (idx *symbolIndex) addFile(f *ast.File) {
	pkg := f.Name.Name
	idx.packages[pkg] = true
	add := func(parts ...string) { idx.symbols[pkg+"."+strings.Join(parts, ".")] = true }
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil || len(d.Recv.List) == 0 {
				add(d.Name.Name)
				continue
			}
			if recv := receiverName(d.Recv.List[0].Type); recv != "" {
				add(recv, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ValueSpec:
					for _, n := range s.Names {
						add(n.Name)
					}
				case *ast.TypeSpec:
					add(s.Name.Name)
					switch t := s.Type.(type) {
					case *ast.StructType:
						for _, field := range t.Fields.List {
							if len(field.Names) == 0 {
								if n := receiverName(field.Type); n != "" {
									add(s.Name.Name, n)
								}
							}
							for _, n := range field.Names {
								add(s.Name.Name, n.Name)
							}
						}
					case *ast.InterfaceType:
						for _, m := range t.Methods.List {
							for _, n := range m.Names {
								add(s.Name.Name, n.Name)
							}
						}
					}
				}
			}
		}
	}
}

// receiverName returns the type name of a receiver or embedded field
// expression (T, *T, pkg.T, T[P]).
func receiverName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	}
	return ""
}

// checkReferences checks the hand-written parts (generated blocks are
// skipped) of the given Markdown files, relative to root: code spans that
// look like repo paths must exist, code spans like pkg.Name or
// pkg.Type.Member whose pkg is a package under internal/ must resolve, and
// relative links must point to existing files. It returns one message per
// problem.
func checkReferences(root string, files []string) ([]string, error) {
	idx, err := buildSymbolIndex(root)
	if err != nil {
		return nil, err
	}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	var problems []string
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		src := []byte(stripGenerated(string(raw)))
		doc := md.Parser().Parse(text.NewReader(src))
		report := func(offset int, format string, args ...any) {
			line := bytes.Count(src[:offset], []byte("\n")) + 1
			problems = append(problems, fmt.Sprintf("%s:%d: %s", file, line, fmt.Sprintf(format, args...)))
		}
		err = mdast.Walk(doc, func(n mdast.Node, entering bool) (mdast.WalkStatus, error) {
			if !entering {
				return mdast.WalkContinue, nil
			}
			switch n := n.(type) {
			case *mdast.CodeSpan:
				span, offset := codeSpanText(n, src)
				if msg := checkSpan(root, idx, span); msg != "" {
					report(offset, "%s", msg)
				}
				return mdast.WalkSkipChildren, nil
			case *mdast.Link:
				if msg := checkLink(root, file, string(n.Destination)); msg != "" {
					report(nodeOffset(n, src), "%s", msg)
				}
			case *mdast.Image:
				if msg := checkLink(root, file, string(n.Destination)); msg != "" {
					report(nodeOffset(n, src), "%s", msg)
				}
			}
			return mdast.WalkContinue, nil
		})
		if err != nil {
			return nil, err
		}
	}
	return problems, nil
}

// codeSpanText returns the text of a code span and its byte offset in src.
func codeSpanText(n *mdast.CodeSpan, src []byte) (string, int) {
	var b strings.Builder
	offset := -1
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*mdast.Text); ok {
			if offset < 0 {
				offset = t.Segment.Start
			}
			b.Write(t.Segment.Value(src))
		}
	}
	if offset < 0 {
		offset = 0
	}
	return strings.TrimSpace(b.String()), offset
}

// nodeOffset returns the byte offset of the first text segment below n.
func nodeOffset(n mdast.Node, src []byte) int {
	offset := 0
	_ = mdast.Walk(n, func(c mdast.Node, entering bool) (mdast.WalkStatus, error) {
		if t, ok := c.(*mdast.Text); ok && entering {
			offset = t.Segment.Start
			return mdast.WalkStop, nil
		}
		return mdast.WalkContinue, nil
	})
	return offset
}

// isPathSpan reports whether a code span should be checked as a repo path.
func isPathSpan(span string) bool {
	if !pathSpanRe.MatchString(span) || strings.Contains(span, "...") {
		return false
	}
	if knownFiles[span] || strings.Contains(span, "/") {
		return true
	}
	// A bare extension such as `.go` names a file type, not a file.
	return path.Ext(span) != span && knownExts[path.Ext(span)]
}

// checkSpan returns a problem message for a code span, or "".
func checkSpan(root string, idx *symbolIndex, span string) string {
	// A span like `store.Store.db` or `handler.go` whose first element is an
	// internal package is checked as a symbol, even if it ends in a file
	// extension.
	if symbolSpanRe.MatchString(span) {
		sym := strings.TrimSuffix(span, "()")
		pkg, _, _ := strings.Cut(sym, ".")
		if idx.packages[pkg] {
			if !idx.symbols[sym] {
				return fmt.Sprintf("symbol `%s` not found in internal/%s", span, pkg)
			}
			return ""
		}
	}
	if isPathSpan(span) {
		if strings.HasPrefix(span, "/") {
			return "" // URL path
		}
		p := strings.TrimPrefix(span, "./")
		if buildOutputs[p] {
			return ""
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			return ""
		}
		first, _, ok := strings.Cut(p, "/")
		if ok && modulePathRe.MatchString(first) {
			return "" // third-party Go import path
		}
		// GOROOT has internal/ and cmd/ trees too, so a stale project path
		// such as internal/trace must not fall through to the stdlib check.
		if first != "internal" && first != "cmd" && isStdlibPackage(p) {
			return ""
		}
		return fmt.Sprintf("path `%s` does not exist", span)
	}
	return ""
}

// isStdlibPackage reports whether p is a standard library import path such
// as net/http or html/template.
func isStdlibPackage(p string) bool {
	goroot := build.Default.GOROOT
	if goroot == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(goroot, "src", filepath.FromSlash(p)))
	return err == nil && info.IsDir()
}

// checkLink returns a problem message for a relative link that does not
// resolve to an existing file, or "".
func checkLink(root, file, dest string) string {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return ""
	}
	if u, err := url.Parse(dest); err != nil || u.Scheme != "" {
		return ""
	}
	p, _, _ := strings.Cut(dest, "#")
	p, _, _ = strings.Cut(p, "?")
	if p == "" {
		return ""
	}
	target := path.Clean(path.Join(path.Dir(file), p))
	if target == ".." || strings.HasPrefix(target, "../") {
		return fmt.Sprintf("link `%s` points outside the repository", dest)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil {
		return fmt.Sprintf("link `%s` points to a missing file", dest)
	}
	return ""
}
