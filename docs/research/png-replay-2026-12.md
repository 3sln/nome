# B27 · PNG replay on text and filtered pages

D1821 and D1822 follow the [page index measurements](page-index-spike-2026-12.md).
The unit of work is the page job from D1714, including PNG encoding. It starts
after layout and after lowering filter islands into the picture table. A filter
benchmark measured here therefore includes decoding and sampling those
pictures. End-to-end HTML rendering also pays for producing them.

## What repeats

On the 97th page of book 24, the 2,665 glyphs in ordinary type-2 commands
had 161 distinct (face, size, glyph) keys. Adding x phase at 96 dpi gave
1,544 keys and adding y phase gave 2,515. Even a perfect page bitmap cache
would miss 94% of the time. Painting glyphs separately also changes the
nonzero fill of overlapping contours and can change the rounding of bands
where adjacent letters share a pixel column.

* [rasterdl](../../kin/rasterdl.kin) keeps the scaled **user-space outline**
  before translation. A walk frame owns 1,024 direct-mapped slots and up
  to 262,144 cells of records. The face table is constant for that frame.
  Compare the full key on every hit. A collision replaces a slot, and an
  outline that would overflow the store goes directly to the run. The glyph
  origin is still added before the original device rounding and clamping.
  A run still produces one path. Its edge, sweep and row scratch can serve
  the next vector after resetting their lengths. No state crosses page jobs.
* For a normal opaque rectangle without a clip or gradient, a fully covered
  pixel takes the source directly. Its fractional border still uses the
  D1713 area product and source-over. Dirty bounds and charges stay the same.
* [raster](../../kin/raster.kin) scatters the sweep index directly to its
  sorted positions. For dense clusters, group the entering edges by the top
  five bits of subpixel y, then sort each group by the same (y, edge number)
  order. Keep the general sorter for very large sets. A lone edge until the
  next event needs no live list. Two ordered opposing edges starting at zero
  winding under nonzero fill need only their signed boundaries. A boundary
  inside one column uses the rounded trapezoid and one carry. The fallback
  handles crossings, wider spans and general winding.
* [png](../../kin/png.kin) reserves the raw stream, copies spans of opaque
  and transparent-black pixels directly, swaps scanline buffers, and scores
  all five filters in one neighbourhood walk. Equal neighbours give zero
  residual except for None. Strict improvements in numeric filter order
  retain the old tie rule. None can copy the row and Up needs just a
  subtraction. The deflate stream, settings and search order are unchanged.

## Measurement method

Apple M1 Pro, macOS. Generate the single-table report with
`python3 bench/stress/financial.py --pages 2000`, both books with
`python3 kin/scripts/benchbook.py` and chapter counts 24 and 96, and
`cards.html` with [the D1689 generator](data/d1689/perf-gen.py). The Go
capture used the 40,800 by 52,800 LU medium and resolved the books' bold
face from test/fonts. A scratch raster job saved the shared tape window,
spans, faces and picture arenas. It replaced output with a placeholder
during capture only. This produced 1,977, 192, 768 and 10 pages respectively.

Use the same inputs in both hosts. Replay page 989 of the ledger, pages
97 and 385 of the books and page 6 of the cards, one-based. The higher-DPI
ledger runs scale the captured viewport with ceiling division from 96 dpi.
A separate eight-worker run uses the first eight pages of the captured
window through the stock raster executor at each measured dpi. These are sampled
replay costs, not a timing extrapolation to the entire document.

## Replay results

Baseline c4c0105bc. Compile the generated Go modules with the stock host
and `go build -trimpath`, and Rust with the driver's release flags
`-C opt-level=3 -C codegen-units=1`. Use five adjacent pairs, alternating
which build runs first. Minima below include process startup, reading the
local window, replay and a rolling checksum over the result. CPU is child
user plus system from getrusage. Instructions are retired instructions from
Darwin `/usr/bin/time -l`. Times are ms and instructions are billions,
before → after. The eight-worker wall column is the **whole batch of eight**
in ms under load. [All observations](data/d1821/replay.tsv) use B for
baseline, F for final and page index −1 for the batch. Each pair agreed on
the checksum, including across hosts.

| Input | dpi | Go CPU | Rust CPU | Go instructions | Rust instructions | Go wall ×8 | Rust wall ×8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Ledger | 96 | 723 → 363 | 368 → 216 | 7.94 → 4.01 | 3.90 → 2.41 | 2010 → 936 | 807 → 495 |
| Ledger | 150 | 1049 → 458 | 521 → 277 | 12.16 → 5.04 | 5.88 → 3.08 | 1633 → 718 | 733 → 401 |
| Ledger | 300 | 2784 → 963 | 1435 → 660 | 34.65 → 11.22 | 16.73 → 7.07 | 4593 → 1574 | 2067 → 995 |
| Book 24 | 96 | 485 → 245 | 234 → 149 | 5.37 → 2.77 | 2.59 → 1.67 | 1190 → 546 | 544 → 287 |
| Book 96 | 96 | 493 → 257 | 240 → 151 | 5.20 → 2.66 | 2.51 → 1.60 | 2062 → 924 | 729 → 450 |
| 240 cards | 96 | 1067 → 856 | 659 → 571 | 12.01 → 9.59 | 7.21 → 6.30 | 3386 → 2800 | 2006 → 1755 |

