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

## Second pass on PNG replay (D1825 and D1826)

### Where the work goes

For the ordinary text commands on ledger page 989, adding both device
phases produced 2,765 keys for 2,865 glyphs. Book 96 page 385 had 2,535
keys for 2,629 glyphs. These counts agree with the poor reuse on book 24
above. The outlines also contain many very short segments. On the ledger
a single page can have over a million edges. The order in which the
converter sees them matters because a band cut changes how it rounds
the intersections. This pass keeps the entire run in one fill.

* For a dense row the converter buckets new events by subpixel y. Edges
  already present at the top have their own buckets by first column.
  A prefix scan of the furthest column reached gives the clusters,
  including the horizontal edges that connect adjacent groups. Each
  bucket is a reversed list. Scattering backwards restores the original
  tie order. The rightmost cluster occupies the first slice of the event
  array, so the left-to-right walk can recycle each finished slice as
  scratch. Sparse rows still use the smaller column index.
* One or two active edges can be carried in local variables. Compare both
  ends of a band to detect a crossing, preserve order on coincident edges
  and compute the actual winding changes for either rule. A crossing or
  third edge hands the live records to the general sweep at the same y.
  Both paths use the original area integral and carry across columns.
* At unit scale with translation only, the glyph mapping reduces to
  signed division by four with ties away from zero. Keep the original
  clamp. Solid paths without a clip resolve their colour once and use
  coverage directly in place of a row of opaque clip samples. Ordinary
  nearest-neighbour RGB8 images can read their three bytes and optional
  alpha directly after the decoder has checked both inflated lengths.
  Palettes, tints, other depths, tape words and interpolation keep the
  general sampler.
* Reserve the filter output row at once and write residuals by index.
  Sub and Up read only their respective neighbours. Copy chunk payloads
  in bulk and generate the CRC lookup table from the byte recurrence for
  long chunks. The scoring rule, ties, deflate implementation and stream
  boundaries are unchanged.

### Measurement protocol

The baseline is 46c8cabb4 (D1822). Use the same generation, page selection,
medium and 96 dpi capture described above. Go and Rust read the same
uncompressed windows. Each executable runs the stock page job for the
selected page, or the stock executor with eight workers for the first
eight pages in that window. Process timing includes input loading and
a rolling checksum of the encoded bytes. Five adjacent pairs alternate
order. CPU sums child user and system time, wall uses a monotonic clock,
and Darwin `/usr/bin/time -l` supplies retired instructions. Minima are
independent for each metric. Go pprof and Darwin `sample` runs are
separate from timing. Rust inlines several loops into the page job, so
its top-of-stack counts cannot isolate the entire cost of PNG encoding.

### Results

[Five-pair measurements](data/d1825/replay.tsv) use B for the baseline
and F for the second pass. A nonnegative index selects one zero-based
page in a window. A negative index requests that many pages from its
start. Checksums and lengths agree across both builds and both hosts.
CPU is ms per selected page, instructions are billions per page and
wall is ms for the entire eight-page batch at eight threads.

| Input | dpi | Go CPU | Rust CPU | Go instructions | Rust instructions | Go wall ×8 | Rust wall ×8 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Ledger | 96 | 366 → 284 | 226 → 199 | 4.00 → 3.08 | 2.41 → 1.99 | 1007 → 756 | 524 → 443 |
| Ledger | 150 | 457 → 376 | 284 → 251 | 5.04 → 4.30 | 3.07 → 2.66 | 991 → 824 | 720 → 650 |
| Ledger | 300 | 998 → 854 | 648 → 617 | 11.24 → 9.92 | 7.06 → 6.32 | 2197 → 1976 | 1317 → 1189 |
| Book 24 | 96 | 249 → 203 | 154 → 124 | 2.77 → 2.09 | 1.67 → 1.35 | 418 → 361 | 215 → 176 |
| Book 96 | 96 | 239 → 183 | 142 → 123 | 2.65 → 2.01 | 1.60 → 1.30 | 635 → 592 | 246 → 193 |
| 240 cards | 96 | 845 → 626 | 581 → 441 | 9.55 → 6.86 | 6.28 → 4.40 | 1280 → 948 | 788 → 593 |

The 3× goal remains open. The second pass improves text page CPU at
96 dpi by 1.23–1.31× on Go and 1.14–1.24× on Rust. Even against the
earlier pre-D1821 times above, the ledger improves by about 2.55× on
Go and 1.85× on Rust. That comparison spans two sessions.

[Profiles](data/d1825/profile.txt) give the following inclusive shares
of Go CPU samples. A higher share can reflect time saved elsewhere.
The last column includes the scanlines, deflate and chunks.

