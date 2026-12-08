# Performance checkpoint 6 (B21, 2026-12-01)

Checkpoint 6 covers the 24 commits from D1403 (`123f7de7`, checkpoint 5's
last slice, [perf-checkpoint-2026-11b.md §10](perf-checkpoint-2026-11b.md#10-slice-5-d1403))
to main D1425 (`6fbcc485`): D1402 and D1404–D1425. It measures them on
checkpoint 5's workloads plus D1403's filter set and a column-flex book. It
attributes each regression above about 1%, and profiles the column book that
D1414 made about 50% slower.

**Result.** No standard workload regressed by more than 2% in either host.
Every regression above 1% is either spread across several commits with no
step above 0.5%, or is garbage-collector timing. The one large regression is
the column book (+50%). It comes from D1414: once the column honours its
chapter breaks, the projection needs six layouts of the document instead of
four. That cost is inherent to the feature in the current layout loop. The
avoidable cost on that book is older (D1298): every page lays out every
remaining column item with no bound. That code is in `kin/blocklayout.kin`,
where D1424 (flex leftovers) was working while this was measured, so it measures
the fix and does not land it (§5). D1427 changes no code.

## 1. Method

The method is checkpoint 5's, unchanged (§1 there):

- **Builds.** Two `kin/scripts/driver build` trees. The frozen D1403 tree
  was built from a detached checkout with `kin/scripts/emit` stubbed to
  `exit 0`, so its committed `gen/` is what is built. The HEAD tree is
  main D1425.
- **Runs.** `bench/path10x/native.sh` batch harnesses and
  `bench/path10x/compare.py`, native arms only (Go and Rust). Chrome was not
  rerun. Each workload gets one warm-up and three alternating rounds, and the
  table reports median retired instructions (`/usr/bin/time -l`). The
  1-minute load was 10–20 throughout, so CPU cells are secondary.
- **Workloads.** mixed (200), invoices (100), chromediff (73), books 12, 48
  and 192, realistic 12 and 48, D1403's 40 filter documents
  (`docs/research/data/d1403/filterset.py`), and one new one:
  - `colbook12` is book12 with the body's content wrapped in
    `<div style="display:flex;flex-direction:column">`. It is D1414's
    suspect.
  - `colbook12auto` is the same book with `h1 { break-before: auto }`.
- **Bisection.** For each commit that changes a Go file, a Go `smalldocsgo`
  harness built from that commit's committed `gen/go` and `host/go`.
  Instructions are counted with `GOGC=off`, which reproduces to about
  0.2–0.6% (default GC moved mixed by ±2%). For the two Rust-only rows,
  Rust `smalldocs` harnesses were built at eleven commits with the driver's
  release flags. The same Rust binary moves up to about 0.7% between
  sittings.

## 2. Checkpoint 6: D1403 → D1425

| Workload | Pages | Go instr (G) | Go pages/s | Rust instr (G) | Rust pages/s |
|---|---:|---:|---:|---:|---:|
| mixed | 208 | 20.766→20.916 (+0.7%) | 100→100 | 12.268→12.411 (+1.2%) | 157→161 |
| invoices | 108 | 13.840→13.927 (+0.6%) | 81→77 | 8.004→8.144 (+1.8%) | 132→129 |
| chromediff | 93 | 20.974→21.000 (+0.1%) | 43→42 | 12.931→12.989 (+0.5%) | 63→63 |
| book12 | 96 | 8.184→8.169 (−0.2%) | 118→114 | 4.809→4.820 (+0.2%) | 198→192 |
| book48 | 384 | 32.424→32.268 (−0.5%) | 107→118 | 19.026→18.925 (−0.5%) | 192→204 |
| book192 | 1536 | 135.953→139.066 (+2.3%)* | 97→86 | 79.368→79.112 (−0.3%) | 167→169 |
| realistic12 | 101 | 15.655→15.710 (+0.4%) | 67→67 | 9.067→9.134 (+0.7%) | 114→116 |
| realistic48 | 394 | 62.883→64.270 (+2.2%)* | 64→57 | 36.994→36.907 (−0.2%) | 105→111 |
| filters | 40 | 22.462→22.799 (+1.5%)* | 18→18 | 13.767→13.849 (+0.6%) | 31→32 |
| colbook12 | 92→96 | 61.261→92.708 (+51.3%) | 18→13 | 33.009→49.405 (+49.7%) | 35→28 |

\* These are garbage-collector timing, not work:

| Workload (Go, `GOGC=off`) | D1403 → HEAD |
|---|---|
| book192 (one run each) | 134.757 → 134.012 G (−0.6%) |
| realistic48 (one run each) | 64.479 → 64.756 G (+0.4%) |
| filters (per-commit bisection) | 24.952 → 24.786 G (−0.7%) |

Rust, which has no collector, agrees on all three rows.

Page counts are the same except the column book. Its 92 → 96 pages is D1414
honouring its twelve chapter breaks. Byte totals differ by design: D1408
writes colour bytes differently on every workload, and D1420 moved one
chromediff label. Raw numbers are in
[data/d1427/perf.txt](data/d1427/perf.txt).

## 3. Attribution

### 3.1 Books, chromediff, filters: no step

Go `GOGC=off`, per commit ([data/d1427/bisect.txt](data/d1427/bisect.txt)):

- book12 stays within 8.274–8.294 G across all 17 builds.
- book48 stays within 32.34–32.75 G. That is run-to-run spread, and it does
  not track any commit.
- chromediff stays within 21.40–21.63 G, and filters within 24.76–24.96 G.

### 3.2 Small documents: +0.3–0.9% Go, +1.2–1.8% Rust, spread

Go, `GOGC=off`:

| Commit | mixed (G) | invoices (G) |
|---|---:|---:|
| 123f7de7 (D1403) | 21.722 | 14.371 |
| 606dac14 (D1402) | 21.681 | 14.450 |
| e934cdff (D1409) | 21.748 | 14.525 |
| 32300010 (D1407) | 21.813 | 14.477 |
| c89ca6c1 (D1412) | 21.860 | 14.475 |
| 1bf2d70a (D1421) | 21.776 | 14.495 |

Rust ([data/d1427/rust-bisect.txt](data/d1427/rust-bisect.txt)):

| Commit | invoices (G) | mixed (G) |
|---|---:|---:|
| 123f7de7 (D1403) | 8.014 / 8.018 | 12.321 / 12.253 |
| 606dac14 (D1402) | 8.007 / 8.070 | 12.253 / 12.171 |
| e934cdff (D1409) | 8.035 / 8.091 | 12.327 / 12.372 |
| 0dd7db07 (D1410) | 8.087 | 12.324 |
| 32300010 (D1407) | 8.074 | 12.345 |
| 3dd5f1f9 (D1413) | 8.063 / 8.093 | 12.432 / 12.392 |
| c89ca6c1 (D1412) | 8.124 | 12.448 |
| 7aa09cdc (D1415) | 8.121 | 12.433 |
| 9a4c08b0 (D1414) | 8.102 / 8.140 | 12.480 / 12.430 |
| 6fbcc485 (D1425) | 8.132 / 8.189 | 12.429 / 12.387 |

- **No single commit is a step above 0.5%** in either host. The growth is
  +0.2–0.4% at a time across D1409 (feImage, BackgroundImage), D1407
  (registered lengths, flex struts, subgrid rows), D1413 (`shape()`) and
  D1412 (binding insets, `-nome-pdf-role`).
- **Each step is a per-document or per-box feature check.** None of them
  walks the document inside a per-paragraph loop the way D1371's did.
- **A Go pprof diff of invoices** (three `GOGC=off` profiles each side) is
  flat: no function moves by more than 0.1 s out of 3.9 s.
- **Verdict:** inherent. This is the per-feature cost checkpoint 5 also
  found (+0.3–0.7% per group of commits). It stays below that checkpoint's
  3% bar, and no single check is worth hoisting yet.

### 3.3 The column book: D1414, +51% Go and +50% Rust

| Build (Go, `GOGC=off`) | colbook12 (G) | colbook12auto (G) |
|---|---:|---:|
| 3dd5f1f9 (D1414's parent) | 61.198 (92 pages) | 61.138 |
| 9a4c08b0 (D1414) | 92.693 (96 pages) | 61.161 |
| 6fbcc485 (HEAD) | 92.541 (96 pages) | 61.008 |

- **The whole step is D1414's,** and only on the column book whose breaks
  it now honours. With the chapter breaks set to `auto`, D1414 costs
  +0.04%. So the forced-break scans D1414 bounded to the room
  (`bl-col-forced`, `bl-col-any-inner`, `bl-inner-forced`) cost nothing
  measurable.
- **Where the time goes.** A Go pprof of HEAD puts 80% of the column book
  under `bl-flex-col` → `bl-isolated`: laying out the column's items.
- **The projection's own counters explain the step.** The figures below
  come from `Projection.Rounds`, plus a print of each round's settle status
  in a scratch build:

  | Book | Rounds | Layouts of the document | Pages |
  |---|---:|---:|---:|
  | D1414's parent | 4 | 4 | 92 |
  | D1414 | 7 | 6 (the seventh round is the free settled one) | 96 |

  The cost per layout is the same: 15.3 G before and 15.45 G after. So
  6/4 = 1.5×, which is the regression.
- **Why there are more layouts.** The extra rounds are the `.aside` floats'
  bands settling. With chapter breaks the column paginates like the plain
  book, and book12 itself also needs exactly these six layouts (bands 492,
  426, 420, 420, 432, 432). The plain book pays little for them, because
  D1347's segment reuse replays its unchanged sections (296 laid,
  280 reused). The column book reuses nothing: `rd-segment-plan` plans no
  segments inside a flex container, so each round lays out the whole
  column again.
- **Verdict:** inherent to D1414. The feature makes this document a
  chaptered book, and a chaptered book with floats takes six rounds to
  settle. Getting the rounds back would need segment reuse inside a flex
  column, which BA10's break-in-layout design would bring.

## 4. What else re-walks: the column's items, every page

Before D1414, colbook12auto already cost 61 G for 92 pages. book12 costs
8.2 G for 96 pages, so the column version is 7.5× the plain book. This is
D1298's design:

- `bl-flex-col` lays out **every remaining item** with no bound
  (`bl-isolated` … `(lu-none)`) on **every page**. Then `bl-col-split` cuts
  the column at the room and drops the rows past it.
- Here each item is a chapter of about 8 pages. So every page lays out at
  least the rest of its chapter, plus every later chapter.

An ablation, in a scratch Go build only and not landed, stopped the item
loop once the laid items' block sizes passed twice the room. It applied only
to a bounded, non-reversed, non-wrapping column. On colbook12:

| Build | Instructions (G) |
|---|---:|
| HEAD | 92.81 |
| Ablation | 68.05 (−27%) |

The page count was the same (96) and so was the byte total (812,171).

The remaining cost is the current chapter. It is laid out unbounded and
then split, on each of its eight pages, so the work grows with item size
times pages. Laying an item out against the room instead of without a bound
is a deeper change: the split already re-lays the cut item against the room
(`bl-col-split`).

**Landed since as D1429 (§7).** The bounded loop belongs in `bl-flex-col`, in
`kin/blocklayout.kin`. D1424 (flex leftovers) was working in that area in
parallel, and this checkpoint was told to stay out of it. For the bounded
loop to give the same bytes, it must be skipped when any of these holds:

- the column has a definite or clamped (`min-height`/`max-height`) main size
  (`bl-flex-auto-main`);
- an item can grow or shrink;
- the column wraps, is reversed, or is a continuation that slices
  (`crev`, `wsplit`, `wbig`).

Two readers must also see only the rows above the room:

- `bl-col-forced` and `bl-col-any-inner` already read only those rows;
- `bl-col-split`'s whole-item test.

The fragments of the items it skips would simply not exist, so frame
numbering must not leak into the output. The four-host inventory has to
prove that.

## 5. Fixes

None landed. Every regression above 1% on the standard workloads was GC
noise or spread across commits (§3.1–3.2). The column book's step is
inherent (§3.3). Its avoidable part predates this window and sits in a file
another worker is changing (§4). D1427 is this note, its data and the
ROADMAP rows. No code changed, so no byte-identity inventory was needed;
the bytes are HEAD's.

## 6. What's next for B21

1. **The bounded column item loop (§4).** Done in D1429 (§7): −27% on
   colbook12 in both hosts, same bytes. Laying the cut item out against the
   room instead of without a bound was not landed (§7.4).
2. **Segment reuse inside a flex column.** It would let the column book's
   six settling rounds replay unchanged chapters as the plain book does.
   This is part of BA10 (docs/research/break-in-layout.md).
3. **Checkpoint 5 and slice 5's list, unchanged:**
   - layout's keyword memo (`lo-facts-row`, `ul-box-edge`, `lo-flex-cells`,
     about 0.5% of a book);
   - BA7;
   - BA10a–d;
   - the pattern cell on its own surface;
   - S-E codegen (kin repo).
4. **Add the column book to the checkpoint suite.** Done in D1429:
   `bench/path10x/workloads.py` builds `colbook12` and `gridbook12`. The
   grid-wrapped book cost 28× book12 (§7.3).
5. **The grid's per-page re-walk.** Done in D1431 (§8): −86% on
   gridbook12 in Go and −85% in Rust, same bytes. It now costs 4× book12.
6. **colbook12's two measures a page** lay out the whole remaining column.
   D1431's measure cap would bound them as it bounds a grid's (§8.7).

## 7. D1429: the bounded column item loop

### 7.1 What changed

`bl-flex-col` (in `kin/blocklayout.kin`) now runs its body as
`bl-flex-col-run` with a `bound` flag. When `bl-col-bounds` allows it, the
item walk stops before the first item that would start after an item ending
past the room. The walk keeps a running sum `acc`: each item's
hypothetical outer size (`bl-col-item`, which the line resolves to when
there is no free space) plus the gaps, measured from the block-start edge
and less the slice a continuation resumes from (`bl-col-yin`). Where the
run finds it cannot be sure, it answers -1. The caller then drops what it
laid out and lays the column out again with no bound.

**Conditions checked before the walk** (`bl-col-bounds`):

- the column fragments here: pages, a room, not a multicol column
  (`bl-slice-on`);
- it is not `column-reverse`, does not wrap, and is not being laid out
  again at a forced size;
- unless it is a continuation (always content-sized, D1298), its height is
  auto and its `max-height` is `none`.

**Checked during the walk** (`bl-col-rest`): every item past the cut has
non-negative block margins, and at least one is in flow. Otherwise the walk
is not cut.

**Checked after the run** (each answers -1):

- `min-height` raised the shorter sum (the whole column's might not have
  been raised);
- the last item laid out does not end past the room after all;
- the column was not cut: its first item moved the column whole, so every
  item would have been in it.

**Why the bytes are the same.** With no height of its own and no clamp, a
single-line column has no free space. No item flexes, `justify-content`
and auto margins share nothing, and each item's place is the sum of the
items before it. Every item past the cut starts at or below the end of the
last laid item, and so below the room. The forced-break scans
(`bl-col-forced`, `bl-col-any-inner`) stop at the first row starting at or
below the room, and `bl-col-split` cuts at or before the last laid row. The
column's total only grows with the skipped items, so it passes the room
either way. Cross-axis alignment, baseline and `align-content` are
per-item in a column (`ca-offset`, no shared baseline group). Line-clamp is
decided in the text pass. A nested column crossing the room is laid out
again by the split against the room left, and is then bounded itself.

### 7.2 Proof rows and mutants

The `bb engine` rows `D1429 bounded column: …` (13 rows) take their
expected answers from main at D1427. Each mutant was baked into the
generated Go:

| Mutant | Result |
|---|---|
| `bl-col-rest` ignores a negative `margin-top` | RED: the negative margin-top row |
| `min-height` clamp not checked | RED: the `min-height` row |
| `max-height` allowed | RED: the `max-height` row |
| a definite height allowed | RED: the definite-height row |
| `column-reverse` allowed | RED: the `column-reverse` row |
| the not-cut check dropped | RED: the "column not cut" row |
| wrapping allowed, with the extent and not-cut checks dropped | RED: the wrapping-continuation row |
| the fragmentation test dropped, with the not-cut check dropped | RED: 16 of 41 column documents (a `lu-none` room is negative, so every walk is cut after one item) |
| `bl-col-rest` ignores a negative `margin-bottom` | survives |
| wrapping allowed (alone) | survives: the extent and not-cut checks fall back |
| the fragmentation test dropped (alone) | survives: the not-cut check falls back |
| the extent check dropped | survives: the estimate is exact |
| the walk stops at half the room | survives, by design (it falls back): colbook12 Go 67.45 → 68.89 G |
| the slice offset ignored | survives, by design (it falls back) |

Why the survivors survive:

- **Negative `margin-bottom`.** It only moves items that start below the
  room. That half of the guard keeps the column's total growing for a
  caller that lays out a column that fits against a room. The block walk,
  table cells, flex rows and grid items never do: each lays out a child
  unbounded first, and against the room only when that layout does not fit
  (checked with a debug build).
- **The other three conditions** are guarded twice: once before the walk,
  and once by a check after it.
- **Too tight a bound** costs time, not bytes.

The `bb engine` runs used the 213 `column` checks, with the emit step
skipped. A faster Go harness ([data/d1429/mutations.txt](data/d1429/mutations.txt))
rendered 41 column documents per mutant.

### 7.3 Measurements

The method is §1's: frozen D1427 `8c9b0449` against this build, compare.py
native arms, a warm-up and three alternating rounds, median retired
instructions. The 1-minute load was 20–39 throughout
([data/d1429/perf.txt](data/d1429/perf.txt)).

| Workload | Pages | Go instr (G) | Rust instr (G) |
|---|---:|---:|---:|
| colbook12 | 96 | 92.753→67.454 (−27.3%) | 49.517→36.038 (−27.2%) |
| gridbook12 | 96 | 232.973→233.046 (+0.0%) | 123.746→123.721 (−0.0%) |
| book12 | 96 | 8.168→8.168 (−0.0%) | 4.808→4.813 (+0.1%) |
| mixed | 208 | 20.984→20.919 (−0.3%) | 12.426→12.403 (−0.2%) |
| invoices | 108 | 13.995→14.274 (+2.0%)* | 8.156→8.135 (−0.3%) |

\* Garbage-collector timing. With `GOGC=off`, twice each, invoices measured
14.487 and 14.438 G before and 14.429 and 14.422 G after (−0.3%).

colbook12 pages per median CPU-second: Go 12 → 17, Rust 25 → 37.

**gridbook12** is the same book inside one `display:grid` container. It
gives colbook12's bytes, and it costs 28× book12 in both hosts. The bounded
loop does not reach a grid. `bl-grid` very likely re-walks its items the
same way, and this is the next re-walk to measure.

**Bytes.** `kin/scripts/overflow-inventory --expect-after-identical` over
D1395's input set, four hosts, both builds: 1,507 inputs, 12,056 renders,
every PDF identical, and the hosts agree on every one
([data/d1429/inventory-summary.json](data/d1429/inventory-summary.json)). colbook12 and
gridbook12 rendered in four hosts by both builds: one PDF each, 812,171
bytes, identical.

### 7.4 Not landed: the cut item against the room

The item that crosses the room is still laid out with no bound, and then
again against the room by `bl-col-split`. On a column of chapters that is
the rest of the current chapter on every page. colbook12 still costs about
8× book12. Laying that item out only against the room needs its unbounded
size, which a bounded layout does not give:

- `bl-col-split` keeps an item whole when its hypothetical size fits.
  With `max-height`, `flex-basis` or an aspect ratio, that size is not its
  content's, so a bounded layout could break an item the column keeps whole.
- A bounded layout defers a float that crosses the room. The item then
  breaks even though its unbounded layout fits.
- The first item's slice (`bl-col-band`) and its move-whole fallback read
  the unbounded fragment.

Each case could be handled with its own guard and an unbounded fallback,
but that is a second copy of the split's decisions. It is left for BA10's
break-in-layout design, which lays items out against the room in the first
place.

## 8. D1431: the grid's sizing walk, bounded

### 8.1 Where gridbook12's cost went

gridbook12 is book12 inside one `display:grid`: 13 in-flow items, one per
row, 12 of them a chapter of about eight pages. A Go pprof of main D1429 put 90% of the run under `bl-grid` →
`bl-isolated`: the grid laying its items out. A trace of `bl-grid` in a
scratch build found 1,728 calls. That is three for each of the 96 pages in
each of the 6 layouts the projection makes (the same six as book12):

- **Two measures, with no room.** The root's walk measures `body` with no
  room before placing it, and `body`'s walk then measures the grid; when
  `body` is laid out again against the room, its walk measures the grid
  again. D1064's measure cap stops a block's measure past the room, but
  `bl-kid-cap` gives no cap to a child that establishes a formatting
  context, and a grid does. So each measure was the whole rest of the grid.
- **One layout against the room.**

Each call then laid out every item to size the rows, the rows above the
page included: `bl-grid` sizes every row over every item (`lx-sized-once`).
Where the window starts past row 0, it dropped those layouts and laid out
the window's rows again. So every page laid out the book about four
times over.

The other suspects were not the cost:

- **Track sizing per page.** Columns are sized once, before layout
  (`rd-grid-widths`); rows are sized from the items' layouts, so the cost is
  the layouts.
- **The round count.** Six layouts, as book12 and colbook12 take.
- **Segment reuse.** None inside a grid, as inside a flex column (§3.3).
  Replaying unchanged rows across rounds is BA10's, and is not needed for
  this step.

### 8.2 What changed

`bl-grid` (in `kin/blocklayout.kin`) is now `bl-grid-run` behind a
wrapper, `bl-grid-at`, with a `bound` flag. `bl-grid` keeps its signature
for the unit tests; the block walk's dispatch calls `bl-grid-at` with the
walk's `upto`, which carries a measure cap. Where `bl-grid-bounds` allows
it, the sizing walk changes in two ways:

- **It skips the items wholly above the window** (an item whose rows end
  at or before the window's first row). They size only rows above the
  window. Placement subtracts those rows again (`shift`), and nothing else
  reads them once the grid's height is not definite.
- **It stops at a row line.** It stops once the rows laid so far pass the
  bound: the room below the start edge, or, in a measure, the cap less the
  start edge. The line must be crossed by no laid item, and every later
  item (`bl-grid-rest`) must start at or below it. The rows above the line
  then have exactly the unbounded walk's sizes. An item adds only to rows
  it spans, and a spanning item adds to its last row, which is at or above
  the line. The walk decides where to stop from an estimate: the tallest
  single-row item of each row, and the gaps. Every read past the line is
  checked afterwards.

In a measure with a cap (`bl-grid-cap`), a grid cut short answers a **cut
measure** (`bl-grid-cut`), as D1064's block walk does. Its block size is
the start edge plus the rows above the line and their gaps; it must pass
the cap; its token is `bl-cut-mark`; and it holds no children. The block
walk gives a grid child that cap (`bl-kid-cap-in`), although a grid
establishes a formatting context. What the walk reads of such a child's
measure is:

- the measure's inline size, for the floats beside it;
- its start margin.

A cut measure has both, the same as the whole one. A grid's measure is
isolated, so it places no float that a `clear` would read.

Where the run cannot be sure, it answers -1. The wrapper then drops what it
laid out and lays the grid out with no bound.

### 8.3 Conditions, and the rows that prove them

Each condition has a `bb engine` row, `D1431 bounded grid: …` (17 rows).
Each row's answer was taken from main at D1429 with a scratch probe built
from main's generated Go (the engine's own `all` helper).

**Before the walk** (`bl-grid-bounds`): the grid's height is not definite.
With a definite height, the `fr` rows and `align-content` share the free
space over every row.

- Row: `height:500px; grid-template-rows:auto auto 1fr`. The `1fr` row is
  200px on every page, not what the rows below the window leave.
- Row: `align-content:end` moves every row by the whole grid's 180px.

**The cap** (`bl-grid-cap`): a measure, with a cap, and no `max-height`,
so that the rows above the line are a lower bound of the height.

- Row: `max-height:100px`. The measure is clamped to 100px and fits, so the
  450px of rows overflow one page; a cut measure would break the grid.

**The parent** (`bl-kid-cap-in`): no cap for a grid that an earlier page
sliced (`bl-slice-in`, D1296). The walk keeps that measure as it is, so it
must be the whole one.

- Row: a grid whose 250px last row no page holds is sliced from page three
  on. A cut measure there broke it into fewer pages.

**After the walk**, each answering -1:

- **A `min-height` the sized rows fall below**, where rows were left out.
  The whole grid's rows may not fall below it. Row: `min-height:250px`
  under 300px of rows; page two's window alone is 150px.
- **The stop read the row at the line.** The stop scan reached the line,
  and no item stopped a split row first. Row: a first row capped at 150px
  (`minmax(0,150px)`) holds a 250px item. The estimate cuts after it, and
  the stop then lands on the second row. The walk never sized that row; it
  is 300px tall and is split below the first.
- **A window past the line.** With a room, this is the whole rest of a
  grid nothing of which fits. Row: the first child of a block with 100px of
  padding. Its 150px first row does not fit the 100px left and is not at
  the page top, so the whole grid is taken and overflows.
- **A cut measure short of its cap.** Row: six 50px rows under a 300px
  item.

**The rest scan.** Row: a later item placed in the first row
(`grid-row:1`, after rows two and three in the source) is still sized:
blue stretches to its 190px.

**Coverage rows**, whose answers are also main's:

- the plain cut;
- a spanning item beside a row past the room;
- a three-row span;
- a band of spanned rows split at the room, with a capped first row;
- a row subgrid;
- a grid below a paragraph, with padding and row gaps;
- a forced row break past the room;
- a grid that moves whole below content.

### 8.4 Mutants

Each mutant was baked into the generated Go, and `bb engine grid` was run:
90 checks, the 17 rows among them. The emit step skips, since its inputs
did not change. A scratch probe gave the same answers over the same 17
documents, and it alone ran the last two mutants
([data/d1431/mutations.txt](data/d1431/mutations.txt)).

| Mutant | Result |
|---|---|
| `bl-grid-bounds` allows a definite height | RED: the `fr` and `align-content` rows (`bb engine grid` 88 of 90) |
| `bl-grid-cap` allows a `max-height` | RED: the `max-height` row (89 of 90) |
| the `min-height` check dropped | RED: the `min-height` row (89 of 90) |
| the stop's check dropped | RED: the "stop on the cut row" row (89 of 90) |
| `bl-grid-rest` ignores an item above the line | RED: the "placed above the cut" row (89 of 90) |
| a sliced grid given a cap | RED: the sliced-grid row (89 of 90) |
| a window past the line kept, with a room | RED: the "taken whole" row (89 of 90) |
| the skip also takes the window's first row | RED: 11 rows (probe) |
| the line may be crossed by a laid item | survives (90 of 90) |
| a cut short of its cap answered | survives (90 of 90) |
| the window's first row counted in the estimate | survives, by design (probe; time only) |

Why the survivors survive:

- **The line crossed by a laid item.** Cutting inside a band of spanned
  rows leaves the rows above the line exact, because a spanning item adds
  only to its last row. Every read past the line is either the stop scan
  reaching it, or a band split ending past it, and those two checks fall
  back. So the test only saves a fallback.
- **A cut short of its cap.** It is not taller than the room, and D1064's
  `bl-cut-keeps` then makes the full measure.
- **The first row of a continuation counted in the estimate.** The row's
  size comes from its items' tokens, so the estimate would cut one row
  early, and the chapter's last page would fall back. That costs time,
  not bytes.

### 8.5 Measurements

The method is §1's: frozen main D1429 `9e516b6c` against this build,
compare.py native arms, a warm-up and three alternating rounds, median
retired instructions. The 1-minute load was 27–42 throughout
([data/d1431/perf.txt](data/d1431/perf.txt)).

| Workload | Pages | Go instr (G) | Rust instr (G) |
|---|---:|---:|---:|
| gridbook12 | 96 | 233.567→33.485 (−85.7%) | 124.189→18.216 (−85.3%) |
| colbook12 | 96 | 67.527→67.652 (+0.2%) | 36.076→35.974 (−0.3%) |
| book12 | 96 | 8.164→8.192 (+0.3%) | 4.816→4.866 (+1.0%)* |
| mixed | 208 | 21.168→21.003 (−0.8%) | 12.485→12.418 (−0.5%) |
| invoices | 108 | 13.998→13.926 (−0.5%) | 8.121→8.157 (+0.4%) |

\* Run-to-run spread. book12 again, with seven rounds: Go 8.246→8.194 G
(−0.6%), Rust 4.794→4.804 G (+0.2%). The Rust samples span 4.78–4.87 G
on each side.

gridbook12 pages per median CPU-second: Go 5 → 32, Rust 10 → 62. It now
costs 4× book12, where it cost 28×. The same trace counts 576 layouts
against the room, all bounded; 1,068 measures cut; 84 measures not cut
(the rest of the grid fit); and no fallback.

### 8.6 Bytes

`kin/scripts/overflow-inventory --expect-after-identical` over D1395's input
set, four hosts, both builds (frozen main D1429 and this one): 1,508
inputs and 12,064 renders. Every PDF is identical, and the hosts agree on
every one ([data/d1431/inventory-summary.json](data/d1431/inventory-summary.json)).
The inputs are every tracked test HTML at D1429, D1426's `blank-pages.html`
among them, plus 200 small documents, the books of 3 to 192 chapters and 100
SVG invoices. colbook12 and gridbook12 were also rendered in four hosts by
both builds: one PDF each, 812,171 bytes, identical.

### 8.7 What is left

- **The window's first row is laid out from scratch and then from its
  tokens.** On a continuation inside a row, the sizing walk lays the row's
  items out from their start, and the split lays them out again from their
  tokens. Both happen once per call, three calls a page. Skipping the
  first layout needs the row's break values and spans without the layout.
- **The next row is laid out to prove the line.** The estimate leaves out
  the window's first row, so the walk lays out the next row too: on
  gridbook12, the next chapter. An item measured against a cap of its own
  would end that layout early, but rows past the line would then be lower
  bounds in the room's layout too.
- **colbook12 has the same two measures.** A trace of `bl-flex-col` on
  colbook12 counts 1,152 calls with no room and 576 with one. D1429's
  bound applies only with a room, so each measure lays out the whole
  remaining column. The same cap would bound them. Done in D1433 (§9).
- **Segment reuse inside a grid or a flex column** is still BA10's.

## 9. D1433: the column's measures, capped

### 9.1 What changed

colbook12 made 1,728 `bl-flex-col` calls (§8.7). 1,152 of them were the
two measures a page with no room: the root's walk measuring `body`, and
`body`'s walk measuring the column, on each of its two passes. D1064's cap
never reached them, for the grid's reason: `bl-kid-cap` gives no cap to a
box that establishes a formatting context. D1429's bound needs a room. So
each measure laid out the whole remaining column, one chapter after
another, to the end of the book.

The change, in `kin/blocklayout.kin`, follows D1431's:

- **The parent hands the cap on.** `bl-kid-cap-in` gives a flex column
  (`flex-direction` `column` or `column-reverse`) the cap it gives a grid,
  and not to one an earlier page sliced (`bl-slice-in`). The block walk
  reads two things from such a child's measure: its inline size, for the
  floats beside it, and its start margin. A cut measure has both, the same
  as the whole one.
- **The column takes it** (`bl-col-bounds`, which now has `upto`). The
  conditions are D1429's, with a measure's cap allowed in place of the
  room. The column does not reverse or wrap, is not laid out again at a
  forced size, and has no definite height and no `max-height`.
- **The walk stops at the cap.** In `bl-flex-col-run`, the bound `lim` is
  the room or the cap. The item walk stops when `acc` (the hypothetical
  outer sizes and gaps, below the start edge) passes it. The checks are
  D1429's: every later item has non-negative block margins, and at least
  one is in flow. A capped walk then answers a **cut measure**
  (`bl-col-cut`). Its size is the start edge plus `acc`, it has
  `bl-cut-mark` for its token, and it holds no children.
- **The item crossing the cap is measured to it.** In a capped walk, each
  item's own measure gets what the cap leaves below the item's earliest
  top: `lim` less `acc`, the gap and its own positive margin-start. An item
  whose measure comes back cut ends the walk. The column's sum must then
  pass the cap and no later item may have a negative margin; otherwise the
  run answers -1.

Not one an earlier page sliced: a continuation that resumes at an item a
slice cut (`bl-col-yin` > 0) is not bounded in a measure. Its rows move up
by the slice, and the cut size counts that item whole.

**Why the bytes are the same.** The column's measure is the start edge, its
line and its end edge. With no definite height and no `max-height`, the
line is its items' hypothetical outer sizes and gaps. `min-height` can only
raise it. No item past the cut has a negative margin, so the cut size is a
lower bound of the whole measure. An item's cut measure is a lower bound of
its content height (D1064). Its hypothetical size (`bl-col-item`: the basis
or that height, clamped) does not fall when that height grows. So the cut
measure's size, below the whole one's, passes the cap. D1064's walk lays a
child whose measure passes the cap out again against the room left,
which replaces the measure. Where it may not (`bl-cut-keeps`: not taller,
or no room left and the child is the fragment's first), it makes the full
measure. A child it defers is dropped. The cap itself is on only where no
box has a negative or unresolved-percentage margin (`rd-margins-safe`).

### 9.2 Proof rows and mutants

The `bb engine` rows `D1433 capped column: …` (13 rows) take their answers
from main at D1431, run by the base tree's own engine. D1429's 13 rows now
go through the cut measure too, and their answers are unchanged. A cut
measure is laid out again against the room, and `bl-col-bounds` never
bounds that layout past a `max-height` or a definite height. So the
measure decides a page alone only where the column may not break inside.
The `max-height` and definite-height rows use that case, under a 50px
paragraph. Their answers come from main.

A scratch probe uses the engine's own `all` helper over 65 documents: the
55 column and grid rows plus 10 more. Each mutant was baked into the
generated Go
([data/d1433/mutations.txt](data/d1433/mutations.txt)):

| Mutant | Result |
|---|---|
| `max-height` allowed in a measure | RED: both `max-height` rows (`bb engine column` 224 of 226) |
| a definite height allowed in a measure | RED: the definite-height row (225 of 226) |
| a column an earlier page sliced given a cap | RED: D1429's "column not cut" row (225 of 226) |
| neither cap check on the cut | survives (226 of 226) |
| `column-reverse` allowed in a measure | survives (probe) |
| a wrapping column allowed in a measure | survives (probe) |
| a continuation after a slice bounded (the yin test) | survives (probe) |
| the run's cap check on a cut item dropped | survives (probe) |
| the negative-margin check after a cut item dropped | survives (probe) |
| an item capped at the column's whole cap, or not at all | survives, by design (probe; time only) |

The first two survive the 65 documents and are RED only on the two
rows written for them. The relaying hides them anywhere else.

Why the survivors survive:

- **`column-reverse` and wrapping.** A reversed column's measure, or an
  auto-height wrapping column's single line, is still its items' sum. The
  cut would be a lower bound too. The two tests mirror D1429's room bound,
  and they are kept as written.
- **The yin test.** The cut size would count the resumed item whole, so it
  would be too tall. A measure too tall is only laid out again against the
  room, and a column that may not break inside is never sliced by a column.
  No document reaches the difference.
- **The cut-short checks** are guarded twice. The run checks before
  `bl-col-cut` does, and D1064's `bl-cut-keeps` makes the full measure of a
  child not taller than the room.
- **The negative-margin check after a cut item.** It cannot be reached:
  the cap is off in any document with a negative margin.
- **The item cap** changes where the item stops, not what the column
  answers. Too loose a cap costs time. Too tight a cap gives a cut item
  under the cap, and the run falls back.

### 9.3 Measurements

The method is §1's: frozen main D1431 `d4198876` against this build,
compare.py native arms, a warm-up and three alternating rounds, median
retired instructions. The 1-minute load was 22–34 throughout
([data/d1433/perf.txt](data/d1433/perf.txt)).

| Workload | Pages | Go instr (G) | Rust instr (G) |
|---|---:|---:|---:|
| colbook12 | 96 | 67.388→11.931 (−82.3%) | 35.944→6.794 (−81.1%) |
| gridbook12 | 96 | 33.284→33.182 (−0.3%) | 18.088→18.116 (+0.2%) |
| book12 | 96 | 8.200→8.206 (+0.1%) | 4.783→4.788 (+0.1%) |
| mixed | 208 | 20.899→20.984 (+0.4%) | 12.493→12.498 (+0.0%) |
| invoices | 108 | 13.843→13.958 (+0.8%)* | 8.105→8.092 (−0.2%) |

\* Garbage-collector timing. With `GOGC=off`, twice each, invoices measured
14.493 and 14.451 G before and 14.493 and 14.445 G after.

colbook12 pages per median CPU-second: Go 18 → 84, Rust 36 → 146. It now
costs 1.5× book12, where it cost 8×. What is left of it is §7.4's: the
item that crosses the room is laid out unbounded and then again against
the room.

### 9.4 Bytes

`kin/scripts/overflow-inventory --expect-after-identical` over D1395's input
set, four hosts, both builds (frozen main D1431, and this change built on
it before the rebase onto D1428): 1,508 inputs and 12,064 renders. Every
PDF is identical, and the hosts agree on every one
([data/d1433/inventory-summary.json](data/d1433/inventory-summary.json)).
colbook12 and gridbook12 were also rendered in four hosts by both builds:
one PDF each, 812,171 bytes, identical.

### 9.5 Other formatting-context roots

The same pattern (a measure that takes no cap because the box establishes
a formatting context) holds for flex rows, tables and multicol containers.
None of them is bounded here:

- **A flex row** lays its items out side by side. Its measure is the
  largest item's cross size, after baseline alignment and stretch. A cut
  item has no baseline that alignment could use. No workload puts a book
  in a flex row.
- **A table** sizes its columns from every row's cells before it lays out
  rows. Its rows could stop at a cap, but `bl-table` does not take a
  bound with a room either. That is the first step, and it has no
  workload yet.
- **A multicol container** balances its columns over all its content. A
  measure with no room is the whole content's height divided among the
  columns, and nothing cut short of it is a lower bound of the balanced
  height.

A grid's measure stops at its cap (D1431), but the item crossing the cap is
still measured whole: on gridbook12, the rest of the current chapter in
each measure. Capping that item, as this change caps a column's, would
make its row a lower bound. D1431's checks after the walk read those rows
as exact, so it needs their own argument.

### 9.6 Not landed: the grid's first row laid out twice

§8.7's first item is still open. On a continuation inside a grid row
(`ginside`, with no item carried in), the sizing walk lays out row `r0`'s
items from their start, and `bl-grid-split` lays them out again from their
tokens and replaces the row's size. Skipping the first layout needs a
stand-in for each item's fragment in `kidbuf`. That stand-in feeds
`bl-grid-single`, the forced-break scans and the window's stop
(`bl-grid-forced-stop`, `gstopped`). The row's size is replaced only when
the split runs, which needs `bl-grid-single` and a positive room. That is
more than one guard, so it is left for BA10's break-in-layout design.

## 10. D1443: BA7 measured, built and not landed

BA7 ("glyph rows by reference", [book-architecture.md](book-architecture.md)
§5 item 2) would stop copying glyph runs where a reference would do. Its
target was measured on main D1441, then a by-reference build was made and
measured. The bytes were the same. The instruction counts did not move
beyond run-to-run spread, and book192 and Rust's book48 got slower. So
nothing landed. Raw numbers are in [data/d1443/perf.txt](data/d1443/perf.txt),
and the build is kept as
[data/d1443/ba7-by-reference.diff](data/d1443/ba7-by-reference.diff).

### 10.1 The target, after checkpoints 5 and 6

A Go pprof still finds the copies, as a share of CPU samples:

| Workload | `tp-para-runs` push and append | `tc-copy` (record, replay) |
|---|---:|---:|
| book48 | 3.4% | 3.6% |
| realistic48 | 1.8% | 6.4% |
| book192 (`GOGC=off`) | 2.6% | 4.9% |

An instrumented build counted what the text cache copies:

- **book48:** 6.6 million run cells into records and 11.1 million back out,
  5.7 million of them in `tp-pack-text`. Every other segment together is
  0.55 million.
- **realistic48:** 12.9 million cells into records and 23.6 million out,
  because its six passes are all mode 1 and replay every clean paragraph.

So the copies are almost all glyph runs, which was BA7's premise. But most
of those samples are `growslice`, `memclr` and page faults on arena growth.
The copy loop itself is a bulk `memmove`, which retires few instructions per
cell.

### 10.2 What was built

The build is kin only: `textpass`, `para` and `projloop`, with laws in
`textcachetest`.

- **`tp-para-runs` writes each line straight onto `runs`.** It reserves the
  line's count cell and sets it once the glyphs are known (`pa-run-onto-v`).
  Before, it wrote into a scratch run and appended that.
- **A record names its runs where the pass wrote them.** `tc-record-as`
  with `kept` set marks a new `tc-runs-kept` cell, and a replay copies no
  run cells. `projloop` stopped emptying `runs` between passes. A `tkeep`
  cell tells the pass that the arena was kept, and `tc-runs-guard`
  invalidates every kept record when `runs` has another length than the
  last pass left it with.
- **`tc-compact-runs`** moves the live records to the front of `runs` once
  the garbage passes the live cells. `tc-runs-base` stays fixed, so a
  replay shifts the text rows by the difference. `tc-compact` leaves kept
  runs alone. `tp-pack-text` keeps the runs where they are.

Three new laws held in `kin/scripts/unit go` (1,655 laws). The byte totals
were the same on every bench workload in Go and Rust.

### 10.3 Measurements

The method was `compare.py`, native arms, a warm-up and three alternating
rounds, with median retired instructions. The 1-minute load was 15–29.

| Workload | Go instr | Rust instr | Rust CPU s |
|---|---:|---:|---:|
| book12 | −0.3% | +0.1% | 0.438→0.473 |
| book48 | +1.3% | −0.3% | 2.063→1.968 |
| book192 | +0.5% | +0.7% | 7.905→8.500 |
| realistic48 | −0.3% | −0.5% | 3.653→3.374 |
| mixed | −0.6% | −0.1% | 1.432→1.424 |
| invoices | −0.6% | +0.1% | 0.887→0.829 |

Go's instruction counts move with collector timing. At `GOGC=off`, in
alternating pairs, book48 was −0.5% and realistic48 +0.2%. Rust's
instruction deltas are inside its 0.7% run-to-run spread. In a separate
`/usr/bin/time -l` series, Rust's book48 took 5.66–5.76 G cycles against
5.15–5.17 G, and made more page reclaims (39–42 k against 35 k).
`runs` now grows past the capacity it reached in the first pass, so the
growth and compaction cost about what the copies saved.

**Verdict.** Measured in instructions, BA7's target is under 1% of every
book. That is below the 2% bar. The CPU share is real, but it is the cost of
growing arenas, and by-reference rows do not remove it. Removing it would
mean sizing `runs` and `tdata` once, which is S-E's arena work, not BA7.

### 10.4 Found in the same profile: the Go port's setting reads

In the Go host, `port.executionThreadID` is 12% of book48's CPU samples and
14% of realistic48's. It is a `thread_selfid` system call plus
`runtime.LockOSThread`, and it runs on every `SettingOf` and `LimitOf`
(`currentFrame`, D1200). book48 makes about 155,000 such reads:

- `tagged`'s `st-enabled` inside `dbPageDraw`;
- `settings`' `sk-claim` from `Document.Generated`;
- `LimitOf`, two thirds of it from `dom`'s `NewNode`.

It costs few user instructions, so the checkpoints' instruction tables did
not show it. It is the largest single CPU item in the Go book profile. It is
left for its own item, either by reading each setting once a job in kin or
by a cheaper frame lookup in the Go port.

## 11. D1444: the Go port's setting reads, measured

§10.4 found `port.executionThreadID` at 12% of book48's Go CPU samples. Every
`SettingOf` and `LimitOf` call looks up D1200's execution frame by the
calling OS thread, and on Darwin that thread id is a `thread_selfid` system
call. Raw numbers are in [data/d1444/perf.txt](data/d1444/perf.txt).

**Result.** The real cost is about 1.3% of book48, not 12%. Darwin's
profiler over-weights system calls, as D1393 found, so the 12% was an
artifact. A fast path was built and measured, but not landed: it gave no
whole-document CPU or wall gain that could be told from noise, and it would
add permanent platform-specific code. What landed is an isolation stress
test (§11.2).

### 11.1 The fast path, built and not landed

The build read the thread identity as `pthread_self`, from the thread's own
register: `TPIDRRO_EL0` on arm64 and the GS segment's self slot on amd64.
That is two assembly instructions and no system call. The value is unique
among live threads and does not change for a thread's life. That is all a
frame key needs, because a frame is keyed only while `Enter` pins its
thread, and it is removed before `Enter`'s restoration unpins it.

Landing it would have meant three things:

- hand-written Darwin-ABI assembly;
- `*.s` copying in the 135 gate scripts that copy `host/go/port/*.go`;
- `.s` files shipped in the Go package.

That is too much for a gain no end-to-end measurement can see. The diff is
kept as
[data/d1444/darwin-thread-pointer.diff](data/d1444/darwin-thread-pointer.diff).

Two other designs were not built:

- **Reading each setting once a job in kin.** About three quarters of
  book48's 155,000 reads are `dom`'s node and tree-depth bounds, read once a
  node and once a link. Hoisting those would mean threading the bounds
  through every node constructor, so it is not natural there.
- **Passing the frame down from the SDK entry.** A kin port form takes only
  the setting's kind, and Go has no goroutine-local storage.

### 11.2 Isolation

This is what landed. `test/contexts/context_test.go` gains
`TestConcurrentFramesNeverShareAThread`.
It runs 24 concurrent executions, each with its own setting and limit, for
4,000 reads each across yields, nested entries and task workers. Four
unscoped goroutines read the process defaults at the same time. Three
mutants each turn `bb go-context` red:

- every thread gets one identity;
- the identity's low 32 bits are dropped, so threads share keys;
- `currentFrame` returns any live frame.

Each mutant was run against both the landed `thread_selfid` identity and
the assembly build. Each failed both the new test and D1200's
`TestConcurrentEngineExecutionContexts`. The assembly build's tests also
passed as darwin/amd64 under Rosetta.

### 11.3 Measurements (main against the assembly build)

- **Per read** (a port benchmark, interleaved, 3 rounds): a read in a frame
  went from 220–310 ns to 20–33 ns. With the environment fallback (an
  unconfigured setting, which is what the bench harnesses read) it went from
  336–399 ns to 76–96 ns. The thread-identity step alone went from 222 ns to
  about 0 ns beyond `LockOSThread`'s 5 ns.
- **Profile.** In the Go pprof of book48 (3 renders a process), settings and
  limits went from 11.2% of samples to 0.8% (`LimitOf` 0.46%, `SettingOf`
  0.34%).
- **Whole books.** 155,000 reads at about 0.28 µs is about 43 ms of book48's
  roughly 3.2 s, or about 1.3%. Measured CPU and wall time moved by less than
  this machine's run-to-run spread (load 24–39). Darwin's profiler
  over-weights system calls, as D1393 found, so the 12% sample share was
  never the real cost. Instructions do not see the system call either.

The rows below are alternating rounds of the Go batch harness: median CPU
seconds (user plus system), the minimum in brackets, median wall seconds,
and median cycles. Every page count and byte count is the same.

| Workload (rounds) | CPU s, main | CPU s, assembly | Wall s | Cycles (G) |
|---|---:|---:|---:|---:|
| book12 (10) | 0.733 [0.666] | 0.747 [0.714] | 0.87 → 1.00 | 2.09 → 2.12 |
| book48 (10) | 3.251 [2.881] | 3.220 [2.919] | 6.45 → 6.61 | 9.16 → 9.05 |
| book192 (4) | 13.08 [10.74] | 15.06 [10.96] | 18.6 → 26.6 | 38.4 → 44.3 |
| book192 (6, later) | 15.84 [14.33] | 14.61 [14.35] | 32.7 → 25.9 | 44.9 → 42.0 |
| realistic48 (10) | 6.567 [6.111] | 6.766 [5.674] | 14.5 → 15.8 | 18.7 → 19.2 |
| mixed, 200 docs (6) | 2.020 [1.926] | 2.051 [1.933] | 2.98 → 2.99 | 5.77 → 5.77 |

The two book192 series point opposite ways by 8–15%. Most of that is
system time from page faults, from builds and an inventory running beside
them. It cannot be the change, because about 600,000 reads at 0.28 µs
come to about 0.2 s. Retired instructions moved by
−0.9% to +1.9%, Go's collector-timing spread. `compare.py` (5 rounds)
gave invoices CPU 1.419 → 1.379 s and instructions 14.22 → 14.16 G.
Rust, Java and C# are not changed.

Rust, Java and C# have no thread lookup. Each reads a thread-local map, and
an unconfigured setting falls back to an environment lookup. A `sample`
profile of Rust's book192 puts `limit_of` and `setting_of` with their
`getenv` at about 1.2% of samples, below the 2% bar, so they are unchanged.
Java's and C#'s reads are a thread-local and a map lookup of the same shape.

## 12. BA10 slices (D1460 →)

D1460 re-validated BA10 and redrew its slices
([break-in-layout.md §8](break-in-layout.md#8-re-validation-d1460-2026-12-02)).
The method is §1's. Each slice is measured against the main it was built
on, with that tree's changed modules swapped in.

### 12.1 D1463: BA10a′'s per-box rows kept across rounds

Main 32e9ca2d against the same tree with D1463's `textpass`, `projloop` and
`textcachetest`. Go was run at `GOGC=off`. The load was 20–34. The bytes were
the same on every workload. The table gives median retired instructions.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | 8.336 → 8.224 G (−1.35%) | 4.890 → 4.832 G (−1.19%) |
| book48 | 32.941 → 32.249 G (−2.10%) | 19.349 → 18.988 G (−1.87%) |
| book192 | 135.538 → 133.908 G (−1.20%) | 79.980 → 77.782 G (−2.75%) |
| realistic12 | −0.44% | +0.37% |
| realistic48 | −0.08% | +0.16% |
| colbook12 | −0.61% | −0.31% |
| gridbook12 | −0.41% | −0.18% |
| mixed | +0.42% | +0.15% |
| invoices | −0.04% | +0.32% |

Only documents that need a third round pass on the page path take the new
path: the stock books, colbook12 and gridbook12. Every other row is
run-to-run spread. Raw numbers are in
[data/d1463/perf-summary.txt](data/d1463/perf-summary.txt).

### 12.2 D1469: BA10b′'s page steps

Main 50ecb465 was compared against the working tree with D1469, using the
same method. Every workload moved by −0.1% to +0.5% in instructions, in both
hosts. That is inside run-to-run spread, and the bytes were equal on every
workload. The steps cost one call a page, and nothing reads the new
functions yet. Raw numbers are in
[data/d1469/perf-summary.txt](data/d1469/perf-summary.txt).

### 12.3 D1470: BA10a′'s re-fit

Main 1d7604a3 (with D1464's body margin) was compared against the working
tree with D1470, using the same method. Every workload's bytes were the
same, the realistic books included.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | +0.11% | −0.11% |
| book48 | +0.11% | +0.27% |
| book192 | −0.15% | +0.15% |
| realistic12, realistic48 | +0.09%, +0.27% | +0.16%, +0.16% |
| colbook12, gridbook12 | +0.02%, +0.08% | +0.07%, +0.13% |
| mixed, invoices | +0.31%, +0.41% | +0.43%, +0.32% |

All of it is spread. The re-fit is a prerequisite for BA10c′, not a gain on
its own (break-in-layout.md §8.6). A first version, which cut every
replay's glyph table, cost the books +0.6% to +1.0% and changed the
realistic books' bytes. It was replaced. Raw numbers are in
[data/d1470/perf-summary.txt](data/d1470/perf-summary.txt).

### 12.4 D1471: BA10c′'s page-local fit

Main c0d68f5d (the same `gen/` as d3b2d039) against the working tree with
`pj-page-local-on` set to 1, by the same method. Every workload's bytes were
the same. The table gives median retired instructions.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | 8.214 → 7.917 G (−3.62%) | 4.829 → 4.690 G (−2.87%) |
| book48 | 32.062 → 31.020 G (−3.25%) | 18.923 → 18.458 G (−2.46%) |
| book192 | 131.160 → 130.210 G (−0.72%) | 77.543 → 78.055 G (+0.66%) |
| realistic12, realistic48 | −0.00%, −0.10% | +0.16%, −0.02% |
| colbook12 | 12.029 → 9.992 G (−16.93%) | 6.843 → 5.771 G (−15.68%) |
| gridbook12 | 33.885 → 23.429 G (−30.86%) | 18.538 → 13.059 G (−29.55%) |
| mixed, invoices | +0.01%, +0.11% | −0.04%, +0.50% |

After this run the kept page starts were compacted lazily instead of every
page; one Go run of book192 then measured 131.253 → 129.047 G (−1.68%).

A first version that went back only to a re-fitted paragraph's first page
and never laid the document out afresh measured −4.2% on book12 and book48,
−2.9% on book192, −24.6% on colbook12 and −45.5% on gridbook12, but its
layout was not always the layout of its own text (book/192 changed, colbook12's
container fragments were stale); the difference is the price of being right
([break-in-layout.md §8.7](break-in-layout.md)). With the flag off every
workload is main's, instruction for instruction within spread. Raw numbers
are in [data/d1471/perf-summary.txt](data/d1471/perf-summary.txt).

### 12.5 D1475: BA10d′, the page-local fit on

Main 5f296fd8 against the tree with the flag on (the code D1471 landed, with
the lazy compaction), by the same method. Every workload's bytes were the
same.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | 8.247 → 7.888 G (−4.35%) | 4.850 → 4.674 G (−3.63%) |
| book48 | 32.120 → 30.937 G (−3.68%) | 18.949 → 18.410 G (−2.84%) |
| book192 | 131.256 → 129.304 G (−1.49%) | 77.811 → 77.462 G (−0.45%) |
| realistic12, realistic48 | −0.20%, −0.05% | −0.21%, −0.19% |
| colbook12 | 12.079 → 9.989 G (−17.31%) | 6.878 → 5.777 G (−16.02%) |
| gridbook12 | 33.932 → 23.438 G (−30.93%) | 18.570 → 13.057 G (−29.69%) |
| mixed, invoices | +0.24%, +0.16% | +0.27%, −0.03% |

The stock books' gain falls with their length: the page loop keeps one start
a page, and a start holds a token for every box of the document, so that
copy grows with pages times boxes while the rounds it saves grow with pages.
Raw numbers are in [data/d1475/perf-summary.txt](data/d1475/perf-summary.txt).

### 12.6 D1490: a page's start as a mark in the tokens' log

Main a0302f7b against the tree with D1490's undo log
([break-in-layout.md §8.9](break-in-layout.md)), by the same method. Every
workload's bytes were the same.

| Workload | Go | Rust |
|---|---:|---:|
| book12 | 7.959 → 7.951 G (−0.11%) | 4.702 → 4.697 G (−0.10%) |
| book48 | 30.985 → 30.846 G (−0.45%) | 18.443 → 18.310 G (−0.72%) |
| book192 | 129.515 → 127.055 G (−1.90%) | 77.518 → 75.425 G (−2.70%) |
| realistic12, realistic48 | +0.07%, +0.16% | −0.01%, −0.33% |
| colbook12, gridbook12 | −0.11%, −0.09% | −0.09%, −0.11% |
| mixed, invoices | +0.05%, −0.09% | −0.09%, −0.14% |

The gain grows with the book, as §12.5 predicted: the copy it removes was
pages times boxes. Taken with §12.5 (another sitting), book192 is about 3%
below the round loop in both hosts. The realistic books take the frame path, which this
does not touch. Their rounds are driven by page references, and a
page-local fit there could save at most the last round, about 6% (§8.9).
Raw numbers are in [data/d1490/perf-summary.txt](data/d1490/perf-summary.txt).

## 13. B21 PP4: the text pass by paragraph (D1496)

Rust thread-CPU timers on main 087bb036 put the full text passes at 39-41%
of book48, book192 and realistic48, and the paragraph breaks inside them at
26% of each ([parallel-pages.md §11](parallel-pages.md)). D1496 breaks the
pass's leaf paragraphs first, 32 a job, on the configured executor, and the
walk adopts their records. Same bytes at any thread count. With no executor
configured nothing changes: book48 1.365 -> 1.346 CPU-s and 200 small
documents 0.992 -> 1.012 CPU-s (medians of six interleaved rounds). At 8
threads the whole render's wall time falls 22.9% on book48, 18.9% on book192
and 16.1% on realistic48 (medians; 23.0%, 21.9%, 21.2% at the minimum), for
5-8% more CPU. Raw numbers are in [data/d1496/](data/d1496/).

## 14. B21 PP6: speculative chapter layout, measured and not built (D1504)

Rust thread-CPU timers on main c41e5bc0, with PP1-PP4 landed
([parallel-pages.md §13](parallel-pages.md)). A stock book's page-path layout
(round 0's whole layout, round 1's page-local loop and its re-fits) is
0.093 s of book48 and 0.445 s of book192: 6.6% and 7.8% of a serial render,
and 9.7% and 11.3% of the 8-thread wall (0.954 s, 3.954 s). Laying chapters
out in parallel on 8 threads could therefore save at most 8.5% and 9.8%,
before the serial re-fits, the cross-chapter unwinds and the merge's copy.
Realistic books take the frame path, where `fl-run` is 16-17% of
realistic48's 8-thread wall; it is not steppable today. Not built. Raw
numbers are in [data/d1504/](data/d1504/).

## 15. B21 PP5: the style and box tables (D1500, D1501)

Rust thread-CPU timers on main d3c922cc put the style and box tables at 31%
of book48 and book192 and 23% of realistic48, but most of that is
order-dependent (the cascade, the style-sharing classes, generated content;
[parallel-pages.md §12](parallel-pages.md)). Its largest piece, `su-fill`'s
sparse footer, was rebuilt on every one of a render's eight `used()` calls
though two changed it. D1500 keeps it when nothing it reads has changed:
with no executor configured book48 1.378 -> 1.332 CPU-s (-3.4%), book192
5.769 -> 5.486 (-4.9%), realistic48 -1.2%, 200 small documents -1.8%
(within the spread). D1501 makes the layout facts' and box model's rows
2,048 boxes a job on the configured executor. Same bytes at any thread
count. At 8 threads the whole render's wall time falls 12.0% on book48 and
13.2% on book192 against main (about half each from D1500 and D1501) and
3.3% on realistic48 (medians, 12/4/6 interleaved rounds). Raw numbers are in
[data/d1500/](data/d1500/).
