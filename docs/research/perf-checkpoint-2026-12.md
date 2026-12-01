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

**Not landed.** The bounded loop belongs in `bl-flex-col`, in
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

1. **The bounded column item loop (§4).** About −27% on a chaptered column
   flex book, same bytes, now that D1424 has landed (it left the file untouched). Then lay the cut item out
   against the room instead of without a bound.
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
4. **Add the column book to the checkpoint suite.** colbook12 is in
   `data/d1427/perf.txt`, and a column- or grid-wrapped book is the
   workload type that showed D1298's per-page relayout. Checkpoint 7 should
   keep it, and a grid-wrapped book too, beside the stock books.
