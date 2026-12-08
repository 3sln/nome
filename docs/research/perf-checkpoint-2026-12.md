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

## 16. Perf checkpoint 6b: after BA10 and PP (D1507)

The checkpoint after the BA10 slices (D1470, D1471, D1475, D1490) and the PP
track (D1472, D1479-D1481, D1487, D1496, D1498, D1500, D1501) on main
fbd2fe0d, measured on Go and Rust at one thread and at 2, 4 and 8 executor
threads, and on the Node Wasm module serial and threaded. Chrome was not
rerun; its per-document CPU is checkpoint 5's (Chrome 158, §1 of
[perf-checkpoint-2026-11b.md](perf-checkpoint-2026-11b.md)).

**Result.**

- **Serial** (no executor, CPU): since checkpoint 5 (D1389) the Rust books
  are 10-13% faster (book48 262 -> 297 pages/s, book192 259 -> 287) and the
  Go books 14-20% (book48 155 -> 187, book192 158 -> 180). Realistic books
  gain 0-8% (Rust 144 -> 151 pages/s at 48 chapters, Go 86 -> 93), mixed and
  invoices 3-22%. Against the start of December (D1425) the books gain 4-5%
  (Rust) and 7-8% (Go) in instructions; small documents move -4% to +1%, the
  realistic books 0 (Go) to +1.7% (Rust, not bisected).
- **Scaling in pages is linear.** Serial CPU per page on the three stock
  books is 3.47, 3.37 and 3.48 ms (Rust) and 5.62, 5.35 and 5.56 ms (Go) at 12,
  48 and 192 chapters; at 8 threads 2.21, 2.09 and 2.15 ms of wall per page
  (Rust).
- **At 8 threads** a book renders 1.62-1.63x faster than serial in Rust
  (book48 1.302 -> 0.804 s, 478 pages/s; book192 5.374 -> 3.297 s, 466
  pages/s) and 1.57-1.58x in Go (294 and 285 pages/s), for 8-11% more CPU in
  Rust and 7-20% in Go. In Node Wasm the threaded module is 2.16x (book48)
  and 1.93x (book192) the serial one (§16.4). Realistic books gain 1.43x
  (Rust) and 1.37x (Go). Small documents gain nothing from threads, as
  designed: their unit is the document.
- **Against D1389's serial CPU** a book at 8 threads is 1.8-1.9x faster
  (Rust book48 1.466 -> 0.804 s, book192 5.93 -> 3.30 s; Go 2.48 -> 1.31 s
  and 9.72 -> 5.39 s) and realistic48 1.5x.
- **Goals.** Small documents are past SPEC §1.3's 10x on Rust (mixed 18.0x,
  invoices 14.5x Chrome's CPU per document) and at it on Go (11.4x, 9.5x).
  Books are at 1.06-1.14x Chrome serially in Rust and 0.66-0.72x in Go: about
  half of §1.3's 2x target. Realistic books are at 0.48-0.51x (Rust) and
  0.30x (Go). `path-to-10x.md`'s 1k pages/s serial target is at 29% (Rust
  books 287-297 pages/s). SPEC §1.3 states no number that is now wrong (its
  10x is a measurement and still holds, its 2x and 4x are targets), so it is
  unchanged.
- **What is left is serial.** An Amdahl fit of the four wall times puts 55-58%
  of a book's serial time outside the executor, and 66-71% of a realistic
  book's, so no thread count passes about 1.8x (books) and 1.5x (realistic);
  the remainder is §16.5.

### 16.1 Method

- **Builds.** Three driver trees from `git archive`: D1389's commit 0e0e309f,
  D1425's 6fbcc485 (checkpoint 6's end, 2026-12-01) and fbd2fe0d, assembled
  like `kin/scripts/driver` does (`data/d1507/mkdrv.sh`, Go and Rust only).
  The two frozen trees use their own commits' `native.sh` harnesses; for
  fbd2fe0d the same harness reads `NOME_THREADS=k` and calls `cfg.threads(k)`
  (`cfg.Threads(k)` in Go), and counts process CPU instead of thread CPU
  (`multi.rs`, `multigo.go`), built with the driver's release flags and a
  `GOCACHE` under the worktree. With no `NOME_THREADS` it is the frozen
  harness's flow with no executor, the serial default: that is "1 thread".
- **Runs.** `bench/path10x/compare.py`, one warm-up and five alternating
  rounds, the six builds of one workload interleaved (D1389, D1425, then 1, 2,
  4, 8 threads), Rust then Go. Instructions are `/usr/bin/time -l`'s retired
  count. The workloads are `workloads.py`'s: mixed (200), invoices (100),
  chromediff (73), books 12/48/192 and realistic 12/48. Every cell kept its
  page count and byte total across rounds and thread counts (compare.py
  asserts it).
- **Wasm.** `kin/scripts/wasm --build-only` with `NOME_WASM_THREADS=1`, then a
  Node 24 script that loads the serial module once and the threaded module at
  2, 4 and 8 threads, and renders each of four rounds interleaved (reversed on
  odd rounds) after one warm-up round. One PDF hash across all four counts.
- **Load and spread.** The machine has 10 cores and its 1-minute load was 7-14
  throughout, so 8 threads were never 8 free cores: every speedup here is a
  lower bound. Instructions repeat to 0.2-0.5% (Rust) and 0.1-1.6% (Go, the
  collector). Walls are reported as the minimum of five (the medians are in
  the raw files): the median runs 0-8% above the minimum, except Go book48 at
  4 threads (median 2.20 s, minimum 1.38 s, one load spike) and Go book192
  serial (10.7 s median, 8.5 s minimum). Pages/s is pages over the minimum
  CPU (serial) or the minimum wall (threads). Raw samples, scripts and the
  tables are in [data/d1507/](data/d1507/).
- **Profile.** D1500's `instrument.py` over the generated Rust, with the
  timers changed to main-thread wall clock (a worker's calls are skipped, so
  a function's time is what the calling thread spent in it, waiting on its
  jobs included) and one more timer around the executor's `run` (`PAR_FOR`,
  `data/d1507/patch.py`). Four rounds at 1 and 8 threads. The timers and the
  sitting's load added 20-35% to the wall (book48 1.29 s at 8 threads against
  0.80 s uninstrumented), so the shares below are shares of the instrumented
  wall.

### 16.2 Instructions and serial throughput

Median retired instructions (G) of five rounds. "vs" is the change in
instructions against D1389 and against D1425.

| Workload | Pages | Go D1389 | Go D1425 | Go HEAD | Go vs | Rust D1389 | Rust D1425 | Rust HEAD | Rust vs |
|---|---:|---:|---:|---:|---|---:|---:|---:|---|
| mixed | 208 | 23.582 | 20.631 | 20.085 | -14.8% / -2.6% | 13.879 | 12.315 | 12.287 | -11.5% / -0.2% |
| invoices | 108 | 16.677 | 13.782 | 13.248 | -20.6% / -3.9% | 9.663 | 8.058 | 7.999 | -17.2% / -0.7% |
| chromediff | 93 | 23.055 | 20.575 | 20.593 | -10.7% / +0.1% | 13.863 | 12.775 | 12.904 | -6.9% / +1.0% |
| book12 | 96 | 8.794 | 8.103 | 7.542 | -14.2% / -6.9% | 5.172 | 4.769 | 4.573 | -11.6% / -4.1% |
| book48 | 384 | 34.514 | 31.693 | 29.201 | -15.4% / -7.9% | 20.418 | 18.747 | 17.836 | -12.6% / -4.9% |
| book192 | 1536 | 138.394 | 129.537 | 120.412 | -13.0% / -7.0% | 82.259 | 76.804 | 73.556 | -10.6% / -4.2% |
| realistic12 | 101 | 16.402 | 15.569 | 15.567 | -5.1% / 0.0% | 9.534 | 9.031 | 9.187 | -3.6% / +1.7% |
| realistic48 | 394 | 68.269 | 62.083 | 62.030 | -9.1% / -0.1% | 40.142 | 36.476 | 37.048 | -7.7% / +1.6% |

Most of the drop since D1389 landed in B21's slices 2-5 (D1393, D1395, D1398,
D1403) before checkpoint 6, which measured D1403 -> D1425 flat. Since D1425
the books gain the BA10 and PP5 work (D1475, D1490, D1500: -4 to -5% Rust, -7
to -8% Go, growing with the book as §12.6 predicted). The realistic books gain
nothing: they take the frame path, which BA10 does not touch. Serial
throughput, CPU pages per second (minimum CPU of five):

