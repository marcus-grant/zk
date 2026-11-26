// Tests for the frontmatter position investigation (zk-org/zk#656, #699).
//
// These aren't a planned set of specs.
// They demonstrate what ParseNoteContent does with frontmatter today,
// so the investigation shows position tracking doesn't change it.
package markdown

import (
	"strings"
	"testing"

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
