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
  *D1230: it is JIT warm-up; see below.*

- **The books are near-linear but heavy**: book/192 is ~50-110 s of Go CPU
  (load-dependent) and 7.5 GB peak RSS; 24 -> 48 -> 96 -> 192 chapters grow
  ~2.1x a doubling. Not a cheap fix; track CP P6c step 2 and D1201's arena
  notes are where it lives. *D1230: the peak was the content streams; see
  below.*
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

# D1230: book/192's peak memory, and the managed hosts' constant factor

## Peak memory was every page's content stream, held to the end

A Go copy of the pipeline (`runtime.MemStats` sampled every 20 ms, a heap
profile written at each new peak) on book/192 (1,536 pages, a 43.7 MB PDF):
Expand left 270 MB in use, Project peaked at 1.75 GB with 744 MB live after
it, and **Emit peaked at 7.4 GB**. 2.4 GB of the live heap at that peak was
one arena: `ep-pages-budget` (`kin/emitloop.kin`) appended every page's
content-stream operators to `streams`, one 32-bit cell a byte -- ~600 MB of
operators by the last page -- and the writer deflated them only after the
fonts, which need every page's glyphs first. The arena's doubling copy was
the rest. No per-page display list is retained (each page's tape is its own
arena and garbage after it), and glyph, shaping and SVG caches are small.

**Fix.** `ep-page-stream` deflates each page as it is finished and keeps its
zlib stream, its index length `pd-index-zlib` of the stream's byte count
(negative, so a page of operators is still told apart). `pd-pages-of` and the
imposed path's `pd-logical-form` copy such a page as it is. `dz-zlib` is a
function of the page's bytes alone, so the stream is the one the writer made
at the end: same file. The file order cannot change -- fonts come before the
pages -- so the pages cannot go to the writer as they finish, but the
compressed pages are ~1/15 of the operators. The test drivers also stream
the PDF's decimal text (153 MB for this book) instead of building it whole,
which in Java and C# was three copies at the end of the render.

Peak memory of the `--stage=render` driver, book/192, three interleaved
before/after repeats, min / median in MiB (`/usr/bin/time -l`; footprint is
macOS's "peak memory footprint", which counts compressed pages that resident
size does not -- the 7.5 GB of D1228 was footprint-sized):

| host | footprint before | footprint after | RSS before | RSS after | CPU s before | CPU s after |
|---|---|---|---|---|---|---|
| go | 8175 / 8270 | 1954 / 2054 | 3303 / 4011 | 1807 / 1814 | 83.6 / 97.1 | 77.9 / 82.5 |
| rust | 2729 / 2845 | 1151 / 1270 | 1382 / 1535 | 1049 / 1121 | 48.6 / 49.5 | 40.1 / 44.0 |
| java | 6624 / 7475 | 3058 / 3289 | 2690 / 2940 | 1948 / 2203 | 139.2 / 145.7 | 99.3 / 117.4 |
| csharp | 3754 / 3758 | 3384 / 3387 | 1912 / 2059 | 1243 / 1396 | 78.1 / 91.9 | 74.5 / 84.1 |
| csharp, ConserveMemory | 3759 / 3759 | 1619 / 1626 | 1884 / 2083 | 1050 / 1120 | 98.9 / 111.5 | 87.3 / 103.2 |

(Java's CPU also has the C1 change below. The last row is a separate
interleaved set with the C# driver's `System.GC.ConserveMemory` below.) The inventory's own receipt
(`data/d1230/inventory-summary.json`) has the same shape: book/96's RSS 2405
-> 881 MiB in Go, 1069 -> 511 in Rust.

## The floor

What is left is the document's own tables, which SPEC 2.2 keeps for the whole
projection because every round reads them. Live in Go after Project (744 MB):
the computed-text table's rows (`styleshare`/`substitute`, 287 MB: 128 slots x
3 cells a node, and a node that shares its representative's rows still gets a
copy of them), the used lengths (`usedlen`, 148 MB), the text pass's arenas
(~100 MB), the cascade's rows (75 MB), layout facts (73 MB), the block layout's
model (60 MB) and the DOM (~50 MB). On top of that each runtime adds its own
headroom:

- **Go** collects at twice the live heap (GOGC=100), so Project's transient
  arenas take the heap to ~1.8 GB; that, not Emit, is now the peak.
