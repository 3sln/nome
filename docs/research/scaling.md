# How nome's time grows with the document

*Track CP's second half (D1057 on). D1056 measured a generated book with
`bb bench-doc [chapters] [runs]` and found the cascade linear and three later
stages super-linear. This note records each fix and the growth curve after it.*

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

## The curve

`bb bench-doc` totals, seconds (elements: 1197 / 2380 / 4740):

| After | 3 ch | 6 ch | 12 ch | exponent 6->12 | paint order, 12 ch (CPU) |
|---|---|---|---|---|---|
| D1056 (before) | 4.5-6.4 | 21.8 | 127 | 2.5 | 53 s |
| D1057 paint order | 3.5 | 13.9 | 79.4 | 2.5 | ~0 |
| D1058 display-list pages | 3.2 | 11.4 | 46.6 | 2.0 | ~0 |
| D1059 paragraph bands | 3.0 | 8.9 | 27.7 | 1.6 | ~0 |
| D1060 paint inputs once | 2.3 | 4.7 | 9.8 | 1.1 | ~0 |
