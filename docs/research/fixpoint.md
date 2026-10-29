# The projection fixpoint: why it cycles, and the rule that ends it

> **Superseded by D1068–D1071, D1088 and D1113** ([ROADMAP](../../ROADMAP.md)), for implementation status and throughput targets: break propagation, band pinning, the kin projection loop and incremental text replay landed. D1113 adds page-dependent references, so the early statement that page numbers have no readers is historical. The cycle rule remains in force; the ~1,000-pages/s ambition in §8 was replaced by [workload-specific goals](path-to-10x.md).

*Track CP's P6b and track HK's HK.4 (D1066 on). D1065 measured that the
projection loop's round count grows with the book and that some documents never
settle. This note finds why, states the rule that replaces "stop when the whole
state repeats", and plans the two steps after it -- the incremental text pass
and the loop in kin. SPEC §2.2.1 is amended to the rule; the ROADMAP's CP and HK
items track the slices.*

Every number below is from the Go host on `kin/scripts/benchbook.py`'s book
(`bb bench-doc`, or an instrumented copy of the same build), at `170ca11c`
unless a slice is named.

## 1. What a round feeds the next

SPEC §2.2.1: round *n* breaks every paragraph's text against the float bands
round *n-1* derived (`rd-para-bands`), lays the document out (`rd-break`) and
derives the bands again. Call the bands round *n* READS `T(n)` (`T(1)` is none)
and the bands it DERIVES `B(n)`. Today `T(n+1) = B(n)`, and the loop stops when
the whole state -- every box's page, then one band digest per box -- equals an
earlier round's.

Two facts make the loop a function, and everything below leans on them:

1. **A round is a pure function of `T(n)`.** The text pass reads the document,
   the medium and `T(n)`; layout reads what the text pass wrote; nothing else
   crosses rounds (page numbers are carried, but nothing reads them yet).
2. **So two rounds that read equal `T` are the same round** -- same arenas, same
   state, same `B`.

## 2. Why a book needs more rounds the longer it is

D1065 read the growth as "the slowest chapter's transient", assuming each
chapter starts on a page of its own (`h1 { break-before: page }`). **It does
not.** The `h1` is the FIRST child of its `<article>`, and css-break-3 §3.1.1
says a first child's `break-before` is propagated to its container, "where it
can take effect" -- the gap between the two articles. `nome.breakprop`
implements that propagation and has laws (P3.14), but **no host ever calls it**:
`breakValues` writes each box's own values and stops. So a `break-before` on a
first child is never honoured, and the bench book is one continuous flow: its
chapters run into each other, a float's correction in chapter 3 moves every
page after it, and the transient runs down the whole book. A three-line probe
shows it: `<article><h1 style="break-before:page">` after another article puts
the heading on the same page.

With the propagation wired (an instrumented copy of the Go host, calling
`pr-propagate` over the box tree in tree order), the chapters separate and the
OLD loop's round count stops growing with the book:

| chapters | 3 | 6 | 12 | 24 | 48 |
|---|---|---|---|---|---|
| rounds today | 3 | 4 | 4 | 8 (cycles) | 9 (cycles; refused at the default 8) |
| rounds, breaks propagated, old loop | 3 | 3 | 6 (cycles) | 6 (cycles) | 6 (cycles) |

It is a conformance fix in its own right (every print sheet that writes
`h1 { break-before: page }` inside a section wrapper hits it), and it changes
the pages of every document with a forced break on a first or last child. It is
the second slice (D1068).

## 3. Why some documents never settle

Two paragraphs cycle in the 48-chapter book, and both cycle the same way:
**a paragraph's bands depend on where that paragraph itself breaks across a
page**, because `rd-para-bands` reads a split paragraph through its line
windows (D1015) and writes every band in the WHOLE paragraph's coordinates.

- **A float deferred past the paragraph's break (box 19653).** The paragraph
  starts near a page's end; the float before it does not fit and goes to the
  next page's top (D986). Its band, in paragraph coordinates, starts where the
  paragraph's second piece starts. Banded from its fourth line, the paragraph
  takes four lines; three fit, one would be a widow, so it breaks 2|2 -- which
  moves the band up to the third line. Banded from the third, it takes five
  lines and breaks 3|2 -- which moves the band back down. Neither layout is
  consistent with the bands it was broken against: there is no fixpoint.
