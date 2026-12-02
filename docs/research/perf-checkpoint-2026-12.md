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
   grid-wrapped book costs 28× book12 (§7.3), the next re-walk to look at.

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