The 96 dpi target of 3× was missed. Text pages improved by 1.92–1.99×
in Go and 1.57–1.70× in Rust. The largest gain was at 300 dpi on the ledger
(2.89× Go and 2.17× Rust). The cards benefited less.

### Profiles

[Selected symbols](data/d1821/profile.txt) from Go CPU pprof and macOS
`sample` at 1 ms on the Rust executable. Go percentages are inclusive and
can overlap. Rust counts are top-of-stack samples, with some work inlined
into the page job. The profiles are separate runs from the timings.

| Go CPU share | Coverage row | PNG scanlines | Deflate | Source-over dispatch |
|---|---:|---:|---:|---:|
| Ledger 96 | 34 → 45% | 22 → 11% | 5 → 11% | 7 → 3% |
| Ledger 150 | 14 → 24% | 42 → 22% | 8 → 22% | 12 → 4% |
| Ledger 300 | 4 → 7% | 60 → 38% | 11 → 25% | 8 → 1% |
| Book 24 | 40 → 47% | 19 → 7% | 8 → 17% | 3 → 9% |
| Book 96 | 37 → 36% | 20 → 6% | 7 → 18% | 5 → 11% |
| Cards | 6 → 4% | 16 → 5% | 4 → 5% | 6 → 7% |

Coverage is still the largest cost at text sizes. In Rust, the ledger's
`ra_row_in` alone was 36% before and 39% after at 96 dpi. The old
`pn_cost` took 18% at 96 dpi and 42% at 300 dpi and leaves the encode path
entirely. On books, Go's device-edge preparation took 10–11%, with the
replacement text path at 4–5%. On cards, Go's picture replay took 49 → 63%
and Rust's `fr_pixel` alone took 13 → 18%. A future pass could specialize
the common 8-bit picture sampling path and investigate the remaining
multi-edge band work.

## D1822 work bound

`bb engine D1822` instruments `GyTruetype` in its private Go module after
other jobs. The serial [fixture](../../kin/scripts/raster-work.go) paints
overlapping digits across two faces, two sizes and varying fractional
origins. It compares every channel to an independently expanded command
64 path from `sr-edges`, checks for visible ink, and counts only the
ordinary glyph replay. Eight lines and 32 lines both convert 12 outlines.
A cache bypass converts 48 and 192 and fails at 4× against a 2× ceiling.
The counter stays outside production code.

A second compiling mutant reversed Paeth's improvement comparison.
It failed 23 checks in `bb png` (305/328). Both mutants were emitted from
a missing stamp and verified in the generated Go before running their
checks. A separate differential probe compared the old and new sweeps on
7,000 rows of seeded short segments, including reverse traversal, both
fill rules and paths spanning a large height. All agreed.

## Tracked PNG comparison

Compare c6e1a7e70 with the rebased change. Run the stock Go engine with output-format png and raster-dpi 96, the
same medium as above, base https://example.org/d/ and resolver root
test/acceptance for that subtree, test elsewhere. Walk every tracked
`test/*.html` path recursively in Git order. For each document record
its path, number of PNG signatures, SHA-256 of the entire output stream
and render error. The [manifest](data/d1821/png-sha256.txt) compared equal
byte for byte before and after. Both runs produced 4,034 pages from 1,519
documents and the same errors on the remaining eight. This covers all
1,527 tracked HTML inputs, including the extra input since D1713.

The [remote inventory](data/d1821/inventory-summary.json) in
[run 51279682067](https://github.com/3sln/nome/actions/runs/51279682067)
found all 1,834 PDF inputs byte-identical and agreement among the four
hosts. The separate `raster-plugin --identity` check found 3,039 matching
renders and 15 matching failures across PNG and PDF.

## All pages

As a cross-check, run one additional [complete pass](data/d1821/full.tsv)
at 96 dpi per host and build. Alternate the order of builds between
eight-page batches. Execute the last partial batch one page at a time.
All 2,947 pages went through each build. Checksums agreed for every batch.
CPU is total user plus system divided by pages. Wall time sums the actual
process times with the eight-worker executor, including batch startup.
These totals are single observations under load, distinct from the five
paired runs above.

| Document | Pages | Go CPU ms/page | Rust CPU ms/page | Go wall s | Rust wall s |
|---|---:|---:|---:|---:|---:|
| Ledger | 1,977 | 729 → 348 | 355 → 218 | 492.8 → 219.5 | 207.8 → 118.1 |
| Book 24 | 192 | 449 → 217 | 213 → 135 | 25.7 → 11.5 | 10.2 → 5.5 |
| Book 96 | 768 | 455 → 221 | 217 → 136 | 113.1 → 52.0 | 45.0 → 26.1 |
| 240 cards | 10 | 1001 → 812 | 620 → 536 | 5.4 → 4.0 | 2.6 → 2.8 |
