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

## The curve

`bb bench-doc` totals, seconds (elements: 1197 / 2380 / 4740):

| After | 3 ch | 6 ch | 12 ch | exponent 6->12 | paint order, 12 ch (CPU) |
|---|---|---|---|---|---|
| D1056 (before) | 4.5-6.4 | 21.8 | 127 | 2.5 | 53 s |
| D1057 paint order | 3.5 | 13.9 | 79.4 | 2.5 | ~0 |
