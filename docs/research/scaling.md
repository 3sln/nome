# How nome's time grows with the document

> **Superseded by D1066 and D1088** ([ROADMAP](../../ROADMAP.md)): the D1065 round-count explanation was corrected by [fixpoint](fixpoint.md); the ~1,000-pages/s target was replaced by [workload-specific positioning](path-to-10x.md). Linear scaling remains a goal; measurements below belong to their stated revisions.

*Track CP's second half (D1057 on). D1056 measured a generated book with
`bb bench-doc [chapters] [runs]` and found the cascade linear and three later
stages super-linear. This note records each fix and the growth curve after it.*

## The goal

Agreed with the project owner (D1062), in this order:

1. **Linear scaling.** Twice the book, twice the time, at every size.
2. **Single-threaded throughput toward ~1,000 pages a second**: a
   50,000-page document in under a minute. Single-threaded because wasm
   stays single-threaded (D800, `stylo-cascade.md` section 3), so it is the
   number every host and embedder gets.
3. **Per-page parallel layout and emit** on a desktop: ~5-15 s for 50,000
   pages, through the `Task` port with SPEC §6's serial/parallel byte
   compare.

**50,000 pages in under a second was considered and judged infeasible**:
~20 us a page including writing the PDF, less than formatting one page's
content stream costs on its own.

**Every performance step is measured with `bb bench-doc`** before and after,
and the curve below records it.

## The method

- **The document** is `kin/scripts/benchbook.py`'s book: ~400 elements a
  chapter of headings, paragraphs with inline markup, lists, tables, quotes and
  figures, the UA sheet, a ~30-rule author sheet and one `@font-face`.
  Deterministic, so a timing is a timing of the same bytes.
- **The number** is `bb bench-doc N 1`'s `total` (Go host, wall-clock of
  `Expand` + `Resolve` + `Project` + `Emit`, one run under the CPU profiler,
  Apple silicon). One run is noisy by ~10-30% at 3 chapters; the 12-chapter
  column is the one that shows the curve.
- **The growth exponent** is log2(t12 / t6): 1 is linear, 2 is quadratic.
- **Byte-identical output is the bar for every fix.** Each commit renders the
  3- and 6-chapter books and `test/driver/render/doc.html` with a Go driver
  built at the parent commit and at the fix (`--stage=render`) and compares
  the bytes, besides the engine, identity and driver gates.

## The fixes

### 1. The paint order's member lists (D1057)

`pa-unit` ran Appendix E's steps for each painting unit by scanning EVERY box
of the tree once per step, asking `pa-group` / `pa-line-owner` /
`pa-context-of` -- each a walk up the parent chain -- of each. Step 6 calls
`pa-unit` in mode 2 for every in-flow block, and a book is one stacking context
with thousands of blocks, so the order cost O(blocks x boxes x depth).

The three memberships depend on the box alone, so `pa-index` computes them once
and inverts each into per-owner member lists with a counting sort. Filling in
index order makes every list ascending, and ascending index is tree order, so
iterating a list visits exactly the boxes the old filter passed, in the old
order. Steps 3 and 9 still pick the least remaining z by a scan, now of the
group's members only. The walk stays as `pa-unit-walk`/`pa-order-walk`, the
reference `kin/painttest.kin` holds the indexed order equal to on 300 random
trees.

### 2. The display list's two lists (D1058)

`db-page` paints one page from the whole document's order and placement list.
It walked EVERY step of the order for every page, and for each step scanned
the placements from the first for one with this page and this box
(`db-placement-of`): O(steps x placements) a page, so O(n^3) over a book.

`db-index` builds, once, each box's placements in placement order and each
page's steps (those whose target has a placement there, once each, in paint
order); `db-page-ix` visits only the page's steps and walks only the target's
placements. A step skipped this way wrote nothing on that page before, so the
pages are the same; `kin/dlindextest.kin` holds both lists to brute-force
scans on random placement lists. `db-page` keeps its signature and builds the
index per call, which is linear a page.

### 3. The paragraph bands' index (D1059)

`rd-para-bands` (D979/D980) had no parent pointer and found one by scanning
every box's children, once per ancestor level; it asked that for every float
against every paragraph placement (`rd-precedes`, `rd-bfc-of`,
`rd-float-side`), scanned every box for floats and every placement for each
float's first, and scanned every placement for each paragraph's own. O(n^2)
to O(n^3) once S4 called it from the page path, every projection round.

