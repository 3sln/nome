# How nome's time grows with the document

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

\* 9 projection rounds, past the default limit of 8 (`NOME_LIMIT_ROUNDS=40`);
the book was refused before D1064 too.

(The machine was shared with another session's gates from D1059 on -- load
average 8-20 -- so the later rows carry more noise than the early ones.)

**All four hosts, `--stage=render` wall-clock, 6 chapters** (D1056 -> after
D1061, ~1s resolution): Go 21.3s -> ~5s, Rust 12.1s -> ~3s, C# 17.9s -> ~6s,
Java 16.5s -> ~5s; the 3- and 6-chapter books render to the same bytes in all
four as before track CP's fixes.

## What is still super-linear

Past 12 chapters the curve bends again: 24 chapters (9461 elements) take
34.5s, 3.8x the 12-chapter book. Two causes, both measured with an
instrumented copy of the Go build, and neither a contained index fix:

- **The projection loop takes more rounds on a longer book**: 3 / 4 / 4 / 7 /
  8 rounds for 3 / 6 / 12 / 18 / 24 chapters (each round a text pass and a
  `rd-break`). Every round is linear now, but the loop runs until the whole
  document's page vector settles, so the slowest-settling chapter sets the
  count for all of them. Settling regions independently is a change to the
  fixpoint, not an index.
- **Each page's walk lays out every chapter after it.** `rd-page-frags` lays
  the root out once a page; BlLayout calls per page fall through a round from
  ~4.1k to ~0.6k at 6 chapters and from ~7.5k to ~0.5k at 12 -- proportional
  to what REMAINS. A trace of one page shows the root walk's first pass
  laying out every later `<article>` (and their sections twice, the float
  re-layout), then the retreat pass (D688's `upto`) laying out only up to the
  break. So `rd-break` is O(pages x boxes) a round: 0.3s a round at 12
  chapters, 1.1s at 24. Stopping the first pass at the first kid past the
  page's room would make it linear, but the stop rules (forced breaks,
  `avoid`, deferred floats, multicol) decide where that is, so it belongs to
  `nome.blocklayout`'s own break work, with its own gates.