| Workload | Go D1389 | Go D1425 | Go HEAD | Rust D1389 | Rust D1425 | Rust HEAD |
|---|---:|---:|---:|---:|---:|---:|
| mixed | 121 | 136 | 138 | 212 | 228 | 218 |
| invoices | 91 | 108 | 112 | 150 | 175 | 170 |
| chromediff | 52 | 60 | 59 | 87 | 89 | 88 |
| book12 | 154 | 165 | 178 | 263 | 276 | 288 |
| book48 | 155 | 171 | 187 | 262 | 278 | 297 |
| book192 | 158 | 164 | 180 | 259 | 271 | 287 |
| realistic12 | 90 | 93 | 93 | 162 | 166 | 162 |
| realistic48 | 86 | 91 | 93 | 144 | 153 | 151 |

Rust's mixed and invoices pages/s are 3-4% below D1425's although their
instructions are within 0.7%: that is CPU-time noise of a loaded sitting, and
the instruction count is the figure to trust.

An executor changes the instruction count little: at 8 threads Rust retires
1.5-5.5% more than serial (books +1.5% to +5.1%, small documents +1.6% to
+5.5%), Go 1.0-5.3% more.

### 16.3 Threads

Wall seconds (minimum of five) and pages per wall-second. "x" is the serial
wall over that thread count's wall; CPU is the median process CPU at 1 and at
8 threads.

| Workload | Host | 1 thread | 2 | 4 | 8 | x at 2 / 4 / 8 | pages/s 1 -> 8 | CPU 1 / 8 (s) |
|---|---|---:|---:|---:|---:|---|---|---|
| mixed | Rust | 0.960 | 0.964 | 0.970 | 0.996 | 1.00 / 0.99 / 0.96 | 217 -> 209 | 0.98 / 1.14 |
| mixed | Go | 1.478 | 1.471 | 1.461 | 1.459 | 1.00 / 1.01 / 1.01 | 141 -> 143 | 1.53 / 1.61 |
| invoices | Rust | 0.642 | 0.637 | 0.629 | 0.631 | 1.01 / 1.02 / 1.02 | 168 -> 171 | 0.64 / 0.72 |
| invoices | Go | 0.953 | 0.947 | 0.934 | 0.935 | 1.01 / 1.02 / 1.02 | 113 -> 115 | 0.97 / 1.05 |
| chromediff | Rust | 1.070 | 1.009 | 0.993 | 0.979 | 1.06 / 1.08 / 1.09 | 87 -> 95 | 1.08 / 1.14 |
| chromediff | Go | 1.521 | 1.422 | 1.404 | 1.408 | 1.07 / 1.08 / 1.08 | 61 -> 66 | 1.62 / 1.64 |
| book12 | Rust | 0.337 | 0.268 | 0.229 | 0.212 | 1.26 / 1.47 / 1.59 | 285 -> 454 | 0.34 / 0.38 |
| book12 | Go | 0.541 | 0.435 | 0.374 | 0.359 | 1.24 / 1.45 / 1.50 | 178 -> 267 | 0.54 / 0.65 |
| book48 | Rust | 1.302 | 1.008 | 0.856 | 0.804 | 1.29 / 1.52 / 1.62 | 295 -> 478 | 1.32 / 1.46 |
| book48 | Go | 2.052 | 1.617 | 1.378 | 1.307 | 1.27 / 1.49 / 1.57 | 187 -> 294 | 2.08 / 2.47 |
| book192 | Rust | 5.374 | 4.178 | 3.574 | 3.297 | 1.29 / 1.50 / 1.63 | 286 -> 466 | 5.41 / 5.87 |
| book192 | Go | 8.506 | 6.654 | 5.709 | 5.389 | 1.28 / 1.49 / 1.58 | 181 -> 285 | 9.15 / 9.77 |
| realistic12 | Rust | 0.628 | 0.531 | 0.468 | 0.452 | 1.18 / 1.34 / 1.39 | 161 -> 224 | 0.63 / 0.70 |
| realistic12 | Go | 1.069 | 0.923 | 0.829 | 0.798 | 1.16 / 1.29 / 1.34 | 94 -> 127 | 1.09 / 1.25 |
| realistic48 | Rust | 2.614 | 2.182 | 1.928 | 1.832 | 1.20 / 1.36 / 1.43 | 151 -> 215 | 2.66 / 2.87 |
| realistic48 | Go | 4.218 | 3.587 | 3.217 | 3.090 | 1.18 / 1.31 / 1.37 | 93 -> 128 | 4.30 / 4.81 |

A small document is one render with almost nothing in it to run in parallel
(chromediff gains 6-9%, the others 0-2%): the parallelism a small-document
service wants is the document, one engine per thread, with no state shared
between engines. That was not measured here (on a loaded machine N concurrent
processes measure the load); this sitting measured each render alone.

**Linear in pages.** Serial CPU per page, book12 / book48 / book192: Rust 3.47 /
3.37 / 3.48 ms, Go 5.62 / 5.35 / 5.56 ms; wall per page at 8 threads: Rust
2.21 / 2.09 / 2.15 ms, Go 3.74 / 3.40 / 3.51 ms. All within the 3% of the
spread; D1475 and D1490 removed the last superlinear term (the page-start
copy), and no book length shows another.

**Amdahl.** Fitting wall = a + b/k to the four minimums (`data/d1507/amdahl.txt`):

| Workload | Rust serial share a | Rust cap at infinite threads | Go serial share | Go cap |
|---|---:|---:|---:|---:|
| book12 | 57% | 1.74x | 61% | 1.65x |
| book48 | 55% | 1.80x | 58% | 1.73x |
| book192 | 56% | 1.80x | 57% | 1.74x |
| realistic12 | 67% | 1.49x | 71% | 1.42x |
| realistic48 | 66% | 1.53x | 69% | 1.45x |

The fit's `a` is wall time that no thread count reduces: book48 0.72 s of
1.30 (Rust), book192 2.99 s of 5.37. The 8-thread result (1.62x of 1.80x) is
already 90% of what the current executor split can give.

### 16.4 Node Wasm

`nome.wasm` against `nome-threads.wasm` at 2, 4 and 8 threads, Node 24, four
interleaved rounds, minimum wall (the median is within 1-12%):

| Workload | serial | 2 threads | 4 | 8 | x at 2 / 4 / 8 |
|---|---:|---:|---:|---:|---|
| book12 | 0.589 | 0.388 | 0.319 | 0.290 | 1.52 / 1.85 / 2.03 |
| book48 | 2.218 | 1.425 | 1.154 | 1.025 | 1.56 / 1.92 / 2.16 |
| book192 | 9.384 | 6.108 | 5.078 | 4.853 | 1.54 / 1.85 / 1.93 |
| realistic48 | 4.548 | 3.129 | 2.730 | 2.582 | 1.45 / 1.67 / 1.76 |

Serial Wasm is 1.70-1.75x Rust's serial wall (book48 2.22 s against 1.30 s);
at 8 threads it is 1.27x (1.03 s against 0.80 s). Wasm's speedup is larger
than native Rust's (2.16x against 1.62x on book48), and not all of it is
threading: `kin/scripts/wasm` builds the serial module with the default
nightly toolchain and the threaded one with stable, and a two-point Amdahl fit
of the threaded module's 2- and 8-thread walls puts its one-thread time at
1.96 s, 12% under the serial module's 2.22 s. Against that one-thread time the
8-thread speedup is about 1.9x, still above native's 1.6-1.7x; this sitting
does not explain the rest (a native book48 check minutes later, five
interleaved runs, gave 1.67x). The bytes agree at every count.

### 16.5 Where the 8-thread wall goes

Rust, main-thread wall timers on fbd2fe0d, median of four rounds at 8
threads, as shares of the instrumented wall (book48 1.29 s, book192 3.39 s,
realistic48 1.89 s). Timers nest, so rows are not additive. `PAR_FOR` is the
time the main thread spends inside the executor.

| Where | book48 | book192 | realistic48 |
|---|---:|---:|---:|
| `pj_project` (the projection) | 49% | 50% | 72% |
| of it, the text pass (`tp_text_pass_lift`) | 23% | 22% | 26% |
| of that, the serial adopt walk (`tp_text_pass_inc`) | 20% | 20% | 13% |
| of that, paragraphs the walk still breaks (`tp_paragraph`) | 10% | 11% | 14% |
| page-path layout (`pj_page_local`) | 6.5% | 8.5% | 0 |
| the frame path (`fl_run`) | 0 | 0 | 24% |
| outside `pj_project`, the style and box tables: `su_fill` | 7.1% | 7.8% | 6.1% |
| `sy_fill` | 5.5% | 6.0% | 5.1% |
| `gn_generate` | 3.6% | 4.0% | 4.0% |
| `cw_sheet` | 1.4% | 4.1% | 1.0% |
| `uf_viewport_settle` | 2.2% | 3.2% | 1.3% |
| everything outside `pj_project` and emit | 31% | 32% | 19% |
| `lo_layout_facts` (parallel rows, serial rest) | 3.3% | 2.8% | 2.0% |
| emit | 19.5% | 17.9% | 9.4% |
| of it, `ep_pages_colour` | 10.3% | 8.4% | 4.5% |
| paint inputs (`ep_tagged_paint_inputs`, serial) | 4.6% | 4.4% | 2.4% |
| page deflate (`ep_flush_window`, parallel) | 5.3% | 3.9% | 2.1% |
| `PAR_FOR`, all executor regions | 16.5% | 12.6% | 9.6% |

