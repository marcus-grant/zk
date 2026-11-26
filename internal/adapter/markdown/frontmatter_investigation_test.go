// Tests for the frontmatter position investigation (zk-org/zk#656, #699).
//
// These aren't a planned set of specs.
// They demonstrate what ParseNoteContent does with frontmatter today,
// so the investigation shows position tracking doesn't change it.
package markdown

import (
	"strings"
	"testing"

	strutil "github.com/zk-org/zk/internal/util/strings"
	"github.com/zk-org/zk/internal/util/test/assert"
)

func TestInvestigationFrontmatterMetadataTypes(t *testing.T) {
	content := parse(t, `---
title: Linux audio
draft: false
priority: 42
tags:
  - pipewire
  - "linux"
  - pipewire
---

Body
`)

	// Values keep the Go type yaml.v2 decoded them to.
	assert.Equal(t, content.Metadata["title"], any("Linux audio"))
	assert.Equal(t, content.Metadata["draft"], any(false))
	assert.Equal(t, content.Metadata["priority"], any(42))
	assert.Equal(t, content.Metadata["tags"], any([]any{"pipewire", "linux", "pipewire"}))
	assert.Equal(t, len(content.Metadata), 4)

	// Duplicate tags are removed from the final list.
	assert.Equal(t, content.Tags, []string{"pipewire", "linux"})
	assert.True(t, content.HasFrontmatter)
}

func TestInvestigationFrontmatterTagKeys(t *testing.T) {
	test := func(frontmatter string, expected []string) {
		content := parse(t, "---\n"+frontmatter+"\n---\n")
		assert.Equal(t, content.Tags, expected)
	}

	// Each key alias is read.
	test("tag: [a]", []string{"a"})
	test("tags: [a]", []string{"a"})
	test("keyword: [a]", []string{"a"})
	test("keywords: [a]", []string{"a"})

	// Keys are read in a fixed order, not in document order.
	test("keywords: [k2]\nkeyword: [k1]\ntags: [t2]\ntag: [t1]",
		[]string{"t1", "t2", "k1", "k2"})

	// Top-level key case is ignored.
	test("TAGS: [a]", []string{"a"})

	// Empty and blank list items are dropped.
	test(`tags: [a, "", "  ", b]`, []string{"a", "b"})
	test(`tags: "   "`, []string{})

	// Only one leading '#' is trimmed.
	test(`tags: ["#a", "##b"]`, []string{"a", "#b"})

	// Non-string scalars go through fmt.Sprint.
	test("tags: [1, 2.5, true]", []string{"1", "2.5", "true"})

	// A null item becomes the literal string "<nil>".
	test("tags: [a, ~]", []string{"a", "<nil>"})

	// yaml.v2 follows YAML 1.1,
	// so y, n, yes, no, on and off are booleans and become "true" or "false".
	test("tags: [y, n]", []string{"true", "false"})
	test("tags: [yes, no, on, off]", []string{"true", "false"})

	// YAML aliases are resolved by the decoder.
	test("tags: [&x one, *x, two]", []string{"one", "two"})
	test("base: &t [x, z]\ntags: *t", []string{"x", "z"})

	// A mapping under a tag key yields no tags.
	test("tags:\n  a: b", []string{})
}

func TestInvestigationFrontmatterNestedKeyCasing(t *testing.T) {
	content := parse(t, `---
Title: T
Nested:
  InnerKey: V
  Deeper:
    UPPER: 1
---
`)

	// Only top-level keys are lowercased.
	assert.Equal(t, content.Metadata["title"], any("T"))
	assert.Equal(t, content.Metadata["nested"], any(map[string]any{
		"InnerKey": "V",
		"Deeper":   map[string]any{"UPPER": 1},
	}))
}

// The tests below pin behaviour found while reading the existing parser.
// They may turn out to be relevant to the position work, or not.
// None of it is changed here.

// Two pieces of code decide where the frontmatter is.
// goldmark-meta reads the values, from the first line only,
// and a regex in parseFrontmatter sets HasFrontmatter and the range.
// They disagree on the inputs below.
func TestInvestigationKnownBugFrontmatterRange(t *testing.T) {
	// Two horizontal rules and no frontmatter, yet HasFrontmatter is true.
	content := parse(t, "intro\n\n---\n\nmiddle\n\n---\n\nend")
	assert.True(t, content.HasFrontmatter)

	// With a leading blank line the regex finds a block,
	// goldmark-meta reads nothing from it,
	// and HasFrontmatter is true while Metadata and Tags are empty.
	content = parse(t, "\n---\ntags: [a]\n---\nbody")
	assert.True(t, content.HasFrontmatter)
	assert.Equal(t, content.Metadata, map[string]any{})
	assert.Equal(t, content.Tags, []string{})
}

// Frontmatter links are parsed from each value on its own,
// so their offsets are relative to that value and not to the note.
func TestInvestigationKnownBugFrontmatterLinkOffsets(t *testing.T) {
	source := "---\ntitle: T\nkey: \"[[wiki]]\"\n---\n"
	content := parse(t, source)
	assert.Equal(t, len(content.Links), 1)

	// The link sits at bytes 19 to 27 of the note.
	// The offsets index the value "[[wiki]]" instead.
	assert.Equal(t, source[19:27], "[[wiki]]")
	assert.Equal(t, content.Links[0].SnippetStart, 0)
	assert.Equal(t, content.Links[0].SnippetEnd, 8)
}

// Tags and tags in one note are lowercased into the same key,
// and which value wins changes between parses.
func TestInvestigationKnownBugFrontmatterKeyCollision(t *testing.T) {
	results := map[string]bool{}
	for range 200 {
		content := parse(t, "---\nTags: [A]\ntags: [B]\n---\n")
		results[strings.Join(content.Tags, ",")] = true
	}

	// Both outcomes occur.
	assert.Equal(t, results, map[string]bool{"A": true, "B": true})
}