`rd-band-index` writes down once a call: each box's parent (the FIRST box
listing it, which is what the scan answered), each box's first placement, its
placements in order, and each page's floats keyed by their first placement's
page, ascending. A paragraph placement reads only its page's floats, in the
box order the old scan met them. `kin/bandindextest.kin` holds every list to
its scan on random child lists (a box listed twice, boxes nobody lists),
facts, float sides and placements.

### 4. The paint inputs, once an emission (D1060)

With the three kin stages linear, `Emit` was still 19 s of a 12-chapter book:
every host's `DisplayList` rebuilt the WHOLE DOCUMENT's paint inputs -- the
paint boxes and order, the background, border, radius, image and lattice
arenas (each a cascade read per box, the colours parsed from text) -- for
every page, and `Emit` walks the pages twice. O(pages x boxes).

Each host now builds them once (`paintInputs`, with `db-index` over them) at
the top of `Emit` and hands them to both page walks (`displayListWith`, which
calls `db-page-ix`). The public `DisplayList` builds them for its one call, as
before.

### 5. The atomic widths, only at the paragraph's own boxes (D1061)

`tp-paragraph` filled a fresh arena with EVERY box's margin-box width
(`pa-outer-inline`) for every paragraph, and `pa-object-widths` reads it only
at the paragraph's characters' owners: O(paragraphs x boxes) a text pass. The
arena is now the text pass's, one cell a box, and each paragraph writes only
its owners' cells, fresh from the model as it stands then (the inline-block
metrics between paragraphs change it).

### 6. The measure that stops at the page, and the state in one pass (D1064)

`bl-layout` measures every in-flow child with no room before placing it
(D684/D690): the measure says how tall the child is, `bl-taller` compares that
with the room, and a child that does not fit is laid out again against the room
that is left. On a page the root's child is `body`, so each page measured the
whole REST of the document before laying out one page of it: O(pages x boxes)
a projection round, and a trace showed it plainly (BlLayout calls per page
proportional to what remained).

Past the room the measure has one answer to give -- the child does not fit --
so a walk with a room hands each child's measure a cap, the room less where
the child can start at the earliest, and a measure whose height is its
content's stops once its last border edge is past it, reporting that edge. A
capped measure hands its children what is left of the cap, so it stops at the
deepest level that can. With no negative margin nothing later in a walk moves
the content up, so the cut size is a lower bound and the child is taller
either way, and a taller child is laid out again against the room -- which
replaces the measure. The two places a measure that is too tall is KEPT (a
first child that may not break inside, or with no room left) get the full
measure. The switch is on only for documents with no negative margin.

The same round's state vector (`fr-box-state`) asked `fr-first-of` -- a scan
of every fragment row -- for every box: O(boxes x fragments) a round, which
an instrumented 48-chapter run put at ~180 s. It is one pass over the rows.

## The curve

`bb bench-doc` totals, seconds (elements: 1197 / 2380 / 4740):