At one thread (same builds) the executor regions are 19.7%, 16.2% and 10.3% of
the wall, the text pass 36%, 31% and 37%, and emit 27%, 24% and 15%.

So 83-90% of the 8-thread wall is the main thread working alone. The serial
residual of a stock book, largest first: (1) the style and box tables outside
the projection, 31-32% together with the cascade and the viewport settle, of
which `su_fill` and `sy_fill` alone are 12-14%; (2) the text pass's adopt walk,
about a fifth of the wall, with the paragraphs it still breaks (the non-leaf
ones D1496's leaf-only rule does not lift) inside it; (3) emit's serial half,
12-13% (paint inputs, the page loop, the cross-reference and trailer);
(4) the page-path layout, 6.5-8.5%, which D1504 bounded at 8.5-9.8% saved
by parallel chapters before their own cost. For a realistic book the frame path
is the largest single serial piece (24% of the 8-thread wall, 17% of its
serial one).

### 16.6 Against SPEC §1.3

Chrome's per-document CPU is checkpoint 5's (not rerun): mixed 85.8 ms,
invoices 92.0, chromediff 83.7, book12 380, book48 1,366, book192 6,090,
realistic12 320, realistic48 1,258 ms. "x Chrome" is Chrome's CPU over nome's
serial CPU. "At 8 threads" is Chrome's CPU over nome's 8-thread wall, a
different quantity (the wall of a loaded machine against CPU), shown because
it is what a service with idle cores gets for one document's latency.

| Workload | Rust x Chrome | Go x Chrome | Rust at 8 threads | Go at 8 threads | goal (SPEC §1.3) |
|---|---:|---:|---:|---:|---|
| mixed | 18.0x | 11.4x | 17.2x | 11.8x | about 10x |
| invoices | 14.5x | 9.5x | 14.6x | 9.8x | about 10x |
| chromediff | 5.8x | 3.9x | 6.2x | 4.3x | (heavier documents) |
| book12 | 1.14x | 0.71x | 1.80x | 1.06x | 2x, staged toward 4x |
| book48 | 1.06x | 0.66x | 1.70x | 1.05x | 2x, staged toward 4x |
| book192 | 1.14x | 0.72x | 1.85x | 1.14x | 2x, staged toward 4x |
| realistic12 | 0.51x | 0.30x | 0.71x | 0.40x | none stated |
| realistic48 | 0.48x | 0.30x | 0.69x | 0.41x | none stated |

Rust is at 53-57% of the books goal serially and 85-93% of it at 8 threads; Go
is at 33-36% and 52-57%. The realistic books (tables, floats, footnotes, page
references through the frame path) are where nome is furthest from Chrome and
from any stated goal: the frame path alone is 17% of a realistic book's
serial time. In pages per second the 1k single-thread target is 29% reached in
Rust (287-297 on books, 151 realistic) and 18-19% in Go; at 8 threads the
Rust books are at 47% of it (466-478 pages/s).

SPEC §1.3 is unchanged: its 10x for short documents is true on Rust and, on
Go, true for mixed and 5% under for invoices (9.5x); its book number is a
target.

### 16.7 What is left in B21

Ranked by the share of the 8-thread wall they own, which is a ceiling, not
a gain (§14's PP6 and §13's PP4 each kept well under their share):

1. **The style and box tables** (31-32% of a book's 8-thread wall, 19% of a
   realistic book's; `su_fill` + `sy_fill` 12-14%, `gn_generate` 4%, `cw_sheet`
   1.4-4.1%, the viewport settle 2-3%). D1500 took the cheap half of
   `su_fill`; what is left is order-dependent (the cascade, style-sharing
   classes, generated content), so a gain here is a serial one and holds at
   every thread count.
2. **The text pass's serial adopt walk** (20% of a book's, 13% of a realistic
   book's; PP4 lifted the leaf paragraphs). Not sized beyond its share.
3. **The frame path** (realistic books: `fl_run` 17% serial, 24% of the
   8-thread wall; PP6's frame-path owner question, BA10's frame-path slice,
   which D1490 bounded at 6.5%): the largest single piece for the books nome
   is furthest behind on, and the only gap that is goal-sized.
4. **Emit's serial half** (12-13%, paint inputs 4.5% of it): the
   cross-referencing builders D1487 left serial.
5. **Page-path layout** (6.5-8.5%): PP6 as measured, at most 8.5-9.8% saved
   and not built (§14).
6. **The layout keyword memo** (about 0.5% of a serial book, as B21 recorded it) and **kin
   #3 S-E codegen** (a kin-repository change; not measurable from this
   sitting's data): last.

Threads are exhausted for the stock books: at 8 of 10 loaded cores the
executor split is at 90% of its own 1.8x cap. B21's next gain is serial work
at every thread count (items 1-3), not another executor slice, and none of it
is a small byte-identical step the way PP4 and PP5 were: each wants §13-§15's
measure-then-design treatment before any code.

## 17. Serial hot spots after checkpoint 6b (D1510)

§16.7 ranked the serial residual by its share of the 8-thread wall. This
section profiles the top two, the style and box tables and the text pass's
serial walk, line by line, for work a render does and does not need, before
any code. A gain here is serial and holds at every thread count. Raw profiles,
scripts and benchmark samples are in [data/d1510/](data/d1510/).

### 17.1 Method

- **Builds.** `kin/scripts/driver build` of main 1d28cd39 (D1507), and one
  tree a change. The benchmark harnesses are `bench/path10x/native.sh`'s
  (serial: no executor).
- **Line attribution, Go.** A copy of `smalldocsgo.go` with
  `runtime/pprof` (`data/d1510/goprof.go`), ten book48 renders and four
  realistic48 renders a process, default collector. Darwin's profiler
  over-weights system calls (§11), so `port.executionThreadID` is ignored.
- **Attribution, Rust.** macOS `sample` at 1 ms on an uninstrumented
  `stages.rs` build (`-C opt-level=3 -C codegen-units=1 -g`), three book192
  and three realistic48 renders a process, folded into inclusive shares by
  `data/d1510/incl.py` and into callers by `callers.py`. D1500's timers
  (`instrument.py`) give the call counts only: on Darwin each timer is a
  `thread_selfusage` call, and they were 12% of the samples of an
  instrumented book192, so their shares of small functions are inflated.
- **Measurement.** `bench/path10x/compare.py`, one warm-up and interleaved
  rounds, median retired instructions (`/usr/bin/time -l`, Go with
  `GOGC=off`) and CPU; every cell keeps its page and byte counts.

### 17.2 Where a serial book goes (Rust, inclusive share of samples)

| Where | book192 | realistic48 |
|---|---:|---:|
| the projection (`pj_project`) | 48.2% | 72.9% |
| the text pass (`tp_text_pass_lift`) | 32.4% | 38.8% |
| of it, the paragraphs (`tp_paragraph`) | 24.8% | 31.6% |
| of those, `cm_transform` (`text-transform`, every character) | 3.0% | 3.6% |
| of those, the first face lookup of an element (`tf_face_of`) | 2.4% | |
| the frame path (`fl_run`, plus `fg_adjust` in `pj_run`) | 0 | 17.9% + 5.0% |
| emit | 22.2% | 15.6% |
| the box tree (`Document::box_tree`: generated content, the table) | 13.9% | 6.3% |
| of it, the computed-text table (`Document::used`) | 9.1% | 3.8% |
| of that, style sharing's copies (`sy_fill`) | 4.8% | 2.6% |
| of that, the viewport settle (`uf_used_fill`) | 2.8% | |
| generated content (`gn_generate`) | 3.3% | 2.1% |
| the layout facts (`lo_layout_facts`) | 7.5% | 2.9% |
| the cascade (`Engine::cascade`) | 3.7% | |
| `kw_index` (keyword lookups, everywhere) | 5.3% | 3.1% |
| `ut_at` (computed-text row lookups, everywhere) | 4.1% | 2.4% |

### 17.3 Findings: the text pass

1. **`cm-transform` runs the case mapping on every character** (3.0% of a
   book, 3.6% of realistic48; Go: 0.53 s of book48's 18.4 s of samples, 77%
   of `tp-para-text-of`). A paragraph's text goes through it whatever its
   `text-transform`: for each character the case and width rules are asked,
   and then ICU's Greek state for the next character is set from
   `cm-ignorable` and `cm-cased`, two binary searches of the UCD class table.
   The state is read only by a Greek uppercase (`cm-greek-upper`). With
   `text-transform: none` (nearly every character of every document) the
   answer is the character and its owner. **Fixed in D1510.**
2. **`pa-retab` builds a line table for every paragraph** whose `tab-size`
   is positive (all of them, by default), one cell a character, to find the
   tabs again on wrapped lines, and finds none (Go: 0.11 s of 18.4 s, 0.6%).
   **Fixed in D1510.**
3. **`tf-face-of`'s first lookup of each element** (2.4% of book192): the
   memo is per element, so every element tokenizes its `font` texts and runs
   `fp-choose`, though elements of one style class ask the same question.
   A memo by the interned texts it reads would serve them all. Not built here
   (the key is five texts and the inherited weight; under 2.4%).
4. **`pa-context`** is asked about 355,000 times a book48 render (each box
   once a pass, again by the paragraph, again by the intrinsic folds), but
   costs about 0.2 µs a call; with no timer around it, it is under 1%.
   **`tp-inline-block-metrics`** (170,000 calls) returns at its first test
   for every box but an inline-level one. Neither is worth an arena of its
   own.
5. **What is left is the paragraphs' own work**: line fitting
   (`tp_para_lines` 9.3%), runs (5.0%), shaping (3.7%), the line index and
   intrinsic sizes. Each paragraph is broken about 1.2 times in a render
   (14,624 breaks against 21,385 replays and 11,569 geometry reuses in
   book48's three passes), so the cache already holds.

### 17.4 Findings: the style and box tables

1. **`sy-copy` walks each slot's writer distance up the tree** (`sy_fill`
   4.8% of book192, Go 1.6%): every node that shares its class's rows gets
   125 slots, and for each the writer is found by stepping `d` parents from
   the node, so a node three levels under the `<body>` that wrote its font
   walks 125 times. The ancestors are the same for every slot. Built,
   measured and not landed (§17.7).
2. **The sparse footer's second build** (`su_row_text`/`su_value`, 1.2%):
   the `used()` after generated content rebuilds every node's optional
   values, not only the new nodes'. Building only the new nodes would be
   correct only if no older node's answer can change, which a wrapper that
   re-parents existing nodes (`::first-letter`) can break. Not built.
3. **`kw-index` everywhere** (5.3%): `ut-word` re-reads an interned
   text's keyword on every call (the layout facts, page geometry, edges,
   `ut-rtl`, `ut-white-space`), and only BA8's memo callers keep the answer.
   A memo keyed by the text's start needs an arena in every reader. Not
   built; the largest item in this section, and spread over thirty callers.
