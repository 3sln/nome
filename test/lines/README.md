# Line layout

Choosing among the break opportunities. P3.11a.

`bb lines` exits non-zero on any failure. UAX #14 says where a line **may**
break and knows nothing about width; this is where the width comes in, and it
is the only thing this adds — which is why it could not live in
`nome.linebreak` and lives here.

## There is no browser to ask, so the rule is stated three ways

Every gate before this one had an oracle: the UCD for the property tables,
`hb-shape` for the glyphs, Unicode's own test files for the segmentation.
Line *choice* has none — the answer is a browser's, and there is no browser
here. So the rule is written down three times and the gate checks that all
three agree:

1. **The corpus records the lines**, spelled out as text, so a reader can
   check them by eye. That is a regression test and nothing more: it says what
   nome answered on the day it was written.
2. **A second implementation in the harness** re-derives the breaks from the
   same shaped widths, written straight from the CSS rule in Go. Two readers
   written by the same hand can be wrong together — `test/fonts/README.md`
   makes the same admission about the metrics gate — but a kin bug that a Go
   transcription does not share is exactly what it catches.
3. **Six invariants**, which are the only one of the three that is a
   *specification*:
   * the lines cover the paragraph in order, with no gap and no overlap;
   * every break taken is an opportunity UAX #14 allows;
   * no line could have taken one more opportunity — that is what *greedy*
     means;
   * a line overflows only when not one opportunity fitted;
   * a mandatory break ends its line;
   * a line's width is the shaper's, which is gated against HarfBuzz.

## Greedy first fit, and the better algorithm we are not using

Take the furthest opportunity whose line still fits; if none does, take the
first one anyway and overflow. Every browser does this, and a print engine can
afford **Knuth–Plass total fit**, which sets visibly better paragraphs by
minimising the badness of the whole rather than of each line in turn.

They disagree on nearly every paragraph, so total fit cannot be the default
under a Chromium-parity goal. ALGORITHMS.md §2.2 records it as an opt-in mode,
and this module is the greedy one.

## A trailing space hangs, and a line feed is eaten

CSS Text §6.2: white space at the end of a line is not measured against the
available width — it sits in the margin. So `a b ` fits wherever `a b` does,
and a shaper that measured it would break lines a browser does not.

A line feed is left out of the measurement too, for a different reason: it is
**consumed by the break it forced** and is never drawn. One predicate answers
both, because both are about the end of a line and neither is about the middle
of one.

## Nineteen mutations, and what the survivors meant

Each is a single edit to `kin/lines.kin`, run against the whole gate. All nine
turn it red — but three did not on the first pass, and none of the three was a
bug in the module:

* **a tab is measured but a space is not** — no case had a tab in it. A case
  now does;
* **the line feed that forced a break is measured into the line** — the widths
  were being checked against `ln-width`, which is the very rule under test. A
  rule checked against itself is a tautology, so the harness now measures each
  line ITSELF and the module's answer has something to be wrong about;
* **an empty paragraph is one empty line** — the mutation moved the guard from
  `n == 0` to `n == 1`, which changes nothing for an empty paragraph and
  swallows a paragraph of ONE character. No case was one character long. Two
  now are.

Two corpus holes and one tautology. That is the usual proportion: a survivor
is more often a statement about the test than about the code (D276).

Ten more cover the alignment, and they went the same way. Three were corpus
holes — a line that overflows with a no-break space inside it to stretch at, a
tab INSIDE a line rather than at the end of one where it is trimmed and proves
nothing, and a line holding the five word separators past the Basic
Multilingual Plane. One was right: the guard said a line with a slack of `at
most zero` does not stretch, where zero divides into zero perfectly well, so
only a NEGATIVE slack ever needed turning away. That guard is now `< 0` and
the mutation has nothing left to say.

## The boundary the last gate could not express

The corpus has a paragraph with **nothing in it**, because a blank line
between two paragraphs is one and a line breaker will meet them. It panicked
on the first run — not here, but in the shaper: `sh-propagate` walks
left-to-right text from the LAST glyph, and last of nothing is −1, which is a
read before the start of the arena.

Nothing in the shaper's 1,116,734 assertions had found it, because every case
in `test/shape/runs.txt` has at least one character in it. The hole was in the
corpus rather than in the reasoning, and the next gate walked straight into it.

## A line's width becomes a position

Three of `text-align`'s four values are an offset and the fourth is not a
position at all: `justify` moves the line's insides rather than the line. So
`ln-offset` answers start, end and center, and `ln-expansion` answers the
fourth.

**The offset is measured from the column's START edge**, so the answer is
logical and the direction is not a parameter: `start` is zero in right-to-left
text as much as in left-to-right. Which physical edge that is belongs to
`nome.geom`, which takes the writing mode this module would otherwise have to
be told (D258). `text-align: left` and `right` are physical and resolve to
`start` or `end` in the cascade, where the direction is known.