| After | 3 ch | 6 ch | 12 ch | 24 ch | 48 ch | exponent 6->12 | paint order, 12 ch (CPU) |
|---|---|---|---|---|---|---|---|
| D1056 (before) | 4.5-6.4 | 21.8 | 127 | | | 2.5 | 53 s |
| D1057 paint order | 3.5 | 13.9 | 79.4 | | | 2.5 | ~0 |
| D1058 display-list pages | 3.2 | 11.4 | 46.6 | | | 2.0 | ~0 |
| D1059 paragraph bands | 3.0 | 8.9 | 27.7 | | | 1.6 | ~0 |
| D1060 paint inputs once | 2.3 | 4.7 | 9.8 | | | 1.1 | ~0 |
| D1061 atomic widths | 2.1 | 4.7 | 9.2 | 34.5 | | 1.0 | ~0 |
| D1064 capped measure, one-pass state (before: 2.1 / 5.2 / 9.1 / 34.7) | 1.75 | 4.0 | 8.2 | 24.9 | 54.8* | 1.0 | ~0 |
| D1068 chapters on their own pages (break propagation) | 1.8 | 3.9 | 10.8 | 22.0 | 59.3 | 1.5 | ~0 |
| D1069 band cycles pinned (rounds 3/3/7/7/8, all settle) | 1.7 | 3.4 | 10.5 | 19.8 | 51.6 | 1.6 | ~0 |
| D1070 the loop in kin, same work (before: 1.77 / 3.45 / 10.6 / 24.2 / 72.4, load ~5) | 1.69 | 3.39 | 9.87 | 19.6 | 43.7 | 1.5 | ~0 |
| D1071 incremental text pass (pages/s 27 / 27 / 25 / 25 / 24) | 1.03 | 2.06 | 4.31 | 8.56 | 18.0 | 1.07 | ~0 |
| D1072 Latin-1 line-break rows (pages/s 31 / 30 / 29 / 28 / 27) | 0.91 | 1.82 | 3.79 | 7.71 | 16.1 | 1.06 | ~0 |
| D1073 one walk of a rule's selectors, one scan each (pages/s 37 / 36 / 34 / 33 / 30) | 0.76 | 1.53 | 3.18 | 6.51 | 14.4 | 1.06 | ~0 |
| D1074 emission's page walk in kin, one walk (pages/s 37 / 36 / 35 / 33 / 30) | 0.75 | 1.52 | 3.14 | 6.53 | 14.7 | 1.05 | ~0 |
| D1075 one resolver for the computed-text table (pages/s 44 / 42 / 39 / 37 / 34) | 0.64 | 1.31 | 2.77 | 5.81 | 12.6 | 1.08 | ~0 |
| D1076 deflate's powers of two a table (pages/s 44 / 43 / 41 / 41 / 37) | 0.64 | 1.28 | 2.68 | 5.33 | 11.7 | 1.07 | ~0 |
| D1077 margins stop collapsing through at the first solid child (pages/s 45 / 44 / 43 / 42 / 38) | 0.63 | 1.24 | 2.53 | 5.13 | 11.6 | 1.03 | ~0 |
| D1078 each sheet indexed once a pass, unmatchable selectors unscanned (pages/s 50 / 50 / 48 / 47 / 46) | 0.56 | 1.10 | 2.28 | 4.59 | 9.36 | 1.05 | ~0 |
| D1079 deflate skips candidates that cannot beat the best (pages/s 54 / 52 / 52 / 47 / 48) | 0.52 | 1.05 | 2.11 | 4.65 | 9.12 | 1.0 | ~0 |
| D1081 deflate writes whole values (load 8-18; the D1080 build under the same load: 1.01 / 1.66 / 5.14 / 10.6 / 31.0; pages/s 31 / 32 / 27 / 34 / 41) | 0.91 | 1.73 | 4.03 | 6.44 | 10.7 | 1.2 | ~0 |
| D1082 a paragraph's line index (best of 2, load 5-10; D1080/D1081 back to back: 0.62/1.33/2.70/6.70/11.9 and 0.73/1.49/2.67/4.87/11.0; pages/s 59 / 58 / 53 / 50 / 48) | 0.47 | 0.94 | 2.04 | 4.35 | 9.01 | 1.1 | ~0 |
| D1083 a link's landing once an emission, the table's slot rows once (load 8-20: wall-clock is noise; `placementOfID` 3% -> ~0, `used()` 11.6% -> 8.3% of the samples; pages/s 58 / 55 / 51 / 51) | 0.49 | 1.00 | 2.14 | 4.24 | | | ~0 |
| D1084 `:is`/`:where` alternatives, type verdicts per name (best of 2, load 10-20; `cc-collect-ix` 18% -> 10% of the samples; pages/s 53 / 56 / 50 / 59 / 59) | 0.52 | 0.98 | 2.18 | 3.65 | 7.37 | 1.15 | ~0 |
| D1085 only a list item's marker (best of 2, load 10-14; D1084 back to back 1.12/2.25/2.20/4.91/9.73; pages/s 58 / 50 / 53 / 51 / 46) | 0.48 | 1.10 | 2.05 | 4.23 | 9.42 | 1.0 | ~0 |
| D1086 GPOS lookup digests (best of 2, load ~8; 24 ch a load spike; interleaved 48 ch: D1085 5.75 -> 5.54 s, D1080 8.58 -> 5.50 s; pages/s 77 / 76 / 69 / 47 / 66) | 0.36 | 0.72 | 1.57 | 4.64 | 6.56 | 1.1 | ~0 |
| D1087 the face set once a projection (best of 3, load ~13; D1086 back to back 0.31/0.61/1.31/2.63/5.47, D1080 2.08 at 12 and 8.62 at 48; pages/s 90 / 91 / 86 / 85 / 81) | 0.31 | 0.60 | 1.27 | 2.54 | 5.32 | 1.08 | ~0 |

\* 9 projection rounds, past the default limit of 8 (`NOME_LIMIT_ROUNDS=40`);
the book was refused before D1064 too.

(The machine was shared with another session's gates from D1059 on -- load
average 8-20 -- so the later rows carry more noise than the early ones.)

**All four hosts, `--stage=render` wall-clock, 6 chapters** (D1056 -> after
D1061, ~1s resolution): Go 21.3s -> ~5s, Rust 12.1s -> ~3s, C# 17.9s -> ~6s,
Java 16.5s -> ~5s; the 3- and 6-chapter books render to the same bytes in all
four as before track CP's fixes.

