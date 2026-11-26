# Frontmatter tag positions: investigation

Investigation notes about `zk-org/zk#656`, following discussion `#699`.
The code on this branch is a proof of concept,
to show the method works and what it costs.
It changes no existing behaviour.
If the approach is accepted, a properly integrated PR would follow,
not this proof of concept fork.

## Question

I'd like tag positions in `zk` for editor features, mainly in `neovim`.
The issue `#656` asks for them and PR `#701` shows the idea works.
This is a smaller first step to discuss the feature's development.

Can `zk` expose source positions for frontmatter tags,
without changing how metadata is decoded?

## Approach

Positions are lost because `goldmark-meta` decodes with `yaml.v2`,
which has no position API, and it keeps no source ranges.

Parse the frontmatter a second time with `yaml.v3`,
but limit that second pass to read lines and columns.
The two are matched by key and index, never by searching strings.
Decoding stays as it is, which leaves one small piece to discuss.
Hopefully that one piece makes it easier to
develop the rest of the feature in the original issue.

## Alternatives

Alternatives to the second pass, none built here:

- Extend `yaml.v2` parse in `goldmark-meta`.
  - Has no position API, so would have to change upstream.
- Replace decoding with `yaml.v3`, as `#701` did.
  - That changes how every value is decoded, so a big change.
- Wrap `goldmark-meta` block parser inside `zk`.
  - One parse, but `zk` owns the code.

## What the existing parser showed

Reading the parser for where positions could come from,
a few things shape the approach.
Tests pin each one, and nothing is changed.

- Tag names have to keep coming from `yaml.v2`.
  It reads `y`, `n`, `yes` and `no` as booleans,
  so `tags: [y, n]` gives `true` and `false`.
  `yaml.v3` reads them as strings.
- Two pieces of code decide where the frontmatter is,
  `goldmark-meta` and a regex in `parseFrontmatter`.
  They disagree on some notes, so positions depend on which range is used.
- Frontmatter link offsets are relative to the value, not the note.
  Tag positions here are offsets into the whole note.
- `Tags:` and `tags:` in one note give different results between parses,
  so it is unclear which key positions should come from.

A pitfall for later, from `#701`:
duplicate colon tags (`:a:a:`) resolve to the same position.

## The branch

Five small commits on top of `main`:

- Tests pinning how frontmatter parses today.
- Tests documenting the quirks above.
- The proof of concept, `frontmatterTagOccurrences` in `frontmatter_position.go`.
  - Not exported, and not called from `ParseNoteContent`.
- A benchmark.
- A fix for a per-tag line walk the benchmark exposed.

Known limits of the proof of concept:
only list values are located, string values are skipped,
columns are treated as bytes, lines break on `\n` only,
quoted items are assumed to have no escapes,
and anchors, aliases and block scalars are not handled.

To try it:

```bash
# The commits
git log --oneline main..HEAD

# The tests
go test -tags fts5 ./internal/adapter/markdown \
    -run Investigation -v

# The benchmark
go test -tags fts5 ./internal/adapter/markdown \
    -run XXX \
    -bench Investigation \
    -benchtime 1s -count 5
```

## Cost

The second parse adds roughly:

| Frontmatter | Extra time |
|---|---|
| 3 tags, 2 keys | +12% |
| 20 tags, 20 keys | +24% |
| 200 tags, 200 keys | +24% |
| No tag key, 200 keys | about 0% |

Allocations rise by 16% to 31%.
With no tag key the second parse is skipped, so there is no cost.
It is a third parse of the frontmatter,
as `goldmark-meta` already parses it twice with `yaml.v2`.

The notes are synthetic, on one machine, with about 1 to 2 points of noise.
A first version walked the lines for every tag and cost +60% on the large note.
Computing the line starts once fixed that.

## Questions for the maintainer

- Should a tag's span include the quotes and `#`, or only its content?
- Start only, or start and end?
- Aliases and anchors: report the alias site, the anchor site, or both?
- Space-separated string tags (`tags: a b`):
  locate each tag, or give one position per scalar?
- Which decides the frontmatter range:
  the regex, `goldmark-meta`, or one shared detector?
- Should `Tags:` and `tags:` in one note resolve the same way every time?
- If `yaml.v2` and `yaml.v3` disagree, fail the note, or log and drop positions?