4. **`ut-at`** (4.1%): called from per-box readers (paint inputs,
   `ut-blank`, `ut-container-type`, `ht-active`, `ut-clip-active`, `uf-mark`);
   a slot past the dense 125 is a binary search of the sparse footer, and a
   dense one a read at a random node of an arena of 375 cells a node (74 MB
   for book48's 49,461 nodes). Its count, not its length, is the cost. Not
   built.
5. **`gn-generate`** (3.3%: `gn-li-values` parses `display` and the counter
   properties of every element) and **the viewport settle** (2.8%) are
   order-dependent and under the bar for this section.

### 17.5 Findings: the frame path (ranked, not built)

Realistic48, Rust samples (`fl_run` 17.9% and `fg_adjust` 5.0% of a serial
render, 5 rounds):

1. **Each frame's layout** (`fl_layout` → `bl_layout_body`, 11.1%): the
   layout itself, a page at a time; BA10's frame-path slice (D1490's ≤6.5%)
   is the known cut.
2. **The layout model rebuilt twice a frame** (`fg_layout_model` 7.1%: 4.1%
   from `fg_adjust`, 3.0% from `fl_run`): with tables or tracks and a width
   other than the nominal one, it restores the whole model from the raw copy
   (`fg_restore` 4.7%, every box's head, `mm_head_at` 2.0% of it) and redoes
   the table and track widths, for each distinct frame geometry, in both
   callers. Keeping the restored model across the two, or restoring only the
   boxes the frame holds, is the largest waste in the path.
3. **The footnote area's style** (`fa_style` 1.8%, `fa_box` 1.7%): a small
   DOM and box model built from the `@footnote` rules once a page, though the
   pages of a chapter share one rule set; a memo by the page's margin
   context would serve them.
4. **Growth** (`finish_grow`/`realloc` 0.7% inside `fl_run`, 3.3% overall
   in realistic48): arenas grown a push at a time.

### 17.6 D1510: the characters no mode touches

`cm-transform` copies a character whose mode is nought below its language
bits (no case, no width, no kana) with its owner, and sets no Greek state for
it when the paragraph has no Greek uppercase (`cm-plain`, the one rule that
reads the state). `pa-retab` returns nought before it builds its line table
when the paragraph holds no tab. Both answers are the old ones by
construction. Laws: `casemaptest`'s plain-character case (an untransformed
`ε` before a Greek-uppercase `ή` still puts it in a word, Η, and a space does
not, Ή; plain characters around `ß` keep their owners). Three mutants turn
`bb unit` red ([data/d1510/mutations-d1510.txt](data/d1510/mutations-d1510.txt)).

Median retired instructions (G) and CPU of three interleaved rounds after a
warm-up, main (1d28cd39) against D1510; every cell's bytes are the same:

| Workload | Rust instr | Δ | Rust CPU Δ | Go instr | Δ | Go CPU Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.573 → 4.418 | -3.4% | -3.4% | 7.662 → 7.410 | -3.3% | -3.8% |
| book48 | 17.816 → 17.222 | -3.3% | -3.4% | 29.712 → 28.701 | -3.4% | -3.0% |
| book192 | 73.605 → 71.048 | -3.5% | -3.2% | 122.249 → 118.331 | -3.2% | -1.4% |
| realistic12 | 9.157 → 8.868 | -3.2% | -2.8% | 16.002 → 15.521 | -3.0% | -2.2% |
| realistic48 | 37.131 → 35.922 | -3.3% | -4.8% | 63.903 → 61.926 | -3.1% | -3.1% |
| mixed (200) | 12.313 → 12.219 | -0.8% | +0.8% | 21.091 → 20.894 | -0.9% | -0.4% |
| invoices (100) | 8.007 → 7.950 | -0.7% | +0.2% | 13.796 → 13.693 | -0.7% | -0.4% |

The small documents' CPU cells are inside the sitting's spread (load 7-12);
their instructions fall 0.7-0.9%.

### 17.7 Built and not landed: `sy-copy`'s ancestors found once a node

`sy-copy-anc` kept the node and its ancestors up to the deepest distance
asked in a scratch arena `sy-fill` hands every copy, so a slot's writer was
one read, and read the representative's rows from its first slot's offset.
Same bytes. Against D1510 (three rounds, median instructions): Rust book12
+0.1%, book48 +0.4%, book192 -0.1%, realistic12 +0.5%, realistic48 +0.1%,
mixed -0.1%, invoices -0.3%; Go book12 -0.9%, book48 -1.0% (the rest of the
Go rounds were stopped there). Rust's optimizer had already made the walk
cheap; what `sy_fill`'s 4.8% pays for is the 375 cells a node it writes and
the classification's hashes, which no change of the walk reaches. Under the
bar in the host the books are measured on, so not landed
([data/d1510/bench-sycopy-not-landed.txt](data/d1510/bench-sycopy-not-landed.txt)).


## 18. Three serial cuts from §17's ranking (D1515–D1517)

§17.3–§17.5 ranked what was left after D1510 and built none of it. This
section re-profiles main (61c8a08e, D1510) the same way (§17.1: Rust `sample`
at 1 ms on an uninstrumented `stages.rs` build with `-g`, folded by
`data/d1510/incl.py` and `callers.py`), writes the plan, and builds the three
largest items that are byte-identical by construction, one commit each.
Profiles, probes and benchmark samples are in [data/d1515/](data/d1515/).

### 18.1 The plan, from a fresh profile

A probe build that printed each call's arguments counted what the frame path
does on realistic48 (394 pages, 5 rounds): `fg-layout-model` runs 11 times
(once in `fl-run` and once in `fg-adjust` each round, once more in
`fg-windows`), every time at the nominal width (`fg-rewidth`) over a model of
4.4 million cells; `fa-style` runs 1,972 times, once a page each round, for
four distinct answers (the first page and the left and right pages, all the
same size).