**A justified line reaches the far margin exactly.** Dividing the slack among
the spaces and dropping the remainder leaves the line short by up to one unit
per space, which is visible at the edge of a page — so the remainder is given
away in whole units, to the first opportunities. That makes the answer a
function of the input rather than of an iteration order, which SPEC §7 asks
for, and the gate checks the sum rather than the division.

**A no-break space is an expansion opportunity**, and it is not a quibble:
CSS Text §8's word-separator set is the same one `word-spacing` applies to,
and the NBSP is the only way a line can both overflow its column and still
have something inside it to stretch — every other separator is a place the
line would have broken instead. The corpus has that line, because without it
the rule that a line with no room does not stretch had nothing to fail on.

## The widths are font units, not pixels

A paragraph is measured in the font's own units — 2048 to the em for
Liberation Sans Bold — because that is what the shaper answers in and this
module does no scaling. A caller with a font size converts; the arithmetic
that does it is `nome.geom`'s, in 1/64 of a CSS pixel, and it belongs to
whoever knows the font size rather than to the fit loop.

## Hyphenation in the fit loop

`nome.hyphen` answers about one **word**; the fit loop walks a paragraph. So
`ln-hyphens` finds the words and puts the answers back where the text is, and
`ln-fit-hyphens` is the fit loop with those opportunities in it.

**A separate pass, deliberately.** The fit loop may run many times over one
paragraph — every column width is a different answer — and the hyphenation
points do not change with the width.

| case | what it says |
| --- | --- |
| `hyphenation points are indices into the text` | 2 and 6: `hy-phenation`, `hyphen-ation` |
| `and a word later in the text is offset by where it starts` | |
| `digits are not a word` | |
| `a hyphen inside a compound ends the word` | `co-operate` is `co` and `operate` |
| `the left limit is the caller's` | `hyphenate-limit-chars` |
| `a column that fits the word does not hyphenate it` | |
| `a narrow column breaks at a hyphenation point` | |
| `and a hyphen too wide for the line is not taken` | |
| `a hyphenated line measures with the hyphen in it` | |

**A hyphen costs its own width on the line that ends there**, which is why it
cannot be decided before the width is known: a break that fits without the
hyphen may not fit with it, and taking it anyway is how a hyphenated line
overflows by exactly one glyph. The row that says the cost is *paid* rather
than declared makes the hyphen one unit wider than the slack and watches the
break move earlier — and then the same rule applies to what is left, which is
why that answer is three lines where the zero-width hyphen gives two.

**A letter is ASCII here**, which is a narrowing and not the rule: the only
dictionary this engine carries is `hyph_en_US.dic`, so a run of anything else
has no patterns to find. A second dictionary is where that stops being true.

Six mutations, all red: the hyphen's width not added, the recorded width
leaving it out, points not consulted, a point not offset by its word's start,
a non-letter starting a word, and the left limit ignored. Three of those were
green until the rows that reach them were added — the recorded width was
asserted by nothing, and `digits are not a word` could not tell a non-letter
apart because the dictionary finds nothing in digits either way.

## `hyphens`

CSS Text 3's property. All three values are about which break opportunities
**inside a word** count, and only one of them takes something away.

| case | what it says |
| --- | --- |
| `` `auto` breaks a word the patterns know `` | |
| `and `manual` leaves it whole and overflowing` | |
| `` `manual` breaks at a soft hyphen the author wrote `` | |
| `` `none` does not break there at all `` | |
| `and `none` finds no patterns either` | |
| `` `none` suppresses a written hyphen as well `` | |
| `but a space still breaks under `none`` | |

**`manual` is already what the line breaker does**, which is why it is the
initial value and why the property's only work is at the two ends. UAX #14
classes SOFT HYPHEN and HYPHEN as BA, so `lb-break-between` answers 1 after
either without anyone asking. `auto` adds the patterns; `none` takes the
author's own characters away.

**Four characters suggest a break, not two.** The soft hyphen and the hyphen
are the obvious pair; the Armenian hyphen and the double oblique hyphen are
the same thing in scripts that write it differently. A dash is *not* one — an
en dash breaks because it is punctuation between words, not because it is a
hyphen inside one. And a space is not one either: `none` stops words being
broken, not lines being made, which is the last row.

Six mutations, five red. The sixth cannot be killed and says so in the source:
the guard that keeps a **mandatory** break from being suppressed is
unreachable, because all four suggestive characters are class BA and none of
them ever carries one. `(> b 0)` would answer the same as `(== b 1)` for every
input there is. It is written the narrow way because that is the rule — a
newline is not a character inside a word — not because a row reaches it.

## What it does not cover