// Proof of concept: where frontmatter tags sit in the note source.
// Names come from the metadata the existing parser already decoded.
// A second yaml.v3 parse of the same bytes only supplies positions.
// The inputs are the ones the existing tests and the tests above already use.

func investigationTagOccurrences(t *testing.T, source string) []tagOccurrence {
	t.Helper()
	content := parse(t, source)
	occurrences, err := frontmatterTagOccurrences([]byte(source), content.Metadata)
	assert.Nil(t, err)
	return occurrences
}

func TestInvestigationTagPositionsSampleNote(t *testing.T) {
	source := `---
title: Linux audio
draft: false
priority: 42
tags:
  - pipewire
  - "linux"
  - pipewire
---

Body
`
	occurrences := investigationTagOccurrences(t, source)
	assert.Equal(t, len(occurrences), 3)

	// A span covers the item as written, quotes included.
	assert.Equal(t, occurrences[0].Name, "pipewire")
	assert.Equal(t, source[occurrences[0].Start:occurrences[0].End], "pipewire")
	assert.Equal(t, occurrences[1].Name, "linux")
	assert.Equal(t, source[occurrences[1].Start:occurrences[1].End], `"linux"`)
	assert.Equal(t, occurrences[1].Key, "tags")

	// Duplicate tags have distinct positions.
	assert.Equal(t, occurrences[2].Name, "pipewire")
	assert.True(t, occurrences[0].Start < occurrences[2].Start)
}

func TestInvestigationTagPositions(t *testing.T) {
	test := func(frontmatter string, names []string, spans []string) {
		t.Helper()
		source := "---\n" + frontmatter + "\n---\n\nBody\n"
		gotNames, gotSpans := []string{}, []string{}
		for _, o := range investigationTagOccurrences(t, source) {
			gotNames = append(gotNames, o.Name)
			gotSpans = append(gotSpans, source[o.Start:o.End])
		}
		assert.Equal(t, gotNames, names)
		assert.Equal(t, gotSpans, spans)
	}

	// Block and flow lists, as in TestParseTagsFromFrontmatter.
	test("Tags:\n    - \"#tag1\"\n    - tag 2",
		[]string{"tag1", "tag 2"}, []string{`"#tag1"`, "tag 2"})
	test(`Keywords: [keyword1, "#keyword 2"]`,
		[]string{"keyword1", "keyword 2"}, []string{"keyword1", `"#keyword 2"`})
	test("tags: [tag1, \"   tag 2  \"]\nkeywords:\n    - keyword1  \n    - keyword 2",
		[]string{"tag1", "tag 2", "keyword1", "keyword 2"},
		[]string{"tag1", `"   tag 2  "`, "keyword1", "keyword 2"})

	// Items the existing parser drops get no position.
	test(`tags: [a, "", "  ", b]`, []string{"a", "b"}, []string{"a", "b"})

	// Only one leading '#' is trimmed from the name.
	test(`tags: ["#a", "##b"]`, []string{"a", "#b"}, []string{`"#a"`, `"##b"`})

	// Names are what the existing parser reports, not the source text.
	test("tags: [1, 2.5, true]", []string{"1", "2.5", "true"}, []string{"1", "2.5", "true"})
	test("tags: [a, ~]", []string{"a", "<nil>"}, []string{"a", "~"})
	test("tags: [y, n]", []string{"true", "false"}, []string{"y", "n"})

	// Key aliases are read in a fixed order, and key case is ignored.
	test("keywords: [k2]\nkeyword: [k1]\ntags: [t2]\ntag: [t1]",
		[]string{"t1", "t2", "k1", "k2"}, []string{"t1", "t2", "k1", "k2"})
	test("TAGS: [a]", []string{"a"}, []string{"a"})
}

func TestInvestigationTagPositionsNoFrontmatter(t *testing.T) {
	test := func(source string) {
		t.Helper()
		assert.Equal(t, len(investigationTagOccurrences(t, source)), 0)
	}

	test("")
	test("# A title")
	test("---\n---\n# A title")

	// Only the first line can open a block, as in goldmark-meta.
	test("\n---\ntags: [a]\n---\nbody")
}

func TestInvestigationTagPositionsNotLocated(t *testing.T) {
	// Space-separated string tags are decoded by the existing parser,
	// but this proof of concept does not locate them.
	test := func(source string) {
		t.Helper()
		assert.Equal(t, len(investigationTagOccurrences(t, source)), 0)
	}

	test("---\nTags: \"tag1   #tag-2\"\n---\n")
	test("---\nKeywords: kw1 kw2 kw3\n---\n")
}

func TestInvestigationTagPositionsMatchTags(t *testing.T) {
	// The names found here are the tags the existing parser reports.
	test := func(source string) {
		t.Helper()
		names := []string{}
		for _, o := range investigationTagOccurrences(t, source) {
			names = append(names, o.Name)
		}
		content := parseWithOptions(t, source, ParserOpts{})
		assert.Equal(t, strutil.RemoveDuplicates(names), content.Tags)
	}

	test("---\nTags:\n    - \"#tag1\"\n    - tag 2\n---\n\nBody\n")
	test("---\nKeywords: [keyword1, \"#keyword 2\"]\n---\n\nBody\n")
	test("---\ntags: [tag1, \"   tag 2  \"]\nkeywords:\n    - keyword1  \n    - keyword 2\n---\n\nBody\n")
	test("---\nTags: [tag1, \"#tag1\", tag2]\n---\n")
	test("---\ntitle: Linux audio\ntags:\n  - pipewire\n  - \"linux\"\n  - pipewire\n---\n")
}
