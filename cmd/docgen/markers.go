package main

import (
	"fmt"
	"strings"
)

const (
	beginPrefix = "<!-- BEGIN GENERATED: "
	endPrefix   = "<!-- END GENERATED: "
)

// beginLine returns the canonical BEGIN marker line for a section.
func beginLine(name string) string {
	return beginPrefix + name + " (cmd/docgen; do not edit, run make docs) -->"
}

// endLine returns the END marker line for a section.
func endLine(name string) string {
	return endPrefix + name + " -->"
}

// block is one generated section in a document, given as 0-based line indexes
// of its BEGIN and END marker lines.
type block struct {
	name       string
	begin, end int
}

// parseBlocks finds all generated blocks in lines. A BEGIN line starts with
// "<!-- BEGIN GENERATED: <name>"; the matching END line must be exactly
// "<!-- END GENERATED: <name> -->".
func parseBlocks(lines []string) ([]block, error) {
	var blocks []block
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, endPrefix) {
			return nil, fmt.Errorf("line %d: END marker without BEGIN", i+1)
		}
		if !strings.HasPrefix(line, beginPrefix) {
			continue
		}
		name := strings.TrimPrefix(line, beginPrefix)
		if j := strings.IndexAny(name, " \t"); j >= 0 {
			name = name[:j]
		}
		name = strings.TrimSuffix(name, "-->")
		if name == "" {
			return nil, fmt.Errorf("line %d: BEGIN marker without section name", i+1)
		}
		b := block{name: name, begin: i, end: -1}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], beginPrefix) {
				return nil, fmt.Errorf("line %d: nested BEGIN marker inside section %q", j+1, name)
			}
			if strings.HasPrefix(lines[j], endPrefix) {
				if lines[j] != endLine(name) {
					return nil, fmt.Errorf("line %d: expected %q to close section %q", j+1, endLine(name), name)
				}
				b.end = j
				break
			}
		}
		if b.end < 0 {
			return nil, fmt.Errorf("line %d: section %q has no END marker", i+1, name)
		}
		blocks = append(blocks, b)
		i = b.end
	}
	return blocks, nil
}

// sectionNames returns the names of the generated sections in content, in order.
func sectionNames(content string) ([]string, error) {
	blocks, err := parseBlocks(strings.Split(content, "\n"))
	if err != nil {
		return nil, err
	}
	names := make([]string, len(blocks))
	for i, b := range blocks {
		names[i] = b.name
	}
	return names, nil
}

// replaceSections rewrites every generated block in content with the
// canonical BEGIN line, a blank line, the section content, a blank line and
// the END line. It fails on unknown section names and malformed markers.
func replaceSections(content string, sections map[string]string) (string, error) {
	lines := strings.Split(content, "\n")
	blocks, err := parseBlocks(lines)
	if err != nil {
		return "", err
	}
	var out []string
	prev := 0
	for _, b := range blocks {
		body, ok := sections[b.name]
		if !ok {
			return "", fmt.Errorf("line %d: unknown generated section %q", b.begin+1, b.name)
		}
		out = append(out, lines[prev:b.begin]...)
		out = append(out, beginLine(b.name), "")
		out = append(out, strings.Split(strings.Trim(body, "\n"), "\n")...)
		out = append(out, "", endLine(b.name))
		prev = b.end + 1
	}
	out = append(out, lines[prev:]...)
	return strings.Join(out, "\n"), nil
}

// stripGenerated blanks out every generated block (markers included), keeping
// the line count so positions in the remaining text still match the file.
// Malformed markers are left as they are; replaceSections reports them.
func stripGenerated(content string) string {
	lines := strings.Split(content, "\n")
	blocks, err := parseBlocks(lines)
	if err != nil {
		return content
	}
	for _, b := range blocks {
		for i := b.begin; i <= b.end; i++ {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}
