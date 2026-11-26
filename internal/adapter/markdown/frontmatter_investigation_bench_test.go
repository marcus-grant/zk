// Benchmark for the frontmatter position investigation (zk-org/zk#656, #699).
//
// It measures what the second yaml.v3 parse adds to ParseNoteContent.
// The notes are synthetic, so the numbers are a rough guide only.
package markdown

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zk-org/zk/internal/util"
)

// investigationBenchNote builds a note with tagCount tags under `tags:`,
// keyCount other frontmatter keys,
// and a body of a heading, a link, a hashtag and 50 paragraphs.
// With a tagCount of 0 there is no tag key at all.
func investigationBenchNote(tagCount, keyCount int) string {
	var sb strings.Builder

	sb.WriteString("---\ntitle: Benchmark note\n")
	for i := 0; i < keyCount; i++ {
		fmt.Fprintf(&sb, "key%d: value number %d with some text\n", i, i)
	}
	if tagCount > 0 {
		sb.WriteString("tags:\n")
		for i := 0; i < tagCount; i++ {
			fmt.Fprintf(&sb, "  - tag-%d\n", i)
		}
	}
	sb.WriteString("---\n\n")

	sb.WriteString("# Heading\n\nA [link](http://example.com) and #hashtag.\n")
	for i := 0; i < 50; i++ {
		sb.WriteString("\nA paragraph of body text to give the Markdown parser some work.\n")
	}
	return sb.String()
}

// BenchmarkInvestigationTagPositions runs each note size two ways:
// "existing" is ParseNoteContent alone,
// and "with_positions" adds the second yaml.v3 parse after it.
// The difference between the two is the cost of the proof of concept.
func BenchmarkInvestigationTagPositions(b *testing.B) {
	type benchCase struct {
		name     string
		tagCount int
		keyCount int
	}
	cases := []benchCase{
		{"small_3_tags_2_keys", 3, 2},
		{"medium_20_tags_20_keys", 20, 20},
		{"large_200_tags_200_keys", 200, 200},
		{"no_tag_key_200_keys", 0, 200},
	}

	parser := NewParser(ParserOpts{HashtagEnabled: true}, &util.NullLogger)

	for _, bc := range cases {
		source := investigationBenchNote(bc.tagCount, bc.keyCount)

		// Converted once here, so the copy is not counted in the benchmark.
		sourceBytes := []byte(source)

		b.Run(bc.name+"/existing", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := parser.ParseNoteContent(source); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(bc.name+"/with_positions", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				content, err := parser.ParseNoteContent(source)
				if err != nil {
					b.Fatal(err)
				}
				_, err = frontmatterTagOccurrences(sourceBytes, content.Metadata)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
