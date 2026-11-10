# Where the inventory's slowest inputs spend their time

*D1228. Profiled because one W3C spec, filter-effects-1, took minutes in every
host and breached the 300 s per-stage limit under load (D1225-D1227). Go pprof
on the render driver (`--stage=render`, a copy of `kin/scripts/driver.go` with
`runtime/pprof` started from an environment variable) and macOS `sample` on the
Rust driver.*

## filter-effects-1: inline rectangles, k boxes x n lines x n lines

143 s of CPU, 95% of it under `ir-build` (`kin/inlinerect.kin`), which makes the
paint rectangles of every inline box in a paragraph when the document has any
inline background, border, shadow, filter or opacity (`ir-image-needed`):

| function | cumulative |
|---|---|
| `inlinerect.IrBuild` | 116.9 s (94%) |
| `para.PaLineTopOf` -> `PaLineBoxHeight` -> `LbHeight` | 87.9 s |
| `para.PaVisualGlyphs` -> `ShSliceFirst/Last` | 25.2 s |

For every inline box it walked EVERY line of the paragraph, and for each line it
asked `pa-line-top-of`, which re-sums the heights of all the lines above
(`pa-line-box-height`, a line-box walk each): k boxes x n lines x n lines. It
also re-made each line's visual glyph order with `sh-slice-first/last`, each a
scan of the whole shaped buffer. The spec's index and its long link-dense
paragraphs (8,595 `<a>`) are the worst case.

**Fix.** What a line answers whoever asks -- its visual glyphs, left edge,
stretch, and its top (`pa-line-top-of`'s sum kept running) -- is made once per
line. Each box's characters are found once per owner run (`ir-candidates`,
which also answers the first and last character under each box), so a box fills
its character map only over its own span and visits only the lines whose glyph
clusters overlap that span; a line outside it can have no piece of the box,
since `pa-pieces-walk` counts only glyphs whose cluster the map gives to the
box. Same rectangles, same order.

## css-flexbox-1 and the other spec documents: per-paragraph scans of the sparse rows

The computed-text table's sparse extension (`su-fill-text`, D1034 on) holds one
five-cell row per element and sparse property (transforms, shadows, filters,
the break controls, ...). Several "does any element declare X" questions walked
all of it, and some are asked once a paragraph or once a box:
`cb-optional` (twice a paragraph), `fv-enabled` (once a box in
`ir-image-needed` and once a paragraph), `ff-style-active`, `sv-enabled`,
`sv-text-enabled`, `ht-any`, `ut-any-clip`, `ut-any-mask`, `ut-any-blend`. On
css-flexbox-1 that was a quarter of the Go run (`FvEnabled` 1.2 s, `FfStyleActive`
0.9 s, `CbOptional` 0.8 s of 11.7 s) and about half of the Rust run
(`cb_optional` and the scans inlined into `tp_paragraph`).

**Fix.** The sparse part now ends with one count per sparse slot (128..175)
before its `[start count -1156001]` trailer (`ut-sparse-push-presence`,
`ut-sparse-count`, `ut-sparse-end` in `nome.usedtext`). The pure presence
questions are one read; the ones that must look at a value (a transform that is
not `none`, an active clip) return 0 at once when no row names the slot and
otherwise walk only the rows. A hand-built arena without the table answers -1
and its readers walk as before. `ir-image-needed` also asks `fv-enabled` once a
walk instead of once a box.

## SVG: a `<use>` copied and unpacked its whole target again

patterns-markers-oracle (733 `<use href="#...">` tiles in one SVG) spent 28% of
its run in `sr-bind` (`kin/svgresolve.kin`): every same-document reference
copied the source asset (`sa-copy`) and unpacked it (`sa-unpack`) again, u uses
x n cells -- the shape of a sprite sheet or a pattern drawn as tiles. Now a
same-document reference binds against one lazily made copy and unpack, and an
external one against the unpack of the last external document named (keyed by
its exact URL bytes and processing mode), so A#p, B#q, A#p unpacks A twice and
B once, never once per use. D1221 did the same for paint; this is the resolve
phase's half.

## Before and after

Go CPU seconds, three interleaved base/new repeats (base = HEAD 77b4b974's
driver), min / median, on a machine at load 7-10 -- absolute numbers are
inflated by contention and the ratios are the point:

| input | base min / med | after min / med |
|---|---|---|
| test/clip/filter-effects-1.html | 266.7 / 269.7 | 7.6 / 7.8 |
| test/flex/css-flexbox-1.html | 16.1 / 17.5 | 8.8 / 9.3 |
| test/acceptance/svginput/patterns-markers-oracle.html | 10.1 / 10.1 | 4.4 / 4.6 |
| test/acceptance/manual/svg-patterns-diagram.html | 9.6 / 9.6 | 3.5 / 3.7 |
| book/24 (`benchbook.py 24`) | 11.5 / 11.9 | 9.6 / 11.4 |

Rust, the same way:

| input | base min / med | after min / med |
|---|---|---|
| filter-effects-1.html | 220.24 / 233.83 | 5.52 / 6.18 |
| css-flexbox-1.html | 14.69 / 15.34 | 6.33 / 6.44 |
| patterns-markers-oracle.html | 6.26 / 6.39 | 2.98 / 3.07 |