## What is still super-linear

**After D1064 every stage of a round is linear, and the round COUNT is what
grows**: 3 / 4 / 4 / 8 / 9 projection rounds for 3 / 6 / 12 / 24 / 48
chapters. A round is a text pass (~1.9 s at 24 chapters, re-run whenever any
paragraph's bands moved), a `rd-break` (~0.2 s) and the bands. So 12 -> 24
chapters is 3.0x (twice the book, twice the rounds) and 24 -> 48 is 2.2x
(rounds 8 -> 9).

### What changes between rounds (D1065)

Measured with an instrumented copy of the Go build: per round, the state cells
(a page per box, then a band digest per paragraph) that differ from the round
before.

| chapters | round 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 |
|---|---|---|---|---|---|---|---|---|
| 12 | 2024 / 35 | 216 / 4 | settled | | | | | |
| 24 | 5440 / 79 | 1305 / 24 | 143 / 22 | 419 / 21 | 0 / 3 | 0 / 1 | 0 / 1 (= round 6) | |
| 48 | 12324 / 171 | 4488 / 67 | 636 / 43 | 1155 / 29 | 40 / 6 | 30 / 2 | 29 / 2 | 29 / 2 (= round 7) |

(page cells / band digests changed.) It is not digest noise; every change is a
real one:

- **Round 1 breaks the text with no bands at all**, so round 2 re-breaks
  every paragraph beside a float -- thousands of boxes change page.
- **Then the floats' feedback runs down each chapter**: a paragraph re-broken
  against its float's new band takes a line more or fewer, which moves the
  next float, whose paragraph is re-broken next round. A chapter starts on a
  page of its own (`h1 { break-before: page }`), so chapters do not disturb
  each other's layout, only each other's page numbers.
- **And some never settle.** At 24 chapters one paragraph's float band
  alternates between block offsets 3945 and 2630: five lines against the
  first, four against the second, and the float lands at the other offset.
  A genuine period-2 cycle, which `nome.settle` detects when round 8 repeats
  round 6. At 48 chapters a cycle moves a page break (29 boxes change page
  every round) and is detected at round 9 -- **past the default rounds limit
  of 8, so the 48-chapter book is REFUSED** without `NOME_LIMIT_ROUNDS`.

**Why the count cannot be made size-independent here.** The loop stops when
the WHOLE state repeats, so the count is the slowest chapter's (its
transient plus its cycle), and more chapters is more chances of a slow one.
Settling each chapter on its own would stop a cycling chapter at its OWN
repeat -- and `Project` renders the LAST round's arenas, so the phase it
stops in is the output: a different document wherever a chapter cycles, which
both the 24- and 48-chapter books do. For a document whose chapters all
settle the answer would be the same, but that needs a per-chapter text pass
and `rd-break`, which is the item below. (A finding on the side: for a
cycling loop the pages come from the last round while `se-winner`'s state --
the smallest in the cycle, which `rd-absolute` and `Projection.state` read --
may be the other one. D825 assumed nothing cycles; float bands do.)

**D1066 found the premise above wrong** (`fixpoint.md`): chapters do NOT
start on pages of their own -- the `h1`'s `break-before` is a first child's and
break propagation was never wired -- so the transient runs down the whole book,
and the cycles are paragraphs whose bands depend on their own page break.

**What would make it linear, keeping the bytes:** an incremental text pass.
Past round 2 at most a few dozen paragraphs' bands change, while every round
re-shapes, re-measures (the intrinsic widths, 40% of the pass and not band
dependent at all) and re-breaks every paragraph of a 24-chapter book (~1.4k `<p>` alone).
Re-breaking only the paragraphs whose bands moved, and reusing every other
paragraph's rows, makes a round cost what changed; it needs the text pass's
append-only arenas (lines, heights, runs, glyphs, atomics, links) to take one
paragraph's rows back, which is a change to the text pass's shape across the
four hosts, not an index.

### After D1066-D1069

The round count no longer grows with the book: 3 / 3 / 7 / 7 / 8 rounds for
3 / 6 / 12 / 24 / 48 chapters, every book settles, and 48 chapters is accepted
at the default limit (`fixpoint.md`). The 6 -> 12 step is now the one that
jumps (3 -> 7 rounds: from 12 chapters a chapter cycles and needs pinning), and
past it the curve is linear (24 -> 48: 2.6x on a loaded machine). What is left
is per-round cost: the text pass is ~65% of the total and runs in full every
round a band moved -- the incremental text pass (CP P6c, `fixpoint.md` §6).