- **Rust** has no collector: ~1.1 GB is the live tables plus `Vec` doubling.
- **Java** holds 1.2 GB live after Project (its `int[]` arenas double where
  Go's grow by 1.25 past 256 elements, so slack is larger) and G1 sizes the
  heap at ~2.5x that.
- **C#**'s resident size fell by a third, but its footprint was the
  workstation GC's committed heap, which it kept: 3.4 GB. With
  `System.GC.ConserveMemory` 7 (the C# driver's `runtimeconfig.template.json`
  now sets it) the GC compacts instead and the footprint is 1.6 GB, at the
  same CPU (`data/d1230/csharp-conserve-variants.txt`: css-flexbox-1 760 ->
  330 MB, selectors-4 350 -> 275, book/24 397 -> 285, small/0 71 -> 66; CPU
  within noise).

The next levers, both kin-level and neither cheap: rows shared by reference
rather than copied in the computed-text table (~280 MB at this size), and the
file assembled as bytes rather than 32-bit cells (the 43.7 MB PDF is 175 MB of
cells before it is copied to the returned bytes).

## Java and C#: warm-up, not steady state

css-flexbox-1, one fresh process per render versus repeated renders in one
process (one engine each, so caches start cold every time):

| | one-shot CPU s | main thread, render 1 | renders 2-6 |
|---|---|---|---|
| go | 8.3 | -- | -- |
| rust | 4.7 | -- | -- |
| java (C2, default) | 58 | 18.9 s | 11.5, 9.7, 9.3, 9.1, 8.8 s |
| java C1 only | 12-14 | 10.5 s | 9.3, 9.0, 9.1 s |
| csharp | 16-19 | 16.3 s | 7.3, 7.3, 5.9, 6.2, 6.2 s |

(one-shot rows from the same minute at load ~9; the in-process rows are wall
or main-thread CPU.) A tiny document costs 0.6 s in Java and 0.5 s in C#
against 0.1 s, so start-up is not it either. **The constant factor is the JIT
compiling a very large generated program once per process.** JFR on the
one-shot Java render: 8,167 methods compiled, 497 of them OSR, **46 s of
compiler-thread time** against a 22 s wall clock; the main thread's first
render runs on interpreted and C1 code while C2 catches up. And C2 buys
nothing here at steady state: C1-only code renders the warm document in the
same ~9 s. C# is the same shape with tiered compilation: ~10 s of the first
render is tier-0 code and rejitting, after which it is within ~1.3x of Rust.

Looked for and not found in the emitted Java/C#: boxing (no `Integer` or
collections in hot code -- every arena is an `int[]`), string handling in hot
paths (`Bytes` views copy, but only resolve-time code takes them), and
per-call allocation beyond `new-cells` (which in Java/C# allocates a 16-int
array even when nothing is pushed; Go allocates on first push). Steady-state
Java samples are spread thin: `cellsAt` 12%, `cellsPush` 7% (inlined; the
explicit bounds check plus the JVM's own), then `pa-group-marks` 5% and a
long tail -- the same functions Go spends its time in.

**Fix (the drivers' JVM, kin/scripts/driver):** `render-java` and
`driver-java` run with `-XX:TieredStopAtLevel=1`. Interleaved, two repeats,
CPU s min / mean, same bytes:

| input | java default | java C1 | C1 + SerialGC | csharp default | TieredPGO=0 | TieredCompilation=0 |
|---|---|---|---|---|---|---|
| css-flexbox-1 | 42.8 / 48.5 | 14.5 / 16.7 | 13.5 / 15.2 | 15.2 / 18.1 | 15.4 / 16.1 | 11.4 / 12.2 |
| selectors-4 | 28.3 / 31.4 | 10.5 / 12.5 | 11.9 / 12.9 | 15.4 / 17.6 | 11.3 / 13.6 | 13.4 / 13.8 |
| css-images-4 | 38.8 / 45.4 | 9.9 / 11.3 | 9.5 / 11.3 | 14.6 / 16.8 | 9.5 / 11.6 | 8.6 / 10.3 |
| small/0 | 2.1 / 2.5 | 1.3 / 1.5 | 1.3 / 1.5 | 0.8 / 1.0 | 0.6 / 0.7 | 1.6 / 2.0 |
| book/24 | 47.0 / 54.4 | 16.8 / 18.0 | 15.2 / 17.1 | 15.3 / 18.2 | 20.4 / 22.1 | 17.0 / 20.3 |
| book/192 (one run) | 160.2 | 133.8 | 128.1 | 114.2 | 179.9 | -- |

C1 is ~3x less CPU on every spec document and still ahead on the longest
book. With the committed drivers, css-flexbox-1, three interleaved repeats
against HEAD's, CPU s min / median: Java 45.2 / 56.1 -> 15.6 / 17.5; Go
7.9 / 8.3 -> 7.2 / 8.2, Rust 4.9 / 5.0 -> 4.3 / 5.1 and C# 19.5 / 19.7 ->
16.7 / 18.3 unchanged within noise. SerialGC lowered footprint on the spec documents but raised it on
book/192 (4.2 vs 3.8 GB), so it is not taken. **C#'s JIT is left as it is**: no
tiering knob wins across the inputs -- TieredCompilation=0 doubles a small
document and TieredPGO=0 loses badly on the books (book/192 180 s against
114 s). (Its GC setting is the memory section's.)

## What is left, and whether it is inherent

- **Java one-shot**: ~1.5-2x Go's CPU with C1 (css-flexbox-1 12-14 s against
  8 s at the same load). The rest is C1's compile of the same large program
  per process and code ~1.5-2x slower than Go's at steady state. Inherent to a
  JIT in a one-shot process; an embedder rendering many documents in one JVM
  sees the steady state (and may prefer C2 there). AOT -- GraalVM
  `native-image`, or a JDK 25 AOT cache once it stores compiled code -- is
  what would remove it; a JDK 25 AOT cache (class loading and profiles only)
  measured 37 s CPU against 33-58 s default, not worth a build step.
- **C# one-shot**: ~2x Go, all of it tiering. ReadyToRun or NativeAOT would
  remove it; neither runtime pack is on this machine, and both change how the
  package is built, so not cheap.
- **Steady state**: Java ~2x Rust, C# ~1.3x. That is managed arrays with two
  bounds checks per cell access and 2x growth -- the arena representation the
  four hosts share. The codegen is already primitive-only; there is no cheap
  codegen change, so none was made in ~/Projects/@3sln/kin.

## The guards

- `test-a-page-deflated-as-made-is-the-same-file` (`kin/pdfdltest.kin`): two
  pages written as operators the writer deflates and as zlib streams made in
  advance are the same file, whether or not the writer would deflate.
- `test-a-finished-page-is-held-deflated` (`kin/emitlooptest.kin`):
  `ep-page-stream` holds exactly the zlib stream of the shift and operators,
  under an eighth of their size, with the index saying where and that it is
  deflated.
- The imposed path (`pd-logical-form`) is held by `kin/scripts/imposition-proof`.

Mutation receipts: `data/d1230/mutations.json` (6 mutants, all RED).