- **A band clipped by the paragraph's own window (box 51337).** A float 3.3
  lines tall beside a paragraph's first four lines makes it five lines, which
  splits it 3|2; the piece on the page is three lines, so the band is clipped
  to three; three narrowed lines make four, which fit unsplit; the unsplit
  paragraph's band is the whole float again.

A browser has neither problem because it has no rounds. LayoutNG breaks a
paragraph's lines INSIDE block layout, against the exclusion space the floats
placed so far define; a float that does not fit is pushed to the next
fragmentainer before the lines after the break are laid out, and widows and
orphans are met by laying the paragraph out again with an earlier break. The
lines on each page are broken against that page's floats, once. nome breaks
text in a stage of its own before layout (§2.2.1's five stages), so the bands
are a guess layout corrects a round later, and a paragraph whose bands depend
on its own break can chase itself. §6 below is how nome gets the browser's
order back for the common case; the rule in §4 is what makes the case that
remains -- a band that genuinely depends on its own paragraph's break -- end.

## 4. The rule

### 4.1 Settling: the next round's input repeats

**The loop is settled when `T(n+1) = T(n)`.** By fact 2 the round that would
read `T(n+1)` is round *n* again, so it is not run: its state, which is round
*n*'s, is pushed into `nome.settle`'s history as it stands, and `se-status`
sees two equal states. The history still holds two states for a settled loop
(SPEC's "two is the floor"), and what changed is that the second costs nothing.
Today that round runs `rd-break` and the bands again for nothing.

The state digest is of `T(n+1)` -- what the next round reads -- rather than of
`B(n)`. For a loop with no pins (below) the two are equal, so the state vector
of every document that settles today is unchanged.

### 4.2 Cycling: the input repeats a round further back

**A cycle is `T(n+1) = T(j)` for some `j < n`** -- the next round would repeat
round *j*, and by fact 2 every round after it repeats rounds *j..n* for ever.
This is visible a round before the state vector repeats (the state of round
*n+1* is a function of `T(n+1)`), and it is exact: the comparison is of the
band rows themselves, not of a digest.

**The answer for a cycle: each paragraph whose bands differ among `T(j)..T(n)`
is PINNED to the union of its rows over the cycle**, and a pinned paragraph's
text bands are from then on that union plus whatever it derives, kept:
`T(n+1)(p) = Pin(p) := Pin(p) ∪ B(n)(p)`. An unpinned paragraph reads `B(n)` as
before. The loop then carries on.

Why the union. Every row in it is a float the paragraph's text met in some
member of the cycle, so the text avoids every float position the cycle visits:
nothing is drawn under a float, and a pinned paragraph's lines are only ever
narrower than one member's, never wider. For 19653 the union bands lines 3 to 6
(five lines, split 3|2; the third line, on the first page, is narrower than it
needed to be); for 51337 the union is the float's whole height (five lines,
split 3|2). Both are stable: the bands each layout derives are inside the union.

The smallest-state tie-break `nome.settle` already has would pick ONE member of
the cycle -- for 19653 the 2|2 layout, whose third line is drawn full width
across the float that went to the next page. A state that the loop cannot
reproduce from its own bands is not a defined output; it is one half of an
oscillation.

### 4.3 What changes, exactly

**Only documents that cycle today.** A pin is created only when `T(n+1) = T(j)`
with `j < n` and `T(n+1) ≠ T(n)`; until the first pin the loop is today's loop
(the bands and the order are unchanged), so that condition is today's loop
reaching a period of two or more -- which by fact 2 never ends, so today's
loop never settles on that document and its output is the last round's half of
a cycle (or a refusal at the round limit). A document that settles today never
pins anything, and the only difference it sees is the round it no longer runs
(§4.1): **byte-identical output**, checked on the 3- and 6-chapter books, the
render document and the non-WPT corpus with a Go driver built before and after.

The changed documents get a defined output: the pinned unions, laid out.

### 4.4 Termination and the round bound

- **Each cycle pins at least one new paragraph.** A pinned paragraph's `T` only
  grows (rows are added, never removed), so it cannot differ between `T(j)` and
  `T(n+1) = T(j)` without being constant over the whole cycle; the paragraphs
  that differ across a cycle are therefore unpinned ones. A document of *P*
  paragraphs pins at most *P* times.
- **Between pins the loop is today's loop**, and the round cap stays the named
  error for a document that neither settles nor repeats.
- **The bound.** With chapters separated (§2), a chapter's bands are a function
  of the chapter alone, so the loop needs `max(transient) + lcm(period) + 1`
  rounds after the last pin, maxima over chapters -- not a sum. Every cycle
  found in the bench book has period 2, so that is the slowest chapter's
  transient plus three, and adding chapters only adds chances of a slow one.
  The bench book: **3 / 3 / 7 / 7 / 8 rounds** for 3 / 6 / 12 / 24 / 48
  chapters (8 states, 7 run, for 48 -- under the default limit, which now
  counts a free settling round as a settled loop rather than a running one).
  A size-INDEPENDENT bound needs a cycle to be found per chapter rather than
  for the whole document (§4.5).

### 4.5 Considered and not taken

- **A paragraph whose bands come back** (`B(n)(p) = B(n-2)(p)`) **is pinned.**
  Finds both cycles two rounds earlier, but transients do it too: the 6- and
  12-chapter books pin a paragraph at round 3 and render different bytes.
- **Monotone bands from the start** (a paragraph's bands only ever grow).
  Changes every document whose transient moves a band, which is most documents
  with floats.
- **Chapter-local cycles.** A chapter (cut at a forced break in the root's
  flow) whose OWN bands repeat with period two or more is pinned without
  waiting for the rest of the book; the 48-chapter book then settles in 7. It
  is exact only while the chapter's input -- what the page break hands it, a
  table's continuation or a deferred float -- stays the same, and that can
  change after the pin when an earlier chapter is still moving. Requiring every
  earlier chapter to have settled makes it exact again and gives up the gain
  (10 rounds for 48, measured before breaks propagated). Kept as the next step once §6 makes rounds cheap enough
  that the difference is time rather than a limit.
- **Seeding round 1 with bands from a measure pass.** The measure pass is a
  layout of unbanded text, which is round 1.

## 5. The winner and the arenas (rd-absolute)

`Project` keeps the LAST round's arenas -- fragments, placements, lines, text
runs -- and hands `rd-absolute` and `Projection.state` the WINNER's state
(`se-winner`, the smallest in the cycle). For a settled loop the two are the
same state (D825). For a cycling one they need not be: an absolutely positioned
box is placed on the page the winner gives its containing block, at the offset
the last round's fragments give it, and `PageOf` disagrees with the PDF.

**Fix (D1067): after a cycle, run on until the round's state is the winner's.**
By fact 2 the cycle repeats, so the winner comes round within `period - 1`
rounds, and the arenas and the state are then one round's. Nothing that settles
runs an extra round. After §4 a band cycle no longer reaches `se-winner` (it is
pinned a round before the state repeats); the fix is for the feedback still to
come -- page references and running heads, P6.1/P6.4 -- whose cycles the
tie-break is for.

## 6. The incremental text pass, and the browser's order

The text pass is ~90% of a round (1.9 s of 2.1 s at 24 chapters) and every
round re-runs it over every paragraph whenever ANY band moved. Most of it does
not depend on bands at all: segmentation, bidi, itemisation, shaping, the
atomics' widths and the intrinsic sizes (~40% of the pass) are functions of the
paragraph and the cascade; only line breaking, the lines' placement and the
runs' slices read bands.

**Step 1 -- a paragraph's broken lines keyed by its inputs.** Split
`tp-paragraph` at `pa-lines-band`: the band-free half runs once a projection
(and again only where the shrink loop changed a width), and keeps per paragraph
the shaped buffer and owners it builds; the band-dependent half runs for a
paragraph only when its `T(p)` differs from the one its rows were made from.
The arenas it writes are append-only today (`lines` points into `heights`, a
text row into `runs` and `uni`; `atomics` and `links` are scanned whole), so
re-breaking one paragraph means writing its rows afresh and dropping its old
ones: either a per-paragraph compaction between rounds, or keying `atomics` and
`links` by paragraph the way `lines` already is. A round past the first then
costs `rd-break` plus what moved -- a few dozen paragraphs after round 2.

**Step 2 -- breaking inside layout.** With breaking a function of `(paragraph,
bands)` and memoised, `bl-layout` can break a paragraph when it reaches it,
against the floats already placed on its page -- the browser's order. A float
before a paragraph on the same page then bands it in the same round, and the
rounds that remain are for bands that depend on the paragraph's own break (§3)
and for page-number feedback. That is most of today's transient gone, and the
case §4 pins becomes the only case that loops.

## 7. The loop in kin (HK.4)

SPEC §2.2.1 kept the loop in the host because "a reader who tried to put the
loop in kin would get as far as TEXT and stop". Since D1055 TEXT is kin's
(`tp-text-pass` over the face table), so that reason is gone: every stage of a
round, the settle check, the pins (§4), the chase (§5) and the incremental
pass's cache (§6) are kin vocabulary over arenas. What stays the host's is
building the inputs (the cascade's tables, the face table, the image tables) and
reading the answer. HK.4's first slice is `Project`'s loop as one kin function,
`pj-project`, with the four hosts' copies reduced to the call -- so §4 to §6 are
each written once rather than four times. It goes after the rule, so the rule
lands in a loop the gates already compare across four hosts.

## 8. Expected effect on the CP targets

Measured today (D1065, Go, `bench-doc` total): 1.7 / 4.5 / 7.9 / 23.8 s for 3 /
6 / 12 / 24 chapters, 52 s for 48 with the limit raised -- about 8 pages a
second at 413 pages.

- **Break propagation (D1068)**: rounds 3/3/6/6/6 -- the count stops growing,
  so the book is linear in the round count; per round unchanged.
- **The rule (D1069)**: 3/3/7/7/8 rounds, 48 accepted at the default limit; the
  free settling round saves an `rd-break` a document. Time roughly unchanged:
  the rounds are still full text passes.
- **The incremental text pass (§6 step 1)**: a round past the first costs
  `rd-break` and the bands (~0.1 s a 12-chapter book) plus the paragraphs that
  moved, so `Project` falls from rounds x text pass to one text pass plus
  rounds x layout: about 4.5 s + 7 x 0.5 s for 48 chapters, against ~40 s --
  roughly 5x on `Project` and 3x end to end (~25-30 pages a second).
- **Toward 1,000 pages a second** (~1 ms a page on one core) the remaining
  costs are per page and not per round, each about ten times that today at 24
  chapters (207 pages): one text pass ~10 ms a page (2 s), the cascade's passes
  ~12 ms (2.5 s; track CP's S1-S4) and emission ~10 ms (2.0 s). Shaping per
  WORD with a cache (a book repeats its words), the rule buckets, and breaking
  inside layout are the three that close most of it; the per-page parallelism
  of target 3 needs §6's pure per-paragraph breaking first.

## 9. The slices

1. **D1067 -- the arenas are the winner's.** After a cycle, run until the
   state is `se-winner`'s. Byte-identical for every document that settles.
2. **D1068 -- break propagation.** `pr-propagate` over the box tree in tree
   order (first/last IN-FLOW BLOCK-LEVEL child; a multicol container stops a
   column break; flex and grid containers take nothing), its answers written
   into `brk`'s before/after cells. Changes the pages of documents with a forced
   break on a first or last child -- the bench book's chapters.
3. **D1069 -- the rule.** `T`'s history, the cycle test, the pins, the free
   settling round; `nome.settle`'s and `nome.round`'s functions, called by four
   hosts. Byte-identical for every document that settles today.
4. **Then** the incremental text pass (CP P6c) and `Project` in kin (HK.4),
   each re-measured with `bb bench-doc` at 3/6/12/24/48 chapters. `Project`
   went first (D1070, `nome.projloop`'s `pj-project`), so the cache is
   written once.