Rendered alone at a quieter moment, filter-effects-1 went from 143.3 s to 4.9 s
(Go), the same PDF (sha1 763f7d0f...).

## The inventory's top ten by CPU, per host, after

The 1,090-input inventory (D1225's listing; the 100 identical SVG invoices
counted once, so 991 renders), every PDF byte-identical to HEAD's Go driver in
all four hosts. CPU seconds from `wait4` rusage, one run each, under load:

**go** (total 260 s)

| # | input | CPU s |
|---|---|---|
| 1 | book/192 | 81.1 |
| 2 | book/96 | 37.2 |
| 3 | book/48 | 17.5 |
| 4 | book/24 | 5.2 |
| 5 | test/flex/css-flexbox-1.html | 4.4 |
| 6 | test/clip/filter-effects-1.html | 4.1 |
| 7 | test/selectors/selectors-4.html | 3.0 |
| 8 | test/acceptance/manual/svg-patterns-diagram.html | 2.9 |
| 9 | book/12 | 2.7 |
| 10 | test/acceptance/svginput/patterns-markers-oracle.html | 2.5 |

**rust** (total 179 s)

| # | input | CPU s |
|---|---|---|
| 1 | book/192 | 35.6 |
| 2 | book/96 | 19.0 |
| 3 | book/48 | 8.6 |
| 4 | test/flex/css-flexbox-1.html | 6.4 |
| 5 | test/clip/filter-effects-1.html | 4.9 |
| 6 | book/24 | 4.1 |
| 7 | test/gradient/css-images-4.html | 3.1 |
| 8 | test/mathfn/css-values-4.html | 2.5 |
| 9 | test/grid/css-grid-2.html | 2.5 |
| 10 | test/selectors/selectors-4.html | 2.2 |

**java** (total 1992 s)

| # | input | CPU s |
|---|---|---|
| 1 | book/192 | 148.0 |
| 2 | book/96 | 82.7 |
| 3 | book/48 | 60.3 |
| 4 | test/flex/css-flexbox-1.html | 50.0 |
| 5 | test/gradient/css-images-4.html | 38.1 |
| 6 | test/clip/filter-effects-1.html | 37.7 |
| 7 | book/24 | 35.9 |
| 8 | book/12 | 33.4 |
| 9 | test/mathfn/css-values-4.html | 30.8 |
| 10 | test/selectors/selectors-4.html | 28.2 |

**csharp** (total 1416 s)

| # | input | CPU s |
|---|---|---|
| 1 | book/192 | 119.9 |
| 2 | book/96 | 59.6 |
| 3 | book/48 | 31.0 |
| 4 | test/flex/css-flexbox-1.html | 26.2 |
| 5 | test/clip/filter-effects-1.html | 24.8 |
| 6 | test/gradient/css-images-4.html | 19.1 |
| 7 | test/selectors/selectors-4.html | 18.6 |
| 8 | test/png/png-3.html | 18.3 |
| 9 | book/24 | 18.3 |
| 10 | test/mathfn/css-values-4.html | 17.4 |

Go before, for comparison (total 349 s): test/clip/filter-effects-1.html 144.2; book/192 51.5; book/96 23.6; book/48 11.5; test/flex/css-flexbox-1.html 7.7; book/24 5.2.

## What is left

- **Java and C# carry a constant factor on every spec document** (each row
  above also includes a JVM/CLR start, ~1-2 s): css-flexbox-1 is 50 s in Java
  and 26 s in C# against 4-6 s in Go and Rust, with no input of its own
  dominating. That is the hosts' runtime cost, not a superlinear path.

- **The books are near-linear but heavy**: book/192 is ~50-110 s of Go CPU
  (load-dependent) and 7.5 GB peak RSS; 24 -> 48 -> 96 -> 192 chapters grow
  ~2.1x a doubling. Not a cheap fix; track CP P6c step 2 and D1201's arena
  notes are where it lives.
- **css-flexbox-1** is still the slowest spec in Rust after the fix (shaping,
  `cs-shape`, and the block layout's grid walk), with no further superlinear
  path in its profile.
- `ir-candidates` finds an ancestor that is not in the previous run's chain by
  scanning the boxes so far, which keeps it exact without assuming an inline
  box's characters are contiguous; with contiguity (which the box-tree walk
  gives) that scan never finds anything and costs k per new box, k^2 for a
  paragraph of k sibling inline boxes -- microseconds at the inventory's sizes.

## The guards

Operation counts, not wall time (`kin/inlinerecttest.kin`,
`kin/cssbreaktest.kin`, `kin/svginstancetest.kin`):

- `ir-candidates` answers how many ancestor chains it walked: one per owner run
  (7 for 13 characters), not one per character.
- With the presence counts zeroed, `cb-optional` and `fv-enabled` answer 0
  although a row names the slot: the answer is the table's one read, not a walk.
- Alternating external `<use>` sources bind each to its own document.

Mutation receipts: `data/d1228/mutations.json` (8 mutants, all RED).
