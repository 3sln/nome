# Line breaking

UAX #14. What it produces is **break opportunities**, not lines: choosing
which opportunities to take is line layout's job, because only line layout
knows the available width. The annex says so itself, and the split matters —
a paragraph is segmented once and measured many times.

`bb linebreak` exits non-zero on any failure. **1,133,464 assertions**: the
table against the UCD files it came from for every one of the 1,114,112 code
points, all 19,346 cases of Unicode's own `LineBreakTest.txt`, and four of
nome's own in `extra.txt`.

Unicode 18.0.0, fetched 2026-09-18:

| file | sha256 |
| --- | --- |
| `DerivedLineBreak.txt` | `e015a6d4bde8dd0f8b72bf15ac9a4f588146ce6bc0bf8980e9dae8302cdbdc28` |
| `LineBreak.txt` | `ae8cf1970c73f3f1a12d77852df96c4b2b1723ca8b388e36bb5739250c6849de` |
| `LineBreakTest.txt` | `fd9ff9eca411080085b41471bba79ae19d9db2e16924f9770b8509f1affd3f95` |
| `DerivedGeneralCategory.txt` | `d6b151d2d40ee9b1876d26f417980f45ffae47b6055ccf7203cb31f07a030f94` |
| `emoji-data.txt` | `80d00f8e616a0ef27fd6b8de3b758c06383b5d917e2977709578e68baf733bf1` |
| `EastAsianWidth.txt` | `a0cf29eacd00cfcaec4381c6b7c281685f18dbb4e7ff82b4076ccb342ca839aa` |
| `PropertyValueAliases.txt` | `06c4c8eaf7b0bf34abe73b113da1215bd784ac254d4c223600b90267caa4bbbd` |

## The defaults are in a different file, and the prose summary is wrong

`LineBreak.txt` states its per-block defaults in English:

    #  - All unassigned code points in the following Plane 1 ranges, whether
    #      inside or outside of allocated blocks, also default to "ID":
    #         Plane 1 range:                      U+1F000..U+1FAFF

`DerivedLineBreak.txt` states the same defaults in `# @missing:` lines, and
they are **not the same ranges**:

    # @missing: 1F000..1F7FF; Ideographic
    # @missing: 1F900..1FAFF; Ideographic

Supplemental Arrows-C, U+1F800..U+1F8FF, is inside the prose range and outside
the machine-readable one. `LineBreakTest.txt` sides with the machine-readable
one: it calls U+1F8FF `XX_ExtPictUnassigned` and breaks it like a letter.

This was found by believing the prose, which fails **71 of Unicode's own
cases** — all of them about that one code point. The generator now reads
`DerivedLineBreak.txt`, and keeps `LineBreak.txt` as a cross-check: the two
must agree on every one of the 358,578 code points `LineBreak.txt` lists
outright, or the generator refuses to run. They disagree only about the
defaults, which is the point.

It is the third time this family of bug has shown up — `@missing` lines in
`DerivedBidiClass.txt` (D283), a table no corpus covers (D286), and now a
default stated twice in two places that do not match. **The machine-readable
statement wins, and the prose gets a cross-check.**

## The rule order is the algorithm

UAX #14's rules are applied in order, first match winning, and they come in
two halves that see different text:

* **LB1 to LB8a** read the raw classes.
* **LB9** then says a combining mark takes the class of its base and is
  thereafter invisible; **LB10** says a mark with no base is a letter.
* **LB11 to LB31** see that collapsed stream.

Reading the rules as an unordered set gives the wrong answer for every text
with a mark in it. LB9's exclusion list is the subtle part — `X (CM | ZWJ)* →
X` where X is anything **except** BK, CR, LF, NL, SP and ZW — so a mark after a
space has no base and LB10 turns it into AL, which is why `SP CM` breaks where
`A CM` does not.

## A backward scan starts at the unit, not at the character

The bug that cost the most here. Half the rules look backwards — `OP SP* ×`,
`NU (SY | IS)* × PO`, LB20a's `( sot | BK | … ) ( HY | HH ) × ( AL | HL )` —
and if the character to the left of the boundary is a combining mark, the scan
must start at the mark's **base**, not at the mark. Starting at the mark finds
the base as its own predecessor, so `SOFT HYPHEN, COMBINING DIAERESIS, letter`
saw a hyphen before the hyphen instead of the start of the text, and LB20a
never fired.

`lb-unit` answers the index that owns a position, and every backward scan
starts there.

## Thirty mutations, and the one rule Unicode's file cannot reach

Each mutation is a single edit to `kin/linebreak.kin` or `kin/lbtable.kin`,
run against the whole gate; the sources are restored and compared byte for
byte afterwards. Twenty-nine were caught. The survivor was

    LB25:  PO x OP IS NU
           PR x OP IS NU

— the only rule in the annex that looks **two characters past** the boundary.
`LineBreakTest.txt` is generated from pairs, and from triples with a combining
mark inserted, so a four-character pattern has no case in it at all: deleting
the lookahead passes all 19,346 of Unicode's own cases.

That is a gap rather than an equivalent mutant, so `extra.txt` closes it.
`$(.5` is what the rule is for — a bracketed number whose decimal mark has no
leading zero — and without the lookahead the line breaks after the dollar sign.

The lesson is the same one the script itemizer learned from Chromium's suite
(D290) and it generalises: **a corpus generated from n-grams tests rules of
length n**. Both corpora are Unicode's own and both have the shape of their
generator rather than the shape of the rules.

## What is not here yet

**CSS tailoring.** `line-break: loose | normal | strict`, `word-break`,
`overflow-wrap` and `hyphens` all tailor these rules, and the seam for them is
that the table holds the **unresolved** class: LB1's fold of AI, SG, XX, SA and
CJ happens at runtime, so `line-break: loose` can resolve CJ to ID rather than
NS when it arrives. Nothing tailors yet.

**Hyphenation.** Liang patterns, P3.12. A hyphenation opportunity is a break
opportunity the Unicode algorithm does not know about.

**Knuth–Plass.** Choosing among the opportunities. Recorded in the roadmap's
parking lot as an opt-in mode, because it disagrees with Chromium.
