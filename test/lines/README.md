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

## Nine mutations, and what the three that lived through the first pass meant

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

## The boundary the last gate could not express

The corpus has a paragraph with **nothing in it**, because a blank line
between two paragraphs is one and a line breaker will meet them. It panicked
on the first run — not here, but in the shaper: `sh-propagate` walks
left-to-right text from the LAST glyph, and last of nothing is −1, which is a
read before the start of the arena.

Nothing in the shaper's 1,116,734 assertions had found it, because every case
in `test/shape/runs.txt` has at least one character in it. The hole was in the
corpus rather than in the reasoning, and the next gate walked straight into it.

## The widths are font units, not pixels

A paragraph is measured in the font's own units — 2048 to the em for
Liberation Sans Bold — because that is what the shaper answers in and this
module does no scaling. A caller with a font size converts; the arithmetic
that does it is `nome.geom`'s, in 1/64 of a CSS pixel, and it belongs to
whoever knows the font size rather than to the fit loop.