| Item (§17) | Where the time is (fresh profile) | Plan | Byte-identical because |
|---|---|---|---|
| The frame model rebuilt (§17.5.2) | realistic48: `fg_layout_model` 7.6%, of it `fg_restore` 5.0%: the model copied a cell at a time into an empty arena (`grow_one`/`realloc` 0.8%, `vm_copy`), and `bm-at`'s `bm-count` (the meta header, `mm_head_at` 1.5%) asked for every cell it reads | D1515: copy with one `cells-append`; ask `bm-count` once a restore (`fg-at`) | the same cells are written; `fg-at` is `bm-at` with its count passed in |
| The two rebuilds a frame | `fg_adjust` 5.2% (its own `fg-layout-model` over a different source, `fg-content`'s copy of the model) | not built: the two sources differ by `bl-content-walk`'s writes, so one model for both needs an argument this section does not have | — |
| The footnote area's style (§17.5.3) | `fa_style` 1.6% (with `fa_box`) | D1516: a memo in `fl-run` keyed by the page's name, margin context, width and height | those four and the run's own arguments are everything `fa-style` reads |
| `ut-at` (§17.4.4) | book192: `ut_at` 4.7%, most of it the sparse slots' binary search (`ep_tagged_paint_inputs`, `ut_container_type`, `ut_blank`, `ut_clip_active`, `ht_active`, `ut_isolation`), for slots most documents never set | D1517: ask the presence table (`ut-sparse-count`) first; a count of nought is no row | a slot no sparse row names cannot be found by the search |
| `kw-index` (§17.4.3) | book192 5.5%, realistic48 3.2%, over 30 callers (`lo_facts_row` 64 of 419 samples, `pj_page_geometry` 36, `ut_rtl` 34, `lo_positioned_rows` 34, `ut_white_space` 30, ...) | not built (§18.5) | — |
| `tf-face-of` (§17.3.3) | book192 2.2% | not built (§18.5) | — |

Every row below is three interleaved rounds after a warm-up
(`bench/path10x/compare.py`, the D1510 configuration `data/d1510/mkcfg.py`),
median retired instructions in billions and median CPU seconds, each change
against the commit before it; every cell's pages and bytes are the same.

### 18.2 D1515: the frame model restored without a push a cell

`fg-copy` (the model's copy for each frame, `fg-raw`'s raw copy, `fg-bands`'
and `fg-windows`' base) is one `cells-append` into the emptied arena, where
it pushed 4.4 million cells one at a time into an arena grown from empty.
`fg-restore` and `fg-track-inputs` read the raw and source models through
`fg-at`, which is `bm-at` with the model's box count passed in: `bm-count`
reads the meta header (`mm-row-count`, `mm-head-at`) and was asked about ten
times a box, every box, every frame. Both are the old cells by construction.
After it, `fg_layout_model` is 4.3% of realistic48 (from 7.6%), `fg_restore`
1.8% (from 5.0%), and `mm_head_at` under it 0.6% (from 1.5%)
([data/d1515/sample-realistic48-d1515.txt](data/d1515/sample-realistic48-d1515.txt)).

| Workload | Rust instr | Δ | Rust CPU Δ | Go instr | Δ | Go CPU Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.404 → 4.415 | +0.2% | +1.8% | 7.424 → 7.428 | +0.1% | +2.0% |
| book48 | 17.211 → 17.253 | +0.2% | +0.3% | 28.693 → 28.703 | +0.0% | +0.9% |
| book192 | 71.071 → 71.040 | -0.0% | +0.9% | 118.348 → 118.326 | -0.0% | +0.6% |
| realistic12 | 8.896 → 8.606 | -3.3% | -0.8% | 15.523 → 14.792 | -4.7% | -7.1% |
| realistic48 | 35.828 → 34.415 | -4.0% | -5.3% | 61.922 → 59.045 | -4.6% | -8.2% |
| mixed (200) | 12.212 → 12.210 | -0.0% | +0.1% | 20.896 → 20.893 | -0.0% | +0.6% |
| invoices (100) | 7.958 → 7.956 | -0.0% | +2.7% | 13.694 → 13.697 | +0.0% | +0.7% |

Only the realistic books take the frame path (footnotes); the rest do not
run this code, and their CPU cells are the spread of a loaded machine (load
6-12). Three mutants turn `bb unit` red: the last box read as past the count
and the copy one cell short through `flowpagetest`'s frame laws, and the
source read as an empty model through a new law (an `auto` border-box width
an intrinsic algorithm assigned in the source is kept at the physical width),
which the old laws let survive
([data/d1515/mutations-d1515.txt](data/d1515/mutations-d1515.txt)).

### 18.3 D1516: the footnote area's style once a page kind

`fl-run` styles the footnote area through `fl-area-style`, a memo of at
most 32 rows: the page's name, its margin context (`mg-context`: first, left
or right, the one thing `fa-style` and `fa-box` read the page number for), its
width and height, `fa-style`'s answer and its nine info cells. Every other
input of `fa-style` is the run's own, so the answer is `fa-style`'s by
construction. realistic48 now styles the area four times a round instead of
394. The law (`footflowtest`) overwrites a kept row's width cell and shows
that only a page with the same four inputs takes it (page 4 shares page 2's
context; another name, context, width or height is styled anew) and that a
run keeps at most 32 rows; three mutants (the width or the context left out
of the key, no cap) turn `bb unit` red.

| Workload | Rust instr | Δ | Rust CPU Δ | Go instr | Δ | Go CPU Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.416 → 4.417 | +0.0% | -0.8% | 7.409 → 7.410 | +0.0% | +0.7% |
| book48 | 17.217 → 17.229 | +0.1% | +1.6% | 28.697 → 28.701 | +0.0% | -0.3% |
| book192 | 71.041 → 71.128 | +0.1% | -0.4% | 118.273 → 118.284 | +0.0% | +0.9% |
| realistic12 | 8.604 → 8.439 | -1.9% | -2.2% | 14.782 → 14.516 | -1.8% | -1.7% |
| realistic48 | 34.466 → 33.797 | -1.9% | -3.1% | 59.163 → 58.029 | -1.9% | -4.4% |
| mixed (200) | 12.177 → 12.203 | +0.2% | +2.6% | 20.896 → 20.901 | +0.0% | +2.1% |
| invoices (100) | 7.940 → 7.947 | +0.1% | -0.1% | 13.704 → 13.715 | +0.1% | +6.2% |

### 18.4 D1517: a sparse slot no row names, answered without a search

`ut-at` of a slot past the dense 125 now goes through `ut-at-sparse`, which
reads the presence table's count for the slot in place (`ut-sparse-count`'s
answer: the table is 63 cells wide, or 64 with the backdrop count) and answers
-1 for a count of nought before the binary search. A slot no sparse row names
cannot be found by the search, so the answer is the search's by
construction; a slot the table does not cover (below 128, or past it, B14's
emphasis slots) and a tail of any other width are searched as before. Most
nodes ask most sparse slots (`ut-container-type`, `ut-blank`,
`ut-clip-active`, `ht-active`, `ut-isolation`, the tagged paint inputs) and
hold none, and each search was about 17 dependent reads across a book's
half-million sparse cells: `ut_at` falls from 4.7% to 2.6% of a Rust book192
([data/d1515/sample-book192-d1517.txt](data/d1515/sample-book192-d1517.txt)).
The law (`usedtexttest`) builds a sparse part with and without a presence
table and with a ten-cell tail that is not one, and zeroes a slot's count to
show it is read first; three mutants (a slot counted once skipped, a slot
counted nought searched, any tail width taken for a table) turn `bb unit` red.

The work saved is memory latency more than instructions, so CPU moves more
than the instruction count:

| Workload | Rust instr | Δ | Rust CPU min Δ | Go instr | Δ | Go CPU min Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.417 → 4.409 | -0.2% | -5.2% | 7.407 → 7.348 | -0.8% | -0.1% |
| book48 | 17.211 → 17.102 | -0.6% | -1.3% | 28.707 → 28.401 | -1.1% | -2.6% |
| book192 | 71.173 → 70.440 | -1.0% | -2.0% | 118.316 → 116.878 | -1.2% | -1.4% |
| realistic12 | 8.444 → 8.410 | -0.4% | +0.2% | 14.526 → 14.431 | -0.7% | +2.5% |
| realistic48 | 33.806 → 33.619 | -0.6% | -1.8% | 57.976 → 57.478 | -0.9% | -0.6% |
| mixed (200) | 12.207 → 12.243 | +0.3% | +0.3% | 20.882 → 20.898 | +0.1% | -0.1% |
| invoices (100) | 7.971 → 7.996 | +0.3% | -1.0% | 13.692 → 13.696 | +0.0% | +1.3% |