| Input | Coverage | Text setup | Source over | Scanlines | Deflate | All PNG encoding |
|---|---:|---:|---:|---:|---:|---:|
| Ledger 96 | 51 → 47% | 6 → 6% | 3 → 3% | 10 → 11% | 11 → 15% | 26 → 26% |
| Ledger 150 | 32 → 26% | 8 → 7% | 3 → 7% | 19 → 20% | 20 → 24% | 46 → 45% |
| Ledger 300 | 12 → 14% | 3 → 3% | 3 → 5% | 36 → 33% | 30 → 39% | 73 → 73% |
| Book 24 | 45 → 39% | 9 → 4% | 1 → 9% | 7 → 10% | 20 → 22% | 32 → 32% |
| Book 96 | 40 → 44% | 9 → 4% | 1 → 4% | 6 → 10% | 15 → 22% | 27 → 32% |
| Cards | 4 → 5% | 1 → <1% | 2 → 5% | 5 → 5% | 6 → 7% | 11 → 12% |

The general picture reader on cards fell from 32% to 6% in Go.
Picture replay including decode, coordinate transforms, clipping and
compositing still took 59%. In Rust the two leading card symbols
`fr_pixel` and `pr_sample_at` fell from 279 and 191 top-of-stack
samples to 57 and 5. Picture replay and inflate led after the change.
At ledger 96 the leading Rust symbol remained `ra_row_in` (463 → 369
samples, with another 233 in the newly separate `ra_bands`). At
300 dpi `pn_encode` led after the change with 812 samples. The old
build inlined much of the encoder into `ef_raster_job`.

### D1826 regression check

The [engine probe](../../kin/scripts/raster-work.go) counts updates to
the general live list in the gate's private serial Go build. One pair
of overlapping stems in column zero needs that list. The remaining
stems each have two live edges. All sides are split into 32 segments.
Every column's coverage is checked against its analytic union width.
At 16 and 144 additional stems the clean path does 32 updates in both
cases. Sending every pair to the general sweep gives 544 and 4,640
updates (8.53×), failing the 3× bound. A scratch comparison against
the old converter also matched 128,000 seeded rows and 2,000 denser
rows across both fill rules, including reverse traversal.

A second compiling mutant read the Sub predictor three bytes back
instead of four. It failed 16 of 328 PNG checks. Both mutations were
verified in generated Go after emission with a missing stamp.

### Five complete passes at 96 dpi

[Full measurements](data/d1825/full.tsv) cover all 2,947 pages in
370 batches per pass. Each batch replays up to eight pages through
the eight-worker executor. For this file the window column gives the
one-based first page of the batch. Alternate the build order between
adjacent batches and reverse it each pass. Sum each metric across the
entire pass before taking its minimum over five passes. CPU (ms) and
instructions (billions) are divided by page count. Wall (s) covers the
entire document including batch startup, excluding capture and unpacking
the scratch windows. Checksums and lengths agreed in all 7,400
observations, spanning 58,940 page replays.

| Input | Pages | Go CPU | Rust CPU | Go instructions | Rust instructions | Go wall | Rust wall |
|---|---:|---:|---:|---:|---:|---:|---:|
| Ledger | 1977 | 344 → 267 | 213 → 180 | 4.03 → 3.09 | 2.44 → 2.01 | 145.0 → 109.8 | 81.4 → 68.0 |
| Book 24 | 192 | 219 → 166 | 134 → 112 | 2.49 → 1.88 | 1.51 → 1.23 | 8.4 → 6.4 | 4.8 → 4.2 |
| Book 96 | 768 | 216 → 165 | 132 → 110 | 2.50 → 1.88 | 1.51 → 1.23 | 34.3 → 25.9 | 19.1 → 16.5 |
| 240 cards | 10 | 770 → 574 | 530 → 400 | 9.42 → 6.74 | 6.23 → 4.35 | 2.1 → 1.6 | 1.4 → 1.0 |

### Byte identity on the second pass

Using the same Go comparison as D1821, fresh before and after runs
both matched the [existing manifest](data/d1821/png-sha256.txt)
byte for byte. Its SHA-256 is
`8ef9c9ece7f90536cfb3e6d0d9ea6e613128f0d226c694db1ddca0b074aa3ce7`.
The 1,527 tracked inputs yielded 4,034 pages from 1,519 documents and
eight identical errors. The separate raster tape comparison matched
3,039 renders and 15 failures. [Run 51299834292](https://github.com/3sln/nome/actions/runs/51299834292)
passed the [four-host PDF inventory](data/d1825/inventory-summary.json)
against 46c8cabb4 with 1,834 identical inputs and no host disagreements.
