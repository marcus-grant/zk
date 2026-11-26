package markdown

import (
	"bytes"
	"fmt"
	"strings"

	yamlv3 "gopkg.in/yaml.v3"
)

// tagOccurrence is one frontmatter tag and where it sits in the note.
// Start and End are byte offsets into the note,
// and the span covers the item as written, quotes and '#' included.
type tagOccurrence struct {
	Name  string
	Start int
	End   int
	Key   string
}

// The frontmatter keys read as tags, in the order parseTags reads them.
var tagKeys = []string{"tag", "tags", "keyword", "keywords"}

// frontmatterTagOccurrences returns the frontmatter tags of a note,
// with their positions in the note source.
//
// values is the metadata the existing parser already decoded.
// Names come from there, so they match what parseTags reports.
// The frontmatter bytes are parsed a second time with yaml.v3,
// only to read line and column,
// and its nodes are matched to the decoded lists by key and index.
//
// This is a proof of concept and has known limits:
//   - Only list values are located, string values are skipped.
//   - Columns are treated as bytes, but yaml.v3 counts characters.
//   - Lines break on \n only.
//   - A quoted item is assumed to contain no escapes.
//   - Anchors, aliases and block scalars in a list are not handled.
func frontmatterTagOccurrences(source []byte, values map[string]any) ([]tagOccurrence, error) {
	if !hasTagKey(values) {
		return nil, nil
	}
	start, end, ok := frontmatterContent(source)
	if !ok {
		return nil, nil
	}

	var doc yamlv3.Node
	if err := yamlv3.Unmarshal(source[start:end], &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yamlv3.MappingNode {
		return nil, nil
	}
	root := doc.Content[0]
	lines := lineStarts(source[start:end])

	occurrences := []tagOccurrence{}
	for _, key := range tagKeys {
		list, ok := values[key].([]any)
		if !ok {
			continue
		}
		seq := lookupKey(root, key)
		if seq == nil || seq.Kind != yamlv3.SequenceNode || len(seq.Content) != len(list) {
			return nil, fmt.Errorf("frontmatter key %q does not match the decoded metadata", key)
		}

		for i, item := range list {
			// The same filtering and trimming as parseTags.
			name := strings.TrimSpace(fmt.Sprint(item))
			if name == "" {
				continue
			}

			node := seq.Content[i]
			itemStart := offset(start, lines, node.Line, node.Column)
			itemEnd := itemStart + len(node.Value)
			if node.Style&(yamlv3.DoubleQuotedStyle|yamlv3.SingleQuotedStyle) != 0 {
				itemEnd += 2
			}
			occurrences = append(occurrences, tagOccurrence{
				Name:  strings.TrimPrefix(name, "#"),
				Start: itemStart,
				End:   itemEnd,
				Key:   key,
			})
		}
	}
	return occurrences, nil
}

func hasTagKey(values map[string]any) bool {
	for _, key := range tagKeys {
		if _, ok := values[key]; ok {
			return true
		}
	}
	return false
}

// lookupKey returns the value node of a top-level key, ignoring case.
// The last duplicate wins, as it does with yaml.v2.
func lookupKey(root *yamlv3.Node, key string) *yamlv3.Node {
	var found *yamlv3.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if k := root.Content[i]; k.Kind == yamlv3.ScalarNode && strings.ToLower(k.Value) == key {
			found = root.Content[i+1]
		}
	}
	return found
}

// frontmatterContent returns the byte range between the delimiter lines,
// following the rule of goldmark-meta.
// The first line must be made of dashes,
// and the block closes at the next dash-only line, or at the end of the note.
func frontmatterContent(source []byte) (start, end int, ok bool) {
	for pos, n := 0, 0; pos < len(source); n++ {
		next := len(source)
		if i := bytes.IndexByte(source[pos:], '\n'); i >= 0 {
			next = pos + i + 1
		}
		dashes := len(bytes.Trim(bytes.TrimSpace(source[pos:next]), "-")) == 0 &&
			len(bytes.TrimSpace(source[pos:next])) > 0

		switch {
		case n == 0 && !dashes:
			return 0, 0, false
		case n == 0:
			start = next
		case dashes:
			return start, pos, true
		}
		pos = next
	}
	return start, len(source), start > 0
}

// lineStarts returns the offset of every line start in content.
func lineStarts(content []byte) []int {
	starts := []int{0}
	for i, b := range content {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// offset converts a 1-based line and column from yaml.v3 to a byte offset.
// base is where the parsed content starts in source,
// and lines holds the line starts relative to base.
// A line outside lines, from a line break other than \n, falls back to base.
func offset(base int, lines []int, line, column int) int {
	if line < 1 || line > len(lines) {
		return base
	}
	return base + lines[line-1] + column - 1
}