Two forms were measured first and not landed: the search guarded by a call
of `ut-sparse-count` inside `ut-at` (Rust book192 -0.4%, Go -1.0%;
[data/d1515/bench-d1517-not-landed-search-first.txt](data/d1515/bench-d1517-not-landed-search-first.txt)),
and the count read in place inside `ut-at` (Rust book192 -1.0%, Go -1.2%, but
Rust's small documents +0.6%, `ut-at` no longer small;
[data/d1515/bench-d1517-not-landed-inline.txt](data/d1515/bench-d1517-not-landed-inline.txt)).
Moving the sparse half into its own function keeps the dense read small and
halves the small documents' cost (+0.3% Rust, +0.0-0.1% Go); the books gain
0.6-1.2% of instructions and 1.3-2.6% of CPU. It sits at the 1% bar on its
target workloads and is one function, so it lands.

### 18.5 Not built, and why

1. **The second model a frame** (`fg_adjust`, 3.3% of realistic48 after
   D1515). `fl-run` restores the model from the projection's `model`;
   `fg-bands` and `fg-windows` restore it from a copy that `fg-content` has
   already walked (`bl-content-walk` writes settled percentages, atomic
   inline sizes, picture sizes, aspect-ratio heights and gap plans into it).
   Nothing makes the two results the same, so handing `fl-run`'s model to `fg-adjust` is a semantic change
   that needs its own argument (or `fl-run` restoring from the walked copy
   too, which moves its bytes). Each round still restores the model twice;
   after D1515 each restore is about 0.2% of a realistic48 render.
2. **`kw-index`** (book192 5.5%, realistic48 3.2%; thirty callers, the top
   five `lo-facts-row`, `pj-page-geometry`, `ut-rtl`, `lo-positioned-rows`
   and `ut-white-space`, [data/d1515/sample-book192-main.txt](data/d1515/sample-book192-main.txt)).
   A call is already cheap (length first, a byte at a time); the cost is
   the count. The two clean designs are both wider than this section: a
   keyword id interned with each text (a fourth cell a dense row, `ut-stride`
   3 → 4, or a prefix before each interned text in the blob) has to be
   written by every producer of a `(t, rows)` pair (the used table, the
   sparse footer, `mg-root-rows`' margin tables, `fp-root-row`'s note rows)
   and changes the arena every host and test reads by stride; one memo arena
   kept beside the used table has to be passed to every reader. A memo in
   `lo-layout-facts` alone (BA8's `ut-word-memo` pattern) reaches at most
   1.3% of book192. Next step: the stride-4 design, measured first on the
   used table's build cost.
3. **`tf-face-of` by style class** (book192 2.2%). The first lookup of an
   element reads its five font texts, its parent's inherited weight and,
   through `tf-redirect`, the derived-face key (variation settings, synthesis,
   optical size from the element's font size). A memo keyed by the style
   class is only sound when the class covers all of those, and the face memo
   (`tf-memo-*`) is laid out by node count with modules appending after it,
   so a keyed region needs an arena of its own passed to the text pass.
   Under 2.2% and not built.

### 18.6 Together

Against main (D1510), by the medians above chained: realistic48 35.83 → 33.62
billion instructions in Rust (-6.2%) and 61.92 → 57.48 in Go (-7.2%),
realistic12 -5.5% and -7.0%; book192 -1.0% and -1.2%, book48 -0.3% and
-1.0%, book12 +0.1% and -0.7%; small documents +0.4-0.5% in Rust (D1516's
and D1517's +0.2-0.3% each: D1516's code does not run on them, so that is
code layout; D1517 adds a call to every sparse ask) and +0.1% in Go. Same bytes throughout: the remote inventory of the three together
(§18 rows in ROADMAP) found every one of 1,799 inputs byte-identical in all
four hosts. What is left of §17.5 for the realistic books is the layout itself
(`fl_layout`, 12.7%) and the second model a frame (§18.5.1).


## 19. §18.5's three items, measured (D1520, D1521)

§18.5 ranked three serial items and built none: `kw-index` (5.5% of a Rust
book192), `tf-face-of` by style class (2.2%) and the second frame model
(3.3% of realistic48). This section writes the plan for each from a fresh
profile of main (95aa879c, D1517; the §17.1 method), builds what the plan
says is byte-identical by construction, and lands what moves its targets by
about 1% or more. Profiles, probes, patches and benchmark samples are in
[data/d1520/](data/d1520/).

### 19.1 The plan

| Item | Fresh profile (Rust book192, 3 renders) | Design measured | Byte-identical because | Lands if |
|---|---|---|---|---|
| `kw-index` | 4.4% (469 of 10,654 samples), 30 callers, `lo_facts_row` 62, `lo_positioned_rows` 49, `pf_rows_job` 38, `ut_rtl` 36 | first: a perfect hash a table, built by `nome.lang/keywords`, so a call compares one word instead of walking the table; then the ceiling of a keyword id kept with each text | the slot holds the only word the folded, trimmed text can equal, its first index | ≥1% on books, small documents ≤ +0.3% |
| `tf-face-of` | 1.5%, of it `tf_face_base` 1.2% (`fp_selected`, the tokenizer) | D1521: `tf-face-base`'s answer kept by its inputs in a table in the face memo | `fp-choose` reads the face set, the inherited weight and four interned texts, and nothing else | ≥1% on books |
| the second frame model | realistic48 3.3% (§18.5.1) | none without an argument that `fg-adjust`'s model is `fl-run`'s | — | — |

A probe build counted the calls (data/d1520/probe-kw-index-book192.txt):
a book192 render calls `kw-index` 16,465,878 times for 85 distinct
questions (blob, start, end, table), walking 60.5 million table words, 3.7
a call. Box-length (`auto none thin medium thick`, 5.4 million calls),
border style (1.1 million), overflow (1.1 million) and position (0.8
million, every one a miss: `static` is in no table) lead.

### 19.2 D1520: `kw-index`, measured and not landed

**The hash.** `nome.lang/keywords` found, for every one of the 77 tables,
factors `a b c` and a mask putting no two words in one slot of
`(first*a + second*b + last*c + length) & mask` (first, second and last of
the folded bytes; `dotted` and `dashed` share their first, last and length),
and `kw-index` asked that slot and compared its one word. `kwtabletest`
checked it against the walk on every word of every table asked of every
table, as it is, trimmed, upper-cased, a byte short at either end and a byte
long: no disagreement. Same bytes everywhere, but more instructions
(data/d1520/bench-d1520-hash-not-landed.txt, against main, 3 rounds):

| Workload | Rust instr Δ | Go instr Δ |
|---|---:|---:|
| book12 / book48 / book192 | +0.28 / +0.30 / +0.47% | +0.14 / +0.11 / +0.15% |
| realistic12 / realistic48 | +0.28 / +0.35% | +0.14 / +0.17% |
| mixed / invoices | +0.20 / +0.17% | +0.07 / +0.11% |

The walk was never the cost: a miss stops at each word's length (about
four compares) and a hit compares its word's bytes either way, and the hash
adds three folds, three multiplies and five reads to every call. Not landed;
the patch is [data/d1520/kw-hash-not-landed.patch](data/d1520/kw-hash-not-landed.patch).

**What a call costs.** A build whose `ut-word` called `kw-index` twice (the
first call's arguments and answer through `black_box`) ran 2.0-2.2 billion
more instructions on book192 (+2.9%) and 0.21 s more CPU (+3.9%)
([data/d1520/kw-index-doubled.txt](data/d1520/kw-index-doubled.txt)): at
least 120 instructions a call (122 if all 16.5 million went through
`ut-word`), at nearly the program's own rate, so the second
call, with its row and text in cache, costs what the first does. The work is
instructions (trimming, the length test, the byte compare with its fold and
two bounds checks a byte), not the dense row's cache miss, and the only way
to remove it is not to make the call: a word kept once a text. That is
§18.5.2's design, and this measurement is its ceiling: at most about 3% of
a book's instructions (the `ut-word` share; `ut-rtl` and the rest that call
`kw-index` directly add to it).

**What the id would cost.** The dense rows are written in one place
(`su-fill`'s loop in `nome.substitute`: `su-intern`'s start, the
length, the writer) and copied in another (`sy-copy`, which hard-codes
three cells a slot), and read by 30-odd readers through `ut-at`; the sparse
footer (five cells a row), `mg-root-rows`' margin tables, `fp-root-row`'s
note rows, `footpara`'s local rows and about ten test files build their own.
A fourth cell a dense row grows book192's table by a third (49,461 nodes of
book48 hold 74 MB at three cells; the fill and `sy_fill`'s copies, 3.6% of
a book192, write a third more), for a saving of at most the 3% above, and
the small documents pay the wider table while asking few words. A word id
interned with the text (`su-intern` keeps one per distinct text, so the id
is asked once a text) is the cheap half; carrying it to the readers is the
expensive one. Not built: the next step is the fourth cell's cost alone
(the stride grown, the cell written as -1, no reader changed), measured on
small documents first; if it is under 0.3% there, the id is worth building.