### After D1071

A round past the first breaks only the paragraphs whose reads moved (CP P6c
step 1): the 48-chapter book breaks 14,753 paragraphs and replays 80,223
across its passes (56,410 boxes), and the curve is linear again from 6
chapters on -- 24 pages a second at 433 pages, against 6-10 before. The text
pass is no longer the round's cost; what is left is per page and per
document, not per round.


## Where the time goes at D1080

Profiled at D1080 (`bench-doc`'s Go arm under the CPU profiler, the machine
shared with another project's builds, so the shares are the number and not the
seconds). CUMULATIVE share of the samples, 12 chapters (109 pages, 7 rounds)
and 48 chapters (433 pages, 8 rounds):

| stage | 12 ch | 48 ch | what it is |
|---|---|---|---|
| `Expand`: the cascade (`cascadeAs`, every pass) | 18% | 17% | `cc-collect-ix` 14% / 13%: every element against every rule (S1) |
| `Project`: `BoxTree`, of which the computed-text table | 9% | 11% | `used()`, first asked by `markerString`: a resolver call per node and slot |
| `Project`: `pj-project` | 37% | 38% | |
| -- the text pass (`tp-text-pass-inc`) | 34% | 32% | of which shaping 8%, the two intrinsic measures 8%, breaking and runs 7% |
| -- `rd-break` (every round) | 3% | 4% | |
| `Emit` | 27% | 28% | |
| -- deflate (`dz-zlib`) | 16% | 17% | matching 6%, writing bits one at a time 5%, pricing 2%, Adler-32 4% |
| -- the page walk and paint inputs | 8% | 8% | |
| the Go allocator (`growslice`, `mallocgc`) | 15% | 12% | arenas grown a cell at a time, scratch `new-cells` per call |

**The rounds are not the cost any more.** Of 14,753 paragraphs the 48-chapter
book breaks, ~11.9k are the FIRST pass (80,223 replays over 8 passes is ~11.9k
paragraphs a pass); the rounds after it break ~2.9k between them, about 6% of
the run, and `rd-break` is 4%. Breaking inside layout (P6c step 2) would
remove at most those ~10%, so it is not first. What a paragraph costs once is:
it is SHAPED, then its lines are found THREE TIMES -- `in-para-min` (every
opportunity), `in-para-max` (no wrapping) and the real break -- each a full
UAX #14 scan (`ln-line-break-at`, 2.1 s of 23 s sampled).

**Flat, the top is the arena read itself** (`CellsAt` 15-18%, `CellsPush`
8-14% with its `growslice`): the cost is spread over loops, not concentrated in
one function. The order of attack, largest contained win first: deflate
(byte-identical by construction: whole codes and values a write, not bits; one
Adler pass; length and distance codes by arithmetic), the computed-text table,
the paragraph's three breaks sharing one opportunity scan, S1's rule buckets,
then the round count.

### After D1081-D1087

The same sitting, best of 3: **50 -> 81 pages a second at 48 chapters, 52 ->
86 at 12** (8.62 -> 5.32 s and 2.08 -> 1.27 s), every book byte-identical.
What each took, in the order done: deflate's bit writer and codes (D1081), a
paragraph's line index (D1082 -- the three fits each re-walked the shaped
paragraph per opportunity), a link's landing and the table's slot rows
(D1083), the UA hints' `:where()` alternatives and per-name type verdicts
(D1084), only a list item's marker (D1085), GPOS lookup digests (D1086, 12M
`sh-pos-at`s to 320k), and the face set once a projection (D1087).

**A measuring note.** From D1085 on the breakdown comes from `defer` timers in
an instrumented copy of the Go build (`port.ProfAdd` around named functions),
not from pprof's per-line attribution: with kin's arena reads inlined, pprof
put 10% of the run on one `ut-white-space` call that timers measured at 3 ms.
Timed at D1087 (48 chapters, ~6.4 s with the timers): the text pass 2.5 s
(paragraphs broken 1.9 s: shaping 0.67, lines and runs 0.75, the line index
0.24, bidi levels 0.23), `Emit` 1.7 s (deflate 0.80, the page walk 0.45, the
content streams 0.29, the paint inputs 0.25), the box tree with the
computed-text table 0.82, the cascade 0.60, `rd-break` 0.45 over 7 rounds, the
intrinsic fold 0.36 over 8 passes. The round count is still not the cost:
P6c step 2 would save `rd-break`'s later rounds and the ~20% of paragraphs
broken again, ~10% together.