### 19.3 D1521: the base face kept by its texts

`tf-face-of` asked `tf-face-base` once an element a projection (the face
memo's per-element answer), and `tf-face-base` tokenized the element's
`font-family`, `font-weight`, `font-style` and `font-stretch` texts and ran
`fp-choose` over the face set. Its inputs are the face set (`ff`, `fnm`,
`ftx`, built with the memo by `tf-face-set` and kept as long), the parent's
computed weight and the bytes of the four texts, which are interned in the
table's blob: a (start, length) pair names its bytes for as long as the
table, and a memo is laid out for one table. So the answer is a function of
nine numbers, and elements of one style class share them.

`tf-memo-init` lays out 61 more rows of ten cells after the missing-glyph
list: the four (start, length) pairs, the inherited weight and the face,
empty with a face of -1. `tf-face-base` hashes the nine, probes up to four
rows from the key's own, answers from the row that holds the key, and
otherwise chooses and writes the key into the first empty row (or the
key's own when the four are full). A memo shorter than the table asks
`fp-choose` as before. Book192 asked `fp-choose` 111,593 times a render and
now asks it 13 times; realistic48 32,824 times, now 17
(data/d1520/probe-tf-face-base.txt). A first build with 64 direct-mapped
rows missed 2,080 times on realistic48, two keys sharing a row and evicting
each other page after page; the probe is why it misses no more than 1,024
direct-mapped rows would.

The law (`textfacestest`'s `test-the-base-face-is-kept-by-its-texts`)
plants every row with one key and a face that is not its answer: two
elements with that key take the planted face wherever they hash, and three
whose key differs in one cell (a family one byte longer at the same start,
no weight, a parent of 300) are chosen anew. Three mutants (the inherited
weight left out of the key, the texts' lengths left out, the family alone
compared) turn `bb unit` red
([data/d1520/mutations-d1521.txt](data/d1520/mutations-d1521.txt)).

Median retired instructions (G) and CPU of three interleaved rounds after a
warm-up, main (95aa879c) against D1521 (load 3.7-4.0); every cell's bytes
are the same:

| Workload | Rust instr | Δ | Rust CPU Δ | Go instr | Δ | Go CPU Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.395 → 4.307 | -2.0% | +1.3% | 7.351 → 7.194 | -2.1% | +1.1% |
| book48 | 17.104 → 16.748 | -2.1% | -2.8% | 28.399 → 27.789 | -2.1% | -2.3% |
| book192 | 70.491 → 69.001 | -2.1% | -4.1% | 116.797 → 114.380 | -2.1% | -2.0% |
| realistic12 | 8.398 → 8.317 | -1.0% | -0.5% | 14.410 → 14.226 | -1.3% | -1.8% |
| realistic48 | 33.655 → 33.240 | -1.2% | -0.4% | 57.452 → 56.741 | -1.2% | -1.2% |
| mixed (200) | 12.236 → 12.105 | -1.1% | -0.9% | 20.889 → 20.696 | -0.9% | -1.8% |
| invoices (100) | 7.981 → 7.877 | -1.3% | -2.1% | 13.696 → 13.527 | -1.2% | -3.1% |

More than the profile's 1.2%: `fp-choose` and its tokenizing are partly
inlined into `tf_face_of` and partly attributed to `csstokens` and
`fontmatch`. The small documents gain about as much: their elements, like
a book's, share a handful of keys, and the table's 610 cells a memo cost
less than the choices they save. The first build's numbers
(64 direct-mapped rows) were the same within 0.2%
([data/d1520/bench-d1521-first-build-64-rows.txt](data/d1520/bench-d1521-first-build-64-rows.txt)).

### 19.4 The second frame model: not built

§18.5.1 stands. `fg-adjust` lays out a model per frame geometry from
`fg-content`'s walked copy of the projection's model (`fg-windows`,
`fg-bands`), `fl-run` one from the model itself; `fg-restore` keeps every
cell of its source but the edges and the style sizes it rewrites from the
raw copy, so the walk's writes (settled percentages, atomic inline sizes,
picture sizes, aspect-ratio heights, gap plans) reach one model and not the
other. Handing `fl-run`'s model to `fg-adjust` needs `fg-content` to be
idempotent over a restored model, which no law states and this section did
not prove. Not built.

### 19.5 What is left

- **`kw-index`'s calls** (§19.2): at most about 3% of a book's
  instructions, and only a word kept once a text removes them. The fourth
  dense-row cell's cost, measured alone on the small documents, decides it.
- **The second frame model** (§19.4): an equivalence argument first.
- **The layout itself** on the frame path (`fl_layout`, 12.7% of
  realistic48), BA10's frame-path slice.

## 20. The fourth dense-row cell, measured alone (D1525)

§19.2 left one measurement before building a keyword id kept with each
text: the fourth dense-row cell's cost alone, with the bar set before it was
taken -- build the id only if the small documents regress by no more than
0.3% and the projected net on books is at least 1.5%. Data in
[data/d1525/](data/d1525/).

### 20.1 The build

`ut-stride` 3 → 4, and every producer of computed-text rows writes the
fourth cell: `su-fill`'s dense loop (-1), `sy-copy` (stride from
`ut-stride`, the source's fourth cell copied), `su-footer-kept` and
`su-footer-key`'s dense length, `mg-row-bytes` and `mg-row-initial` (-1),
`mg-row-copy` and `mg-clone-rows` (the source's cell), `fp-root-row`'s
note rows and its area padding. No reader changed. Nothing else in kin or
the hosts hard-codes the stride for production rows (the test builders do,
and were left: this build was for timing). Every workload's bytes are the
same ([stride4-not-landed.patch](data/d1525/stride4-not-landed.patch)).

### 20.2 What it costs

Median retired instructions against main (ddccbc20), three interleaved
rounds after a warm-up, Go with `GOGC=off`
([bench-stride4.txt](data/d1525/bench-stride4.txt)):

| Workload | Rust instr Δ | Go instr Δ |
|---|---:|---:|
| book12 / book48 / book192 | +0.69 / +0.41 / +0.57% | +0.36 / +0.33 / +0.36% |
| realistic12 / realistic48 | +0.73 / +0.73% | +0.37 / +0.35% |
| mixed (200) | +0.29% (+0.17% over 7 rounds) | +0.18% (+0.16%) |
| invoices (100) | +0.39% (+0.51% over 7 rounds) | +0.23% (+0.19%) |

Rust's invoices are over the bar: over seven rounds their samples do not
overlap (main 7.854-7.888 G, stride 4 7.887-7.918 G). Every row is a third
wider, so the fill, `sy-fill`'s copies and the reservation write a third
more, and an invoice is mostly rows: few words asked of many nodes.

### 20.3 What it would buy

D1520 measured `ut-word`'s calls on book192 only. The same probe (each
`ut-word` calls `kw-index` twice, the first through `black_box`), on every
workload, in Rust ([kw-index-doubled-all.txt](data/d1525/kw-index-doubled-all.txt)):

| Workload | `ut-word`'s calls, instructions | CPU |
|---|---:|---:|
| book12 / book48 / book192 | 2.85 / 3.15 / 3.02% | 2.0 / 3.0 / 4.0% |
| realistic12 / realistic48 | 2.01 / 1.93% | 0.8 / 2.5% |
| mixed / invoices | 2.19 / 2.82% | 2.5 / 0.6% |

§19.2's reason for measuring the small documents first -- that they pay the
wider table "while asking few words" -- does not hold: an invoice asks
`ut-word` for about as large a share of its instructions as a book does.
If an id read replaced each call at about a tenth of its cost (the cell and
a (table, id) lookup against the ≥120 instructions of a call), the
projected net in Rust is about 2.0-2.3% on books, 1.8-2.0% on the small
documents and 1.0-1.1% on realistic books, before the direct `kw-index`
callers (`ut-rtl`, `ul-box-edge`, `lo-facts-row` and the rest of §19.1's 30)
are converted too. Go's cell costs half Rust's; its calls were not probed.

### 20.4 Decision: not built

By the bar set in advance, the id is not built: the cell alone costs Rust's
invoices 0.4-0.5%, over 0.3%, though the projected net on books (about 2%)
passes. §20.3 says the bar measured the wrong thing (the cell against no
gain, when the small documents gain as much as the books from the id), so
the measurement goes back to the owner rather than being read as "never".
No code changed.

### 20.5 What is left

- **The keyword id** (§19.2, §20.3): a projected net of about 2% on books
  and small documents, 1% on realistic books, in Rust. Built, it would be:
  the id interned once a distinct text (`su-intern`'s chain record), the
  fourth cell written by every producer in §20.1 and rewritten where a row's
  text is (`ul-settle-row`, `fp-word`), a (table, id) map in
  `nome.kwtable` so `ut-word` reads a cell and a table, a law that every
  row's id answers `kw-index` of its text for every table, and the test
  builders' hard-coded strides. A side arena of ids by text start would
  avoid the wider rows but has to be carried to every reader with the text
  blob, which is the expensive half §19.2 named.
- **The second frame model** (§19.4) and **the frame-path layout** (§19.5)
  stand.

## 21. The keyword id kept with each text (D1526)

§20 measured the fourth dense-row cell against no gain and returned the
decision; the owner's coordinator read §20.3 (the small documents spend as
large a share on `ut-word`'s calls as the books) as a projected net gain on
every workload and asked for the id built, landed only if the final build is
fewer instructions on EVERY workload, Rust and Go, and byte-identical. Data
in [data/d1526/](data/d1526/).

### 21.1 The build

- **The ids.** `nome.lang/keywords` numbers every distinct word of every
  table from 1 in the order it first appears (0 is no word: 242 distinct words
  over 77 tables) and lays out after the words each id's first (table,
  index) and a map, a row of `D + 1` a table, from an id to the word's index
  in that table or -1 (`kw-words` grows from 3,551 to 22,749 cells). The
  layout's header names where the map starts and its row width, so
  `kw-of-id` is three reads. `kw-id` (over a blob) and `kw-id-bytes` (over an
  owned buffer, which Java and C# would copy to view) trim and fold as
  `kw-index` does and answer the id of the word the span equals. So
  `kw-of-id table (kw-id text)` is `kw-index text table` for every table: the
  id names the one word the trimmed, folded text can equal, and a table holds
  that word at the index `kw-index`'s walk finds first, or not at all.
- **The fourth cell.** `ut-stride` is 4: start, length, writer, keyword id.
  `su-intern`'s chain record is (start, length, next, id), the id -1 until
  `su-fill` asks it, once a distinct text, over the text's length without
  its registered-length suffix (the length the row carries).
  Every producer writes the cell: `su-fill`'s dense loop (from the record),
  `sy-copy` (the representative's), `mg-row-bytes` (`kw-id-bytes` of the
  value), `mg-row-initial` (its cache grows to (start, length, id) a slot),
  `mg-row-copy` and `mg-clone-rows` (the source row's), `fp-root-row` (the
  margin rows') and its area padding (0); and every rewrite of a dense row's
  text writes it again: `fp-word`, and `ul-settle` after `ul-settle-row`
  settles a dense row. The sparse rows keep five cells and no id.
- **The readers.** `ut-word` reads `kw-of-id` of the cell (`ut-row-word`; a
  slot past the dense 125 still asks `kw-index`), so every one of its callers
  and `ut-word-memo`'s (whose memo is no longer written) are converted at
  once. Of the direct `kw-index` callers, those that ask a row's whole text
  read the id: `ul-word` (box-length, 5.4 million calls a book192), `ul-align`,
  `ut-writing-mode` and `ut-text-combine-upright`; two that walk a text's
  words (`tp-decoration-lines`, `lo-grid-flow`) take a text that is one
  keyword from its id (`ut-row-kw`) and walk only the rest. Callers that ask
  a word inside a list (`background-*`, `text-autospace`, positions) are
  unchanged.
- **Tests.** The ten test builders that wrote three cells a row write four,
  and `ut-ids-refresh` writes their ids once a builder has its text;
  `cssbreaktest` and `mathtest`'s literal offsets (1125, 750) are four-cell.

### 21.2 Laws, the check build, mutants

- `kwtabletest`'s `test-a-keyword-id-answers-kw-index-for-every-table`: every
  word of every table, upper-cased with white space around, has an id whose
  `kw-of-id` is `kw-index` of the same span for all 77 tables, and the word
  with a byte more has id 0, every table's -1; `kw-id-bytes` agrees with
  `kw-id`; each id's own word is that id.
- `substitutetest`'s `test-every-filled-row-holds-its-keyword-id`: three
  siblings of one style class (two copied by `sy-copy`) under a flex parent,
  `su-fill`ed: no dense row's id differs from `kw-id` of its text
  (`ut-ids-wrong`), and copied, resolved and initial rows read their words
  from it. `test-the-margin-root-rows-hold-their-keyword-ids`: the same for
  `mg-root-rows`' rows, twice (the initial values' cache).
- **The check build** ([checkbuild.py](data/d1526/checkbuild.py)):
  `ut-row-word` and `ut-row-kw` also ask `kw-index` / `kw-id` of the row's
  text and on any disagreement read cell -1,000,000 of an empty arena (a
  panic or an index exception in every host). Its remote inventory against
  main (run 48081517639): PASS, 1,799 inputs, 0 changed, the four hosts agree
  ([inventory-summary-check-build.json](data/d1526/inventory-summary-check-build.json)),
  so no id read on the corpus disagreed with the walk.
- Eight mutants, all RED in `bb unit` ([mutations.txt](data/d1526/mutations.txt)):
  `su-fill` writing 0, `sy-copy` dropping the id, the intern record never
  asked, `kw-id` not folding, `kw-of-id` one id off, the decoration-line fast
  path, `ut-row-word` reading a sparse row as dense, and `mg-row-initial`
  writing 0 (it survived the first run: no law built margin rows, so the
  margin law was added).

### 21.3 What it buys

Median retired instructions (G) and CPU of five interleaved rounds after a
warm-up, main (e8c645c6, D1523/D1524) against D1526 rebased on it, Go with
`GOGC=off`, load 4.7-7.4 ([bench-d1526.txt](data/d1526/bench-d1526.txt)); on
every workload the five samples of each build do not overlap, and every
cell's bytes are the same. The same measurement before the rebase, against
5c8c9e5e, agreed within 0.3% on every workload
([bench-d1526-before-rebase.txt](data/d1526/bench-d1526-before-rebase.txt)).

| Workload | Rust instr | Δ | Rust CPU Δ | Go instr | Δ | Go CPU Δ |
|---|---:|---:|---:|---:|---:|---:|
| book12 | 4.320 → 4.191 | -3.0% | -3.9% | 7.208 → 7.067 | -2.0% | -2.7% |
| book48 | 16.795 → 16.296 | -3.0% | -1.6% | 27.874 → 27.310 | -2.0% | -1.7% |
| book192 | 69.196 → 67.154 | -3.0% | -3.7% | 114.658 → 112.429 | -1.9% | -2.5% |
| realistic12 | 8.360 → 8.223 | -1.6% | -1.1% | 14.262 → 14.160 | -0.7% | -0.8% |
| realistic48 | 33.299 → 32.807 | -1.5% | -1.5% | 56.865 → 56.394 | -0.8% | -1.4% |
| mixed (200) | 12.087 → 11.933 | -1.3% | +0.4% | 20.721 → 20.566 | -0.7% | +0.3% |
| invoices (100) | 7.888 → 7.679 | -2.7% | -0.9% | 13.563 → 13.355 | -1.5% | -0.3% |

§20.3's projection (Rust, about 2.0-2.3% on books, 1.8-2.0% on the small
documents, 1.0-1.1% realistic) was low on books and realistic books, where
`ul-word`'s box-length calls (not `ut-word`'s, which the probe doubled) and
the per-pass `ut-word-memo` arena the id made unnecessary add to it, and high
on mixed. The fourth cell's own +0.3-0.7% (§20.2) is inside these numbers.
Go gains less on every workload (its calls were not probed; its cell cost
half Rust's, §20.2). A one-round measurement of the first build
([bench-d1526-first-build.txt](data/d1526/bench-d1526-first-build.txt))
agreed within 0.7%.

### 21.4 Decision

Landed: the final build is fewer instructions on every workload in Rust and
Go (books -1.9 to -3.0%, realistic -0.7 to -1.6%, mixed -0.7 to -1.3%,
invoices -1.5 to -2.7%), the samples not overlapping, and byte-identical:
remote inventory against main e8c645c6 after the rebase (run 48093507133; before it, against 5c8c9e5e, run 48085786115): PASS, 1,799 inputs, 0 changed,
the four hosts agree ([inventory-summary.json](data/d1526/inventory-summary.json)).

### 21.5 What is left

- The direct `kw-index` callers that ask one word of a list (background
  layers, positions, `text-autospace`) and the generated-content readers
  over texts that are not rows; none of them was in §19.1's profile above
  1%.
- **The second frame model** (§19.4) and **the frame-path layout** (§19.5)
  stand.
