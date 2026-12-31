# Stress: a 20,000-page financial statement (D1607, 2026-12)

The owner's company renders a report of about 20,000 pages in its current
system: number-heavy financial statements, mostly tables of numbers, perhaps
mostly ONE table spanning the whole document. This note measures nome on that
workload, at 1k, 5k, 10k, 20k and (owner addition) 50k pages, on the Rust
CLI (primary) and Go (secondary), at 1 and 8 threads. D1607 changes no engine
code. It adds the generator and the measuring script and records the plan.

**Update, D1610 (ST1 done).** Single-table layout is no longer cubic. A
fragment of a table now measures only its window of rows. A measure of the
rest of the table that its parent hands a cap (D1064) is cut once its rows
pass the cap. A row's background clip now reads only its own page's cells.
The output is byte-identical: the four-host inventory found 1,833 inputs
identical, and the stress PDFs `cmp` equal. With `border-collapse: separate`,
which leaves out ST2's collapsed-border term, Rust instructions per page are
flat from 10 to 4,178 pages (0.33 to 0.27 G). Go's are flat too (0.43 to
0.39 G). The owner's collapsed table is still super-linear. That cost is now
`tl-part-ws`, the collapsed-border resolution (ST2). Rust CPU at 2,000 rows
goes from 117 s to 23 s, and Go from 241 s to 25 s. §9 has the curves.

**Update, D1942 (2026-12-29, §19).** On the default windowed eager route,
`--pages 50000` (75,758 pages) renders in 898 s of CPU on Rust with a
1,672 MiB live peak, and in 1,633 s on Go. `--pages 100000` (151,503 pages,
a 1.93 GB PDF; past the default `pages` limit of 100,000) takes 1,883 s on
Rust with 3,471 MiB live, and 3,407 s on Go. That is ~0.024 MB a page and
80-84 pages a CPU second on Rust. Rust and Go write the same file at each
size. The `--widths declared` form is not windowed at scale: its footer totals
squeeze the table (parking lot).

## 0. Result, prominently

**nome cannot render this document at 20,000 pages, or at 1,000 pages, as one
table. The single-table time is CUBIC in the row count.** Rust CPU time is
0.68 s for 9 pages, 12.2 s for 31, 87 s for 62 and
**1,059 s (17.6 min) for 4,000 rows, about 124 pages**. **At that size the default
configuration REFUSES the document**: projection passed the `stage-ms` limit
(300,000 ms by default). Because the limit is checked at stage boundaries,
the refusal came only after 20 minutes of wall time, and no PDF was written. The local exponent climbs from 1.9 to 3.6
(instructions: 1.9 to 2.7). A cubic fit on instructions predicted the
4,000-row run within 2.4%. Projected Rust CPU time, single
thread, as lower bounds: **3.6 days for 1,000 pages, 450 days for 5,000, about 79 years for
20,000 and about 1,200 years for 50,000** (§3). Eight threads do not help:
the cost is in the serial projection.

Three costs are super-linear. All three are table code that walks the WHOLE
table, or every placed fragment, once per page or once per cell:

1. **`bl-table` walks the whole table on every page fragment** (cubic).
   Every fragment re-measures every row, distributes spans over every row,
   and calls `bl-table-window-of`. That function asks `bl-table-band-end`
   for the band of every remaining row, and `bl-table-band-reach` scans
   every cell of the table for each one. So each page costs O(rows x cells).
   The placement loop then scans every cell of the table for each visible
   row. This is 86% of Go's CPU at 2,000 rows.
2. **Collapsed-border resolution is quadratic per table**
   (`tl-cell-borders`, through `tl-part-ws`, run by both `tl-prepare` and
   `tl-raw-parts`). It scans every edge of the grid for each side of each
   cell. It is 55% of Rust's CPU at 1,000 rows. Even with 60-row tables it
   is 29-32% of all CPU.
3. **`rd-table-repeat-windows` is quadratic in the document's placed
   fragments.** For each repeated header copy, it scans every earlier placed
   fragment to find the copy on the table's first page. This holds for many
   small tables too. Its share grows from 1.8% at 250 pages to 7.1% at
   1,000 pages.

**Memory is linear but far too high: about 6 MB per page** (Rust peak
footprint). The largest run that fits this 32 GB machine, which was also
using 17-19 GB of swap for other work, is 2,000 pages (12.4 GB footprint).
**20,000 pages would need about 124 GB and 50,000 pages about 310 GB, so
neither fits.** Half of Go's peak heap is the computed-text table: 125 slots
x 4 cells per DOM node, dense, about 2 KB per node (§5).

**Update (D1616, D1617):** the computed-text and used-length tables now hold
one block a style and the cascade writes its origin and rank rows only where
`revert` reads them: **2.91 MB a page** (Rust peak footprint, linear from 250
to 500 pages), so **20,000 pages ~58 GB and 50,000 pages ~146 GB**. Still too
much; what is left is in stress-profile-2026-12.md §6a.

**Two default limits refuse it.** The `stage-ms` limit (300,000 ms per
stage) refuses the single table at about 124 pages (4,000 rows), after 20
minutes. The `nodes` limit (1,000,000) refuses ANY layout of these rows at
about 1,100 pages. The table has about 28 DOM nodes per row. The refusal is clean,
named and fast (0.4 s). The runs above it raise the limit with
`--limit nodes=100000000`; `stage-ms` was raised too, as a precaution.

Where the table cost is bounded (the same rows split into 60-row tables,
§4), nome is linear to within 17% in instructions up to 2,000 pages. It
runs at **21-25 pages per CPU-second** (Rust, 1 thread). The PDF is about
25 KB a page. Every validation passed at 2,000 pages (§6).

**Update, D1611/D1612 (ST2, ST3 landed, §10):** collapsed-border resolution
and the repeated-header lookup are now linear. Bounded tables run at
**0.42 G instructions a page, flat from 251 to 999 pages** (was 0.60-0.69),
about **31 ms a page or 32 pages per CPU-second** (Rust), and the single
table's instructions halve (36.7 to 18.8 G at 500 rows). The cubic
`bl-table` term (ST1) is untouched.

## 1. Method

- **Generator**: `bench/stress/financial.py`, deterministic: one seeded PRNG
  and no clock. The default `single` variant is a cover, a heading and lead,
  and ONE `<table>` holding every row. It has a `<thead>` (repeated), a
  `<tfoot>` (a Total row, repeated), and 13 columns: account code,
  description, entity, then Q1-Q4, FY 2026, FY 2025, variance, var %, budget
  and vs budget. The amounts are right-aligned `tabular-nums` with thousands
  separators, and negatives are red and in parentheses. Rows are
  zebra-striped. A bold subtotal row with a top rule closes each group of
  12-24 rows. The table is `border-collapse: collapse`. The page is
  landscape A4 with five margin boxes: running header, a `string-set`
  statement name, and "Page X of Y". The `split` variant cuts the rows into
  tables of `--table-rows` rows (default 500; 60 is used here, about 2 pages
  a table), each with its own caption, thead and tfoot. The `sections`
  variant has six statement sections (`h2`), each holding one table per
  entity (`h3`). `--pages P` picks the row count from the calibration: 32.8
  rows a page (2,000 rows gave 62 pages).
- **Measurement**: `bench/stress/measure.sh` runs one render under
  `/usr/bin/time -l` and prints user+sys CPU (all threads), wall time, max
  RSS, **peak footprint**, instructions retired, page count, PDF size, and
  the 1-minute load average at start and end. CPU time is the headline. The
  footprint is the memory figure: under memory pressure macOS compresses
  and swaps pages, so RSS undercounts (the 2,000-page run: 5.7 GB RSS,
  12.4 GB footprint). Instructions retired are the least load-dependent
  figure and decide the linearity verdicts.
- **Builds**: the packaged CLI (`tools/package.py`'s `cli_tree` over
  `rust_tree`, `cargo build --release`, with line tables for `sample`), built
  from main `cd8511e9`. Go uses the packaged Go module tree with a 30-line
  `main` that calls `Engine.Render`, optionally `Workers(8)`, and writes CPU
  and peak-heap pprof profiles. Both are throwaway builds in the scratchpad.
- **Machine**: Apple M1 Pro (10 cores), 32 GB RAM, macOS 14.6.1, rustc 1.92.0,
  Go 1.21.3. The load average was 7-29 during the runs, because two layout
  workers shared the machine. Swap was 17-19 GB used of 19 GB, so the
  largest runs were under memory pressure. Every size was run at least
  twice at 1 thread (stream A, stream C). The tables give stream C, which
  had footprint and instructions; stream A's CPU agrees within 10%.
- **Threads**: `nome --threads 8` (Rust `ThreadsExecutor`), and Go
  `Config.Executor(nome.Workers(8))`. The 1-thread and 8-thread PDFs were
  byte-identical (2,000 pages: `cmp` equal).

## 2. Single table (the owner's case)

Rust CLI, 1 thread unless noted:

| rows | pages | CPU s | wall s | footprint MB | instr G | pages/CPU-s | CPU ms/page | load start/end |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| 250 | 9 | 0.68 | 0.80 | 72 | 10.0 | 13.2 | 76 | 23.5/23.5 |
| 500 | 16 | 2.48 | 2.77 | 108 | 37.6 | 6.5 | 155 | 23.5/24.8 |
| 1,000 | 31 | 12.20 | 13.69 | 257 | 171.7 | 2.5 | 394 | 24.8/29.2 |
| 2,000 | 62 | 87.07 | 91.53 | 538 | 935.5 | 0.71 | 1,404 | 29.2/13.3 |
| 4,000 | (~124; refused, `stage-ms`) | 1,058.84 | 1,207.38 | 1,373 | 6,181.8 | ~0.12 | ~8,540 | 17.3/6.4 |
| 1,000, 8 threads | 31 | 11.79 | 13.12 | 278 | 172.0 | 2.6 | 380 | 18.9/17.3 |
| 2,000, 8 threads | 62 | 89.07 | 129.59 | 565 | 935.8 | 0.70 | 1,437 | 18.4/25.1 |

Go, 1 thread: 250 rows 0.96 s CPU, 500 rows 3.56 s, 1,000 rows 21.1 s and
2,000 rows 190.8 s (1,492 MB footprint). That is 2.2x Rust's CPU, with the
same exponents.

**Growth.** Doubling the rows multiplies Rust CPU by 3.6, 4.9, 7.1 and
12.2 (exponents 1.9, 2.3, 2.8, 3.6). Instructions grow by 3.8, 4.6, 5.4 and
6.6 (exponents 1.9, 2.2, 2.4, 2.7). At 4,000 rows the CPU grows faster than
the instructions: under load 17 and memory pressure, each instruction cost
0.17 ns of CPU against 0.07-0.09 at the smaller sizes. A fit of CPU = a·r + b·r² + c·r³ fixes a = 1.45 ms/row, the
bounded-table floor in §4, and gives b = 2.6e-6 s/row² and
c = 8.8e-9 s/row³. It reproduces every measured point within 5%. Before the 4,000-row run, the
CPU fit predicted 655 s; the run took 1,059 s, so the CPU projections below
are LOWER BOUNDS. The same fit on instructions (a = 0.0197, b = 6.67e-5,
c = 8.1e-8 G) predicted 6,331 G for 4,000 rows, and the run took 6,182 G
(-2.4%). The cubic model holds.

**Eight threads do not help.** CPU is unchanged and wall time is not
better. All the time is in `pj-project`'s serial layout, which the executor
does not reach (PP6's frame path is the owner's [?]).

**Memory per page** is 8-10 MB here, against 6 MB for bounded tables. The
footprint goes 72, 108, 257, 538 MB, so the marginal cost is about 9 MB a
page and close to linear. Each fragment's measurement arrays cover the whole
table (`rh`, `rbases`, `cellboxes`, `cellfrags`), so they are
O(rows) per page but are not all held.

## 3. Projection to 1k-50k pages (single table)

From the fit above, with the rows from the calibration (32.8 rows a page):

| pages | rows | Rust CPU, 1 thread | of which cubic | memory (footprint, 9 MB/page) | PDF |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000 | 32,800 | 3.1e5 s = 3.6 days | 99% | ~9 GB | ~25 MB |
| 5,000 | 164,000 | 3.9e7 s = 450 days | >99.9% | ~45 GB | ~120 MB |
| 10,000 | 328,000 | 3.1e8 s = 9.8 years | >99.9% | ~90 GB | ~250 MB |
| 20,000 | 656,000 | 2.5e9 s = 79 years | >99.9% | ~180 GB | ~500 MB |
| 50,000 | 1,640,000 | 3.9e10 s = 1,230 years | >99.9% | ~450 GB | ~1.2 GB |

These are lower bounds (§2). They were not run, and could not be. On
instructions, 20,000 pages comes to about 2.3e10 G (cubic 99.9%). The cubic term passes the linear term
at about 400 rows (12 pages). The default `nodes` limit refuses the document
above about 1,100 pages, before any of this cost is reached.

## 4. The bounded-table floor (60-row tables)

The same generator with `--variant split --table-rows 60` gives the same
rows, cells, styles, page furniture and repeated headers. Each table is
about 2 pages, so the per-table super-linear costs are bounded. This shows
what the rest of nome costs per page, and what a fixed single table would
approach. Rust CLI, raised `nodes` limit:

| pages | threads | CPU s | wall s | footprint MB | instr G | pages/CPU-s | instr G/page | load start/end |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| 123 | 1 | 5.01 | 5.08 | 958 | 72.4 | 24.6 | 0.589 | 13.3/12.5 |
| 123 | 8 | 5.18 | 3.76 | 960 | 72.8 | 23.7 | 0.592 | 12.5/11.9 |
| 251 | 1 | 10.38 | 10.51 | 1,480 | 151.1 | 24.2 | 0.602 | 11.9/11.3 |
| 500 | 1 | 21.38 | 21.66 | 3,047 | 312.9 | 23.4 | 0.626 | 11.3/9.7 |
| 500 | 8 | 22.42 | 16.56 | 2,971 | 314.8 | 22.3 | 0.630 | 9.7/9.4 |
| 999 | 1 | 47.43 | 54.71 | 5,854 | 674.4 | 21.1 | 0.675 | 9.4/15.4 |
| 999 | 8 | 49.39 | 44.11 | 6,229 | 678.5 | 20.2 | 0.679 | 15.4/16.9 |
| 1,996 | 1 | 135.97 | 168.23 | 12,423 | 1,575.7 | 14.7 | 0.789 | 10.6/14.8 |
| 1,996 | 8 | 124.99 | 108.00 | 12,470 | 1,558.5 | 16.0 | 0.781 | 14.8/13.8 |

Go (1 thread, then 8): 251 pages 15.6 s / 18.4 s CPU (3.3 / 3.5 GB);
500 pages 33.9 s (6.8 GB); 999 pages 91.0 s / 102.5 s CPU, 122 s / 113 s wall
(13.0 / 14.2 GB). That is about 1.9x Rust's CPU and 2.2x its memory.

**Linearity verdict (bounded tables).**
- **Memory is linear**: about 6 MB of footprint per page at every size, and
  6.6 MB/page marginal from 1k to 2k pages.
- **CPU is weakly super-linear.** Instructions per page rise from 0.589 G
  to 0.789 G (+34%) between 123 and 1,996 pages. A fit of
  0.561·P + 1.14e-4·P² G matches every point within 3%. The quadratic part
  is §5's `rd-table-repeat-windows`.
- CPU per page rose more (41 to 68 ms), because the 2,000-page run was
  under memory pressure: 12 GB footprint with swap full.

Projected for bounded tables, if nothing else changed: 20,000 pages would
take about 57,000 G instructions, which is about 1.1 h of Rust CPU (80% of
it the quadratic term) and about 124 GB of memory. 50,000 pages would take
about 6 h and about 310 GB. With the quadratic term fixed, 0.56 G/page at
about 0.07 s/G gives **about 13 min for 20,000 pages and about 33 min for
50,000 pages** of single-thread CPU.

**Threads.** 8 threads cut wall time by 1.0-1.55x (2,000 pages:
168 s to 108 s). Parallel efficiency, measured as 1-thread CPU over
8-thread wall, is 1.07-1.26 under a load of 9-17, so the executor buys
little. Total CPU is unchanged within noise. The parallel stages (deflate,
page tapes, text pass by paragraph, paint inputs) are a small share of the
time. Projection, cascade and the table passes are serial.

**PDF size** is linear at 24.7 MB per 1,000 pages (about 25 KB a page),
so 20,000 pages is about 0.5 GB and 50,000 pages about 1.24 GB. Disk is not
the constraint.

## 5. Profile

Rust `sample` on the CLI (top of stack) and Go pprof (cumulative), with
their shares:

**Single table, 1,000 rows (Rust, whole run):** `tl-part-ws` (the inlined
`tl-cell-borders`) 55%, `bl-layout-body` (the inlined `bl-table` loops)
18%, `bl-table-window-of` 11%, `mm-base-at` (`td-at` behind those loops)
10%. Call tree: `tl-raw-parts` takes 33% and `tl-prepare` 23%, both through
`tl-part-ws`, and `fl-run`→`bl-table` takes 40%.

**Single table, 2,000 rows (Go):** `blTable` 86% cumulative. Of that:
`TdAt`/`TdBase`/`MmHeadAt` (model reads in the per-fragment loops) 33%,
`blTableWindowOf`→`blTableBandReach` 22%, `blTableStartIn` (the placement
loop's every-cell test) 20%, `blTableVisible` (every row, every fragment)
11%, `blTable` self 26%. `tlCellBorders` is 5.7%: it is quadratic, but the
layout term is cubic. **Single table, 4,000 rows (Rust, `sample` 30 s
twice):** the first minute is entirely `tl-part-ws` (99.8%). After that,
`bl-layout-body` takes 53%, `bl-table-window-of` 29% and `mm-base-at` 18%.

**Bounded tables (Rust, whole runs):**

| function | 251 pages | 999 pages |
| --- | ---: | ---: |
| `tl-part-ws` (collapsed borders, quadratic per table) | 29.4% | 32.0% |
| `rd-table-repeat-windows` (quadratic in placed fragments) | 1.8% | 7.1% |
| `dz-tokens` (deflate) | 4.9% | 2.7% |
| `ut-at` (computed-text reads) | 4.2% | 2.3% |
| `mm-base-at` | 2.7% | 2.2% |
| `sy-classify` (style sharing) | 2.0% | 2.1% |
| `sv-find` (computed values) | <0.7% | 2.0% |

Go at 251 pages: the text pass is 27% (each of 13 cells a row is its own
paragraph), table prepare and raw parts 19% (borders), layout 7%, table
paint inputs 6.6%, page deflate 4.5% and the computed-text fill 4.2%.

**Memory (Go peak in-use heap, 251 pages, 1.2 GB):**

| owner | share | what |
| --- | ---: | --- |
| `su-fill` (computed-text table) | 49% | 125 slots x 4 cells per DOM node, dense: about 2 KB a node, for each of about 230,000 nodes |
| `cw-cascade` / `sv-add` (cascaded values) | 15% | per-element style rows |
| `ul-fill` (used lengths) | 15% | dense per-node table |
| projection (`pj-run`, fragments) | 9% | fragments, page records |
| text pass, style sharing, rest | 12% | |

What is specific to huge single tables:

- **Table layout passes**: 3 cubic-or-quadratic loops a fragment (above).
- **Collapsed-border resolution**: quadratic per table, run twice.
- **Repeated header layout**: the header is laid out once and copied
  (cheap). Finding each copy's first-page twin is quadratic in placed
  fragments (`rd-table-repeat-windows`).
- **Page X of Y**: not visible. No margin-box or counter function
  reached 0.5% in any profile. Whether `counter(pages)` adds a projection
  round was not measured separately.
- **Rounds**: `pj-project` runs `pj-run` more than once. The table prepare
  (`tl-prepare`) and the named-page raw copy (`tl-raw-parts`) each pay the
  border cost once per run.
- **Memory held per page**: about 6 MB/page with bounded tables, 8-10 MB/page
  single. It is held to the end of emit, because every page's fragments and
  the whole document's per-node tables live until the PDF is written.

## 6. Validation

At 2,000 pages (split60, the largest run; same as at 31 pages single,
`s1000`):

- **Page count** 1,996 (`qpdf --show-npages`); the target was 2,000 (0.2%).
- **`qpdf --check`**: no syntax or stream encoding errors.
- **`kin/scripts/qbalance.py`**: balanced.
- **Repeated `<thead>`**: the header row ("Account Description Entity Q1 Q2
  Q3 Q4 FY 2026") is on 1,995 of 1,995 pages after the cover
  (`pdftotext -layout`).
- **"Page X of 1996"** is on 1,995 of 1,995 pages after the cover. The cover
  page shows "Page 1 of 1996" bottom right, as its `@page cover` keeps
  `@bottom-right`.
- **Words (textcomplete-style multiset inclusion)**: 1,215,881 source
  tokens (633,073 distinct). **0 missing** from the PDF text. All 61,631
  account codes were found.
- **Rasters** (pdftoppm, 50 dpi) of pages 1, 998 and 1,996 were inspected
  by eye. The cover, a mid-document page with its header row, zebra rows,
  bold subtotal rows with top rules, red parenthesised negatives, the
  repeated Total footer and the running header and footer are all correct.
  The last page has the final subtotal and Total.
- **1-thread and 8-thread PDFs** were byte-identical.
- At 31 pages (single table, 1,000 rows), every check above also passed: 0 of
  18,008 tokens missing, 948/948 codes, thead and "Page X of 31" on 30/30
  pages. The 4,000-row single table (about 124 pages) produced no output to
validate: the default `stage-ms` limit refused it (§0). Rerunning it with
the limit raised would have cost another 20 minutes, and the 31-page output
already checks the same table code.

**20,000 and 50,000 pages were not rendered** (§3, §4): they cannot finish
in time as one table, and do not fit in memory either way.

## 7. Ranked fixes (the plan; B21 "stress: huge tables")

Ranked by what blocks the owner's document first:

1. **ST1 -- `bl-table` per fragment over its window only** (kin/blocklayout.kin).
   Build a per-table index once per layout: row to cell range (cellboxes are
   pushed row-major), and each row's band reach (a running maximum of
   row+rowspan). Then:
   - `bl-table-band-end` reads the index in O(1).
   - `bl-table-window-of` walks rows from `start` only until the first
     fragment's break is decided: the accumulated height passes `room`, or
     a forced break is hit.
   - The placement loop visits only the visible rows' cells.
   - The visible, attach, collapsed-row and span loops run over
     [`head`, `stop`) and the footer only.
   - Measurement is cached per cell across fragments (the measures are
     already memoised, but the loop still walks every row).

   Expected: removes the cubic and the quadratic layout terms. At 2,000 rows,
   86% of Go CPU goes. At 20,000 pages it makes the document feasible, since
   the layout share is then O(rows on the page). Byte-identical by
   construction (same answers). Size: M (one function family, about 400
   lines of kin, plus a fragmentation regression set: `tables`,
   `fragassert`, `driverrows`, the B25 table rows).
2. **ST2 -- index collapsed-border edges** (DONE, D1611, §10; kin/tablelayout.kin,
   `tl-cell-borders`). Index the grid's edge records once per grid by
   (axis, row line, column) and read each cell side in O(1), or resolve all
   cells' sides in one pass over the edges. Expected: removes the
   O(cells x edges) term. That is -29 to -32% CPU on bounded tables, -55% on
   the 1,000-row table, and about 1 minute of the 4,000-row run. Byte-identical.
   Size: S.
3. **ST3 -- `rd-table-repeat-windows` first-copy index** (DONE, D1612, §10; kin/round.kin).
   Record each box's first placed index on its first page in the pass that
   already fills `first-page`, and read it instead of scanning `q < p`.
   Expected: removes the 1.14e-4·P² G term. That is -7% at 1,000 pages,
   about -30% at 2,000 pages, and about -80% of the remaining CPU at 20,000
   pages. Byte-identical. Size: S.
4. **ST4 -- memory per page from about 6 MB to under 1 MB** (kin/substitute.kin,
   kin/usedlen.kin, the cascade rows; SPEC §5.6 arenas). The steps:
   - (a) Make the computed-text table share one row per style-sharing class,
     since `sy-fill` already classifies nodes. Nodes that copy a class keep
     a pointer instead of 500 cells. Every `td` of a column shares, so this
     is about -49% of Go peak heap.
   - (b) Do the same for `ul-fill`'s dense per-node used lengths (-15%).
   - (c) Measure what the Rust footprint holds per page after (a) and (b);
     then consider releasing per-page fragments after emit (a page
     window, as PP1 does for deflate).

   Expected: 20,000 pages from about 124 GB to under 20 GB. Size: M-L. (a) is
   byte-identical; (c) touches the emit loop's lifetime.

   Done (D1616, D1617): (a), (b), and the unread origin and rank rows of the
   style arena; 6.0 to 2.91 MB a page, byte-identical, CPU -9 to -10%. (c)
   measured: the text cache's model snapshot (`tc-snap`), the collapsed-border
   edge records and flowpage's whole-model copies lead (stress-profile §6a).
5. **ST5 -- the `nodes` default, and `stage-ms` being checked only at stage
   boundaries** (kin/limits.kin, docs/limits.md). One million nodes is about
   1,100 pages of a 13-column table. `stage-ms` let the 4,000-row table run
   for 1,207 s before refusing it at the end of projection. Until ST1 lands,
   any single table over about 100 pages meets that refusal late. Either raise the
   default (10M is about 11,000 pages, and memory then binds first unless
   ST4 lands), or name the workload in the limit's refusal text and in
   docs/limits.md. Owner decision. Size: XS.
6. **ST6 -- the text pass for numeric cells** (kin/textpass.kin). 27% of
   bounded-table Go CPU goes to one paragraph for each cell, mostly a single
   `nowrap` word of tabular digits. A fast path for a single-run, single-word
   nowrap paragraph (no breaking, no bidi, the shaped word from `wordcache`)
   could save an estimated 10-15% of CPU. Size: M; needs the perf-checkpoint
   method (byte-identical, smalldocs + book).
7. **ST7 -- re-measure, then decide on parallel layout.** With ST1-ST3 the
   floor is about 0.56 G instructions a page, about 40 ms, about 25
   pages/CPU-s. 20,000 pages would then take about 13 min of single-thread
   CPU. The serial projection is what 8 threads cannot reach. That is the
   PP6 frame-path question already with the owner. Rerun this note's
   `financial.py --pages 20000` and 50,000 once ST1-ST4 land.

Expected outcome of ST1-ST4: the owner's 20,000-page single-table report
goes from about 79 CPU-years and 180 GB to about 15 min and well under
32 GB. The floor's own costs (ST6, emit) then decide whether it reaches the
perf-targets note's next step.

## 8. Reproduce

    python3 bench/stress/financial.py --pages 1000 -o single.html          # the owner's shape
    python3 bench/stress/financial.py --pages 2000 --variant split --table-rows 60 -o split.html
    sh bench/stress/measure.sh single single.pdf nome single.html -o single.pdf --limit nodes=100000000
    sh bench/stress/measure.sh split split.pdf nome split.html -o split.pdf --limit nodes=100000000 --threads 8

`measure.sh` prints one tab-separated line: label, CPU s, wall s, RSS MB,
pages, PDF MB, load at start and end, exit code, footprint MB, and
instructions (G).

## 9. After ST1 (D1610)

D1610 made three changes, all byte-identical:

- **`bl-table` lays out its window of rows** (kin/blocklayout.kin). It
  measures, in row order, the header, then the rows from which a cell could
  still cross into row `from` (`td-maxrs`, the grid's largest rowspan, set
  by `tg-one`), then the body band by band until the rows' least heights
  pass the room, plus one band more, then the footer. The per-row arrays
  hold only those rows. `rh` carries the row map (`bl-trow`). A read
  outside the window fails loudly, by index. The window walk
  (`bl-table-window-of`) stops at the band that passes the larger room or at
  a forced break. A table with a height of its own, a cell that spans into
  the footer, or no room at all still measures every row.
- **A capped measure is cut** (D1064, as D1431 cuts a grid). The block walk
  measured the rest of the table unbounded on every page, three times
  through `html`, `body` and the wrapper. That cost O(rows left) a page.
  `bl-kid-cap-in` now hands a cap to a table and to its wrapper box, and
  `bl-table` answers a `bl-cut-mark` fragment once its rows pass the cap.
  Its parent lays the table out again against the room, or in full where
  `bl-cut-keeps` keeps the measure.
- **`tp-clips` reads one page's placements** (kin/tablepaint.kin,
  `tp-page-index`). Each row, group and column clip used to scan every
  placement of its grid on every page. That was rows x cells a table, and
  80% of the CPU once layout was linear.

Rust CLI and the Go module, 1 thread. Each row ran the before and after
binaries back to back at the same load; `docs/research/data/d1610/curve.tsv`
has the raw lines. The "before" build is main `c50907a3`.

**The owner's table (collapsed borders).** The CPU figures are in seconds.

| rows | pages | Rust before | Rust after | ms/page after | G instr/page before / after | Go before | Go after |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 250 | 9 | 0.72 | 0.59 | 66 | 1.16 / 0.91 | 1.07 | 0.75 |
| 500 | 16 | 2.76 | 1.81 | 113 | 2.45 / 1.61 | 3.89 | 2.18 |
| 1,000 | 31 | 13.66 | 6.26 | 202 | 5.87 / 2.87 | 22.1 | 7.68 |
| 2,000 | 62 | 116.96 | 23.16 | 374 | 16.5 / 5.32 | 241.0 | 24.6 |
| 4,000 | 133 | (1,059, D1607) | 85.20 | 641 | (49.9) / 9.50 | | |

The table stays quadratic: instructions per page still double as the rows
double. Almost all of what is left is `tl-part-ws`, the collapsed-border
resolution, which is ST2's (`sample` at 2,000 rows: 20,800 of about 24,000
samples). `bl-table` is now 50 samples.

**The same table with `border-collapse: separate`** (the layout term alone).
The CPU figures are in seconds.

| rows | pages | Rust before | Rust after | ms/page | G instr/page | Go after | Go ms/page |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 250 | 10 | 0.45 | 0.23 | 23 | 0.33 | 0.43 | 43 |
| 500 | 18 | 1.65 | 0.48 | 27 | 0.36 | 0.70 | 39 |
| 1,000 | 37 | 8.82 | 0.95 | 26 | 0.35 | 1.61 | 44 |
| 2,000 | 79 | 135.5 | 2.14 | 27 | 0.33 | 2.77 | 35 |
| 3,280 | 144 | | 3.24 | 22.5 | 0.294 | 4.60 | 32 |
| 8,200 | 368 | | 8.33 | 22.6 | 0.291 | 11.98 | 33 |
| 16,400 | 823 | | 20.27 | 24.6 | 0.270 | 28.41 | 35 |
| 32,800 | 1,829 | | 96.12 | 52.6 | 0.261 | 95.04 | 52 |
| 65,600 | 4,178 | | 336.7 | 80.6 | 0.269 | | |

Go before was 0.71, 2.48, 16.7 and 283.6 s at 250 to 2,000 rows. At 2,000
rows the change is 63x in Rust and 102x in Go. **Instructions per page are
flat** from 10 to 4,178 pages: 0.27 G a page, about 25 ms at this machine's
usual rate. CPU per page rises only past about 1,800 pages, where the
footprint (5.9 GB, then 12.1 GB) pushes the machine into swap. The
instructions do not rise, so that is ST4's memory, not work.

**What still grows, found by profiling after the fix:**
- `tl-part-ws` (ST2), on collapsed tables.
- `:nth-child` (kin/selectors.kin `sibling-index`). It walks every
  preceding sibling, so the zebra rule `tr:nth-child(even)` is quadratic in
  the rows of one `tbody`: 1.3% at 8,200 rows, and for 656,000 rows on the
  order of 2e11 steps. That is ST15.
- The collapsed paint inputs, each page: `tp-page-model` copies every table
  object, and `tp-lines` and `tp-x-lines` scan every placement of the grid
  on every page. They are about 6% at 2,000 rows, behind `tl-part-ws`.
  That is ST16.

**Small documents and the book do not regress** (`perf.py`, 6 interleaved
rounds, Rust CLI, CPU). 60 small documents: median 1.190 s before and
1.158 s after (0.97x). The 48-chapter `benchbook.py` book: median 2.163 s
before and 2.185 s after (1.01x; the minimums are 2.070 and 2.079). The
book and all 60 small documents are byte-identical before and after.

**Guards** (kin/tablelayouttest.kin): one page of a 400-row table, resumed
at row 40, pushes exactly the fragments that one page of a 40-row table
pushes, and breaks at the same row. A capped measure of the rest of the
400-row table is cut, and it measures no more than the 40-row one does.
Before D1610 the page pushed 19,344 fragments against 2,064. Each guard
turns `bb unit` red when the window or the cut is turned off.

## 10. After ST2 and ST3 (D1611, D1612)

**What changed.** ST2: `te-build-objects` writes one 7-cell record per grid
edge in `te-key` order (horizontal edges by row line and column, then
vertical edges by row and column line), so `tl-cell-borders` now reads each
cell side's own records (`tl-edge-max`: the edges along its span, clipped to
the dense range) instead of scanning every edge of the grid. Same records,
same maximum. The old scan remains as `tl-cell-borders-scan`, used only if a
grid's record count is not the dense one (it always is today). Both border
passes (`tl-prepare`, and `tl-raw-parts` on a named-page flow) now cost
O(cells x span) instead of O(cells x edges), so the second pass costs about
nothing and was left in place. ST3: `rd-table-repeat-windows` finds each
placement's repeating group once and chains, per box, its placements on
that group's first page in placement order. A repeated copy walks only its
own box's chain (usually one entry) for the first one with the same break.
That is the first match the old `q < p` scan found.

**Method.** Throwaway harnesses (a Go and a Rust `main` calling
`Expand`/`Resolve`/`Project`/`Emit` with `nodes` and `stage-ms` raised),
built over `kin/scripts/driver build`'s trees. Base is main `8318dbc2`; new
is the same tree with only `round` and `tablelayout` replaced. Each run is
measured by `bench/stress/measure.sh`, base and new interleaved, two repeats
(2,000 pages once). Load was 12-27. Every pair of PDFs was `cmp`-identical,
and the four-host inventory (1,833 inputs) was byte-identical
(`docs/research/data/d1611/`).

**Bounded tables (`--variant split --table-rows 60`), 1 thread, base -> new
(CPU ms a page for repeat 1 / repeat 2; instructions a page):**

| pages | Rust CPU ms/page | Rust instr G/page | Go CPU ms/page | Go instr G/page |
| ---: | --- | --- | --- | --- |
| 251 | 41.7 / 43.6 -> 30.6 / 34.4 | 0.596 -> 0.418 | 68.5 / 80.9 -> 54.5 / 55.1 | 0.948 -> 0.726 |
| 500 | 44.5 / 51.4 -> 30.9 / 34.9 | 0.628 -> 0.421 | 70.4 / 80.9 -> 50.9 / 55.0 | 0.988 -> 0.728 |
| 999 | 44.8 / 48.1 -> 30.7 / 33.6 | 0.689 -> 0.424 | 87.1 / 86.6 -> 75.8 / 70.9 | 1.073 -> 0.766 |
| 1,996 | 71.4 -> 52.6 | 0.839 -> 0.461 | not run (about 26 GB) | |

Instructions a page are now flat within 1.5% from 251 to 999 pages (Rust)
and within 5% (Go); base rose 16% and 13%. At 1,996 pages Rust still rises
9% over 999. That run had a 12.5 GB footprint on a machine that was
swapping, and the base run there was also 22% above its 999-page figure
(the D1607 quadratic fit predicts 14%), so part of the rise is memory
pressure rather than a remaining super-linear term. Rust saves 30-45% of
the instructions (1,675 to 921 G at 1,996 pages), Go 23-29%.

**Single table.** Rust: 250 rows (9 pages) 9.6 -> 5.1 G, 0.63 -> 0.36 s;
500 rows (16 pages) 36.7 -> 18.8 G, 2.36 -> 1.30 s. Go: 250 rows 15.5 ->
9.7 G. The cubic `bl-table` term (ST1) now dominates.

**No regression elsewhere** (5 interleaved runs; CPU s min/median,
instructions median): `smalldoc.py` x 300 in one process, Rust 1.72/1.74 ->
1.63/1.72 s, 18.07 -> 17.95 G; Go 2.63/2.78 -> 2.57/2.87 s, 29.79 -> 29.58 G.
`benchbook.py` 48 chapters, Rust 1.93/1.97 -> 1.87/1.95 s, 24.13 -> 24.13 G;
Go 3.05/3.42 -> 3.15/3.20 s, 39.17 -> 39.06 G. The book PDFs were identical.

**Projection.** 0.42-0.46 G a page at about 0.073 s/G is about 31-34 ms a
page: 20,000 bounded-table pages are about 11 minutes of single-thread Rust
CPU, if memory (ST4) allowed the run.

**The guard.** The `bb engine` row "D1611 D1612 table work scales linearly"
renders one generated input at n and 4n and compares process CPU (the
minimum of three runs). One input is a 16-row collapsed table of 200 and
800 columns (ST2); the other is 100 and 400 small tables, each with a
16-cell header and one row a page (ST3). Linear is about 4x. The old code
measured 7.3-9.4x (ST2) and 8.2-8.7x (ST3), and the row fails above 6x.
Reverting either fix turns it red.

### 10.1 ST16 on top of ST1 (D1612, after D1610)

After D1610 the owner's single collapsed table was dominated by ST2
(`tl-part-ws`) and, behind it, by the collapsed-border paint inputs, which
`tp-paint-inputs` rebuilt from the whole table on every page:
`tp-page-model` copied every record of the table and scanned every
placement of the grid, `tp-lines` and `tp-x-lines` scanned every placement
of the grid, `te-build-objects` indexed every object of the table, and
`tp-prev-break` scanned every placement of the table. D1612 makes each page
cost its own rows: `tp-page-begin` writes the shared records once a table
(rows, cells and row groups hidden), a page restores only what the previous
page showed and shows its rows (read off D1610's `tp-page-index`), their
cells and their groups; `te-build-objects` gets the page's objects in source
order; `tp-x-begin` keeps the cross-page column lines relative to each
page's origin once a table; `tp-prev-begin` builds the previous-page break
prefix once. The arena equals the old full rebuild's on every page (unit
law with the old rebuild as oracle).

**Single collapsed table, main `b8f85500` (D1610) -> this tree, Rust,
instructions (G) and CPU s, interleaved (two repeats agree to 0.1 G):**

| rows | pages | main G | main G/page | new G | new G/page | main CPU s | new CPU s |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 250 | 9 | 7.5 | 0.83 | 3.0 | 0.33 | 0.50 | 0.20 |
| 500 | 16 | 23.8 | 1.49 | 5.8 | 0.36 | 1.52 | 0.40 |
| 1,000 | 31 | 83.0 | 2.68 | 11.5 | 0.37 | 5.38 | 0.89 |
| 2,000 | 62 | 308.0 | 4.97 | 23.0 | 0.37 | 20.8 | 1.84 |
| 4,000 | 133 | 1,184.7 | 8.91 | 46.3 | 0.35 | 76.0 | 3.56 |
| 8,000 | 272 | refused (`stage-ms`) | | 93.8 | 0.34 | 297 | 8.18 |

At 8,000 rows main stopped at the `stage-ms` limit (300,000 ms; the
harness's request to raise it did not take) after 297 s of CPU and 4,597 G
instructions; this tree renders the 272 pages in 8.2 s.

Go: 250/500/1,000/2,000 rows 11.0/33.0/111.8/405.9 G -> 5.1/10.0/19.7/39.2 G
(0.57-0.64 G a page). **The single table is now linear**: about 0.35 G and
30 ms of Rust CPU a page, so 20,000 pages of it would be about 10 minutes
of single-thread CPU (memory, ST4, still binds first).

Bounded tables on the same base: Rust 251 pages 141.4 -> 96.8 G, 999
pages 659.5 -> 398.5 G, 1,996 pages 1,607.3 -> 832.2 G (0.39, 0.40, 0.42 G a
page); Go 251 pages 221 -> 165 G. Every PDF pair was `cmp`-identical.

No regression elsewhere, on this base (5 interleaved runs; CPU s
min/median, instructions median): `smalldoc.py` x 300 in one process, Rust
1.57/1.62 -> 1.43/1.54 s, 18.09 -> 18.00 G; Go 2.36/2.58 -> 2.27/2.36 s,
29.69 -> 29.47 G. `benchbook.py` 48 chapters, Rust 1.75/1.78 -> 1.72/1.80 s,
24.19 -> 24.24 G (+0.2%); Go 2.75/2.88 -> 2.68/2.91 s, 39.16 -> 39.15 G. The
book PDFs were identical.

## 11. Interim checkpoint, 2026-12-15 (D1688)

An interim ST7 run, before BG2b-4 flattens memory; the final run waits for
it. Measurement only, no engine change. Packaged Rust CLI at main `53b23802`
(D1682, `profile.py build`'s `cargo build --release`, same flags), M1 Pro,
`measure.sh`, one render a process, `--limit nodes=100000000`. The load
average was 5-20 (other sessions), so CPU (user+sys) and instructions are the
figures; wall is not. Inputs: `financial.py --pages P` (single) and `--pages P
--variant split --table-rows 60` (split).

**The generator's `--pages` is stale.** Rows a page fall as the table grows
(32.3 rows a page at 2,000 rows, 22.3 at 32,800, 20.0 at 150,000: the Total
row's figures widen the amount columns and the description wraps to two
lines), so `--pages 1000` is 1,473 pages. The tables name the pages the PDF
has.

**A ceiling the plan did not know: the node count.** The effective `nodes`
bound is clamped at 4,294,967 (docs/limits.md: the dense computed-text table's
500 cells a node; ST4 was to lift it). The single table is about 28 nodes a
row, so the clamp refuses any document above about 150,000 rows, about 8,000
pages: `--pages 5000` (164,001 rows) and `--rows 160000` were refused after
1.4 s ("the nodes limit is 4294967 and this document reached 4294968"),
`--rows 150000` ran. So **the largest single-table run is 7,981 pages, and
20,000 and 50,000 pages cannot be rendered at all today, whatever the memory
or CPU**. 10,000 pages was not attempted for this reason as well as for
footprint.

### 11.1 Measurements (Rust, 1 thread, CPU = user + sys)

| variant | pages | CPU s | wall s | peak footprint MB | MB/page | instr G | G/page | ms CPU/page | pages/CPU-s | PDF MB | load start/end |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| single | 1,473 | 23.11 | 30.95 | 1,998 | 1.36 | 312.8 | 0.212 | 15.7 | 63.7 | 26.3 | 18.2 / 20.0 |
| single | 3,169 | 49.61 | 52.89 | 3,913 | 1.23 | 675.1 | 0.213 | 15.7 | 63.9 | 54.3 | 20.0 / 14.1 |
| single | 7,981 | 133.50 | 134.86 | 8,945 | 1.12 | 1,841.3 | 0.231 | 16.7 | 59.8 | 126.7 | 10.9 / 5.5 |
| split60 | 999 | 21.36 | 22.45 | 1,654 | 1.66 | 298.0 | 0.298 | 21.4 | 46.8 | 24.8 | 14.1 / 12.3 |
| split60 | 1,996 | 42.92 | 48.93 | 4,148 | 2.08 | 598.8 | 0.300 | 21.5 | 46.5 | 49.5 | 12.3 / 12.7 |
| split60 | 3,989 | 84.71 | 86.55 | 8,159 | 2.05 | 1,204.5 | 0.302 | 21.2 | 47.1 | 98.9 | 10.3 / 8.6 |

8 threads, the largest of each (the PDFs are byte-identical to the 1-thread
ones):

| variant | pages | threads | CPU s | wall s | footprint MB | instr G | pages/CPU-s | wall speed-up |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| single | 7,981 | 1 | 133.50 | 134.86 | 8,945 | 1,841.3 | 59.8 | |
| single | 7,981 | 8 | 158.89 | 87.36 | 8,993 | 1,870.0 | 50.2 | 1.54x |
| split60 | 3,989 | 1 | 84.71 | 86.55 | 8,159 | 1,204.5 | 47.1 | |
| split60 | 3,989 | 8 | 91.82 | 68.65 | 8,128 | 1,222.0 | 43.4 | 1.26x |

Reading: the single table is **linear to within 8%** (instructions a page
0.212, 0.213, 0.231 G; the local CPU exponent from 3,169 to 7,981 pages is
1.07, the marginal cost 17.4 ms a page). Split60 is flat (0.298-0.302 G a
page, 21.2-21.5 ms). Memory is linear: single marginal 1.05 MB a page on a
fixed ~0.4 GB (1.12 MB a page at 7,981, from D1607's 6-10); split60's marginal
cost is 2.0 MB a page, nearly twice the single table's, because every
60-row table owns a caption, a thead, a tfoot and its own grid. Eight
threads buy 1.26-1.54x wall for 8-19% more CPU: only the document's own
fan-out stages run in parallel (the page loop is serial). Footprint does not
change with threads.

### 11.2 Validation (the 7,981-page single table, 1 thread)

- Page count 7,981 (`qpdf --show-npages`); `qpdf --check`: no syntax or
  stream encoding errors (the 3,989-page split too). 1-thread and 8-thread
  PDFs `cmp` equal for both.
- Repeated thead ("Account Description Entity Q1") on 7,980 of 7,980 pages
  after the cover; "Page X of 7981" on 7,980 of 7,980 (pages 2, 3,991 and
  7,981 read 2, 3,991 and 7,981 of 7,981); the repeated Total footer on
  7,980 of 7,980. Split60: thead and "Page X of 3989" on 3,988 of 3,988.
- Rasters (`pdftoppm`, 40-50 dpi) of pages 1, 3,991 and 7,981 inspected: the
  cover, a mid-document page (thead, zebra rows, bold subtotals, red
  parenthesised negatives, Total, running header and footer) and the last
  page (final subtotal and Total) are correct.
- Words (multiset inclusion of the source's whitespace tokens in the
  `pdftotext` text): 2,688,974 source tokens; 15,814 short, all the word
  `non-current` / `Non-current` (14,231 + 1,582) that the line breaker broke
  after its hyphen (`Non-` / `current`, as `Subtotal: Non-` on a line) and
  the `<title>`'s `plc:` (1); 0 missing otherwise.

### 11.3 Projection (single from the 3,169 and 7,981-page points; split60 from 1,996 and 3,989)

| document | pages | CPU (1 thread) | pages/CPU-s | peak footprint |
| --- | ---: | --- | ---: | --- |
| single | 20,000 | 342-359 s (about 6 min) | 56-58 | 21-22 GB (1.08 MB a page) |
| single | 50,000 | 865-950 s (14-16 min) | 53-58 | about 53 GB |
| split60 | 20,000 | about 425 s (7.1 min) | 47 | about 40 GB (2.0 MB a page) |
| split60 | 50,000 | about 1,060 s (17.7 min) | 47 | about 100 GB |

The low CPU figure is the marginal linear slope, the high one the local
power law; 8 threads would cut wall by 1.3-1.5x. **Neither document can be
rendered today**: the 4,294,967-node clamp stops the single table at about
8,000 pages and the split variant at about 5,000 (it has more nodes a page),
and memory (BG2b-4) is the next wall: 20,000 pages of the single table is
21-22 GB on this 32 GB machine and 50,000 would not fit. The clamp, not
memory, is what stands first between this and the owner's 20,000-page report;
it needs its own item (the computed-text table has been shared since D1616,
but the clamp was not revisited).

### 11.4 Against D1607 (§0)

| | D1607 (cd8511e9) | now (53b23802) |
| --- | --- | --- |
| single table CPU shape | cubic: 87 s at 62 pages, 1,059 s at ~124, then refused by `stage-ms` | linear: 133 s at 7,981 pages |
| single table at 20,000 pages | about 79 years | about 6 min (if the node ceiling allowed it) |
| single table at 50,000 pages | about 1,200 years | about 15 min |
| split60 at 20,000 pages | about 1.1 h (21-25 pages/CPU-s, 0.59-0.79 G a page) | about 7 min (47 pages/CPU-s, 0.30 G a page) |
| memory | ~6 MB a page (8-10 single); 124 GB at 20,000 | 1.1 MB a page single (22 GB), 2.0 split (40 GB) |
| largest run that fit | 2,000 pages (12.4 GB) | 7,981 pages (8.9 GB), stopped by the node clamp, not by memory |

Single-table CPU at 20,000 pages has fallen about 7 orders of magnitude;
split60 per page by 2-3x at the sizes that were measurable; memory per page
by 5x (single) and 3x (split).

## 12. The node clamp lifted (D1691)

**Which arenas bind.** An instrumented Go driver (`data/d1691/buildprobe.sh`:
the port records each arena's length at every 1/32 of growth, with the kin
functions that grew it) over the single table at 10,000, 20,000 and 40,000
rows (27.5 nodes and 27.8 boxes a row) found the widest arena to be the
LAYOUT MODEL, not the computed-text table D1620 named (one block a style
class since D1616): 69 cells a box (`bm-stride`) plus each table's grid
records and, at its peak in `tl-prepare`, the collapsed-border edge records,
2,437 cells a row in all (88.7 a node). Next its whole copies (five in
`flowpage`, `tablepaint`'s `whole`), 2,304 a row; the raw dense copy 1,925;
the cascade's rows 1,490 (8 cells a matched declaration, 54 a node); emit's
copy 1,081 (`data/d1691/arenas.tsv`). Every one is linear in rows.

**What changed.** (1) Every host's port refuses an arena that would grow past
2,147,483,591 cells (`lk-arena-ceiling`, C#'s `Array.MaxLength`) by name
(`arena-ceiling`); Java's and C#'s doubling overflowed at 2^30 (a negative
length, then a `cellsReserve` loop spinning on 0) and now saturates; Rust caps
a `Vec`'s capacity at the ceiling so its pushes stop where C#'s do. (2) The
edge records go to an arena of their own (`te-build-into`), so the model's
peak is its copies' 2,304 cells a row. (3) `lk-node-ceiling` is 31,122,950 =
2,147,483,591 / 69, derived in `limitstest` from the node, box, model and
text-cache strides. (4) Sizes kin computes from a count and a stride are
64-bit (`lk-arena-room`): the SVG cascade a CSS mask or filter builds over the
whole document (414 cells a node) wrapped an i32 past 5,187,158 nodes.

**Ceiling.** The owner's single table is now bounded by its widest arena at
2,147,483,591 / 2,304 = about 932,000 rows -- about 48,000 A4 pages at the
19.3 rows a page measured at 185,412 rows (rows a page keep falling as the
Total row's figures widen) -- where it was 150,000 rows (~8,000 pages) by
the clamp. Past it the render is refused by name, never wrapped. ST40 holds
what is left: the model row itself (for 100M nodes), a footnote flow's dense
copy of the computed text (500 cells a node, refused at ~4.29M nodes) and the
document-wide SVG cascade (~5.19M).

**Validation at 10,000 pages.** `financial.py --pages 10000` with the D1688
calibration (185,412 rows, ~5.1M nodes): main's CLI refuses it after 4.4 s
("the nodes limit is 4294967 and this document reached 4294968"). D1691's
renders 9,587 pages: 179.7 s CPU (1 thread), 218 s wall, peak footprint
11,769 MB (1.23 MB a page), 2,452 G instructions (0.256 G a page), PDF 155 MB.
`qpdf --check` clean; the thead and "Page X of 9587" on 9,586 of 9,586 pages
after the cover, the Total footer on 9,586 of 9,586; of 3,323,699 source
tokens 20,220 are short, all `non-current`/`Non-current` broken after the
hyphen (as D1688); rasters of pages 4,794 and 9,587 correct. The calibration
is now a table of measured single-table points (`financial.py`'s
`SINGLE_A4`, this point added).

At 150,000 rows (7,981 pages, the most main renders) main and D1691 write the
same PDF in 1,850.9 and 1,851.1 G instructions, 138.0 and 138.8 s CPU, 9,020
and 8,712 MB footprint (the edge records out of the model): the 0.256 G a page
at 9,587 pages, against 0.232 at 7,981, is main's own growth, not the change.

## 13. What a render holds at its peak, and what binds the row ceiling (D1702, D1703)

**D1702 (ST41): the cascade's working arenas and `pgen`.** `Render` held the
element list, the matches, their order and the kept matches (`cw` 0/1/7/10)
to the last byte, though nothing reads them once the box tree is built
(D1695). Each host's `render`/`render_to` now marks its document as its own
and gives them back after the box tree (`cw-release-working`, kin); the kept
matches stay when the projection may cascade again (`@container`, a `cq*`
length), since that cascade replays them. Never under `Project`: its caller
may still ask a pseudo-element's winner. `pgen` (21 cells a node, nearly all
nought) is packed once the box tree is built, in every path (`pg-pack`:
`[magic n]`, a cell a node naming its row or nought, a row a node with
generated content); every reader goes through `pg-cell`/`pg-row-count`, which
answer either form, so a margin box's or a law's dense arena reads as before.

**D1703 (ST40 (a)): the base copy.** `fg-windows` and `fg-bands` copied the
whole model each call to apply `fg-content` to the copy -- the text pass's
own `bl-content-inline` on a model nothing writes between the text pass and
the bands, and idempotent (a percentage resolved into its cell is cleared).
D1633 found the copy equal to the model on every flow-path input; a probe
driver (`data/d1703/fgprobe.sh`) that ran the walk on the model in place and
compared every cell before and after, over every tracked test input and the
stress inputs (1,593; the 20 that take the flow path make 58 calls), found it
equal on every call (`data/d1703/fgprobe.txt`). The
walk now runs on the model itself. The probe's five `fg-copy` arenas the
model's length are three now (the frame's, `fg-restore`, a layout per page
geometry, among them), beside table paint's `whole`.

**Measured** (Render path: the drivers with `NOME_RENDER_LAZY=1`, peak
footprint by `/usr/bin/time -l`, two interleaved rounds, main 77c18b48 against
each change; `data/d1702/mem-r1.txt` is D1702 alone, `data/d1703/mem-r2.txt`
both; pages: single 202 / 919, split60 251 / 999, book 96 675). The
footprint is noisy on a loaded macOS machine (freed large regions stay dirty
until reused, §11 of stress-profile), so ranges:

| input | Rust main | Rust D1702+D1703 | Go main | Go D1702+D1703 |
| --- | ---: | ---: | ---: | ---: |
| single, 919 pages | 1,129-1,232 MB (1.23-1.34 a page) | 942-1,109 (1.03-1.21) | 3,001-3,020 (3.27-3.29) | 2,581-2,668 (2.81-2.90) |
| split60, 999 pages | 1,747-2,084 (1.75-2.09) | 1,437-1,484 (1.44-1.49) | 4,517-4,520 (4.52) | 4,413-4,425 (D1702 alone 3,999-4,008) |
| single, 202 pages | 290-322 | 273-286 | 872-910 | 710-829 |
| split60, 251 pages | 406-421 | 336-417 | 1,206-1,270 | 978-980 |
| book 96, 675 pages | 259-298 | 268-271 | 602-613 | 614-619 |

The deterministic measure is Rust's live heap (`bb limits memory-peak`, a
counting allocator): the named-page table report's projection peak a box
added beyond what it keeps is 772 bytes, 2.8 model rows (D1633: 3.3, 911
bytes), and `render`'s peak is 5,434 bytes a table row below the staged
pipeline's, which keeps the cascade's arenas. Instructions (min of two):
within -0.2% to +0.3% everywhere (single 919 Rust 196.81 -> 196.39 G, Go
376.73 -> 376.04; split 999 Rust 280.55 -> 280.20, Go 542.45 -> 542.47; book
96 Rust 33.35 -> 33.40; 60 small documents Rust 7.456 -> 7.450, Go 14.307
-> 14.315); every PDF identical.

**The row ceiling did not move, and why.** The arena ceiling is per arena
(2,147,483,591 cells, `lk-arena-ceiling`), and the widest arena of the
single table is the LIVE layout model itself: 2,292 cells a row by the
probe's growth steps (`bm-stride` 69 cells x 27.6 boxes, 1,906, plus the
table records, 27 cells a table box, 386), 2,304 at its largest -- which is
also what every whole copy measures, since a copy is the model's length.
Removing copies lowers the peak footprint, not the widest arena. The probe at
20,000 rows after D1703 (`data/d1703/arenas.tsv`) lists, widest first, the
arenas a larger ceiling would have to shrink, each with the rows it admits:

| arena | cells a row | rows at the ceiling |
| --- | ---: | ---: |
| the layout model (and the frame's, paint's copies) | 2,304 | 932,067 |
| the named-page raw dense copy (`fg-raw-dense`) and its copy | 1,925 | 1,115,575 |
| the cascade's dense rows before `sv-pack` (`cw-styles`) | 1,490 | 1,441,264 |
| emission's copy (`ep-copy`) | 1,081 | 1,986,571 |
| paint inputs (`tp-paint-inputs`, `pf-box-rows`) | 665 | 3,229,298 |

So about 932,000 rows (about 48,000 A4 pages at the 19.3 rows a page last
measured) stands. 2 million rows needs every row of that table under 1,073
cells a row: the model's box rows packed (an index cell a box, a row a
distinct row, a box's own row on first write) and its table records out of
it, the raw dense copy gone (the intrinsic pass reading the packed raw copy),
the cascade's scratch written per block, and emission's copy windowed.
Packing the live model puts a dependent load on every `bm-at` and on the 159
sites that address a row directly, the hot path D1644 measured at 4.4-5.2%
of instructions for a single such load on table reads; it is ST40 (a)'s
remaining part, not done here. The practical bound today is memory, not the
ceiling: at 1.0-1.2 MB a page (Rust), 48,000 pages are ~50-58 GB.

## 14. Row-cursor checkpoint (D1786, 2026-12-16)

Both standalone commands ran the same single-table workload on the 32 GiB
Apple M1 Pro under macOS 14.6.1, using rustc 1.92.0 and Go 1.21.3.
The default seed is 1607. The existing
`--pages` calibration selects 42,992, 97,715, 193,399 and 386,799 body rows
for the four targets. The table reports the actual PDF page counts.
The engine sources are those of `e88205a87` (D1781/D1782). D1774 landed
during validation. D1775 measured the later packed model through the
single-call Render path in [the bulk generator research note](bulk-generators-spike-2026-12.md).

The eager input has the complete table in the HTML. For the cursor input,
`financial.py --generator-dir` writes the outer HTML, frame, row template
and a CSV export. It writes the CSV incrementally from the same seeded row
iterator that builds the eager HTML and accumulates the footer totals while
writing. The timed cursor reads that file in batches requested by nome.
Fixture preparation is outside the measurements.

Rust uses the packaged CLI with the process-wide counting allocator from
[D1750's live-heap probe](data/d1750/peakphase.rs). This includes the
allocator cost in Rust CPU times. Go uses
[`financial-go.go`](../../bench/stress/financial-go.go), a small command
over the packaged Go SDK that follows the Rust CLI's
Expand → Resolve → Project → EmitTo path and registers a replayable
file cursor. It sets `GOGC=50` and the soft heap target
`GOMEMLIMIT=12GiB` for both Go forms. Both commands use the serial executor.

The host/form order was interleaved and reversed on alternate sizes.
Only one large render ran at a time. CPU is user plus system and footprint
is the peak from `/usr/bin/time -l`. Live heap is the largest sum of
outstanding Rust allocator bytes. MiB is 1,048,576 bytes. A separate
footprint poll stops the render at 18.5 billion bytes and each command
has a wall-time cap. Both Go passes at the largest target were given
up to ten extra wall minutes under the same footprint guard. The first 5,000-target Go eager pass hit the default
300 s engine stage timer. The following Go runs and the larger Rust runs
used `NOME_LIMIT_STAGE_MS=1800000` with the same footprint cap. Completed PDFs
were counted, hashed and deleted immediately. The first 30,312-page PDF
briefly took scratch space above 500 MB during emission. Consumed input
files were removed before the second large PDF accumulated.

To make the inputs for one pair, substitute the target and run.

```sh
scratch=$(mktemp -d)
python3 bench/stress/financial.py --pages 2000 -o "$scratch/eager.html"
python3 bench/stress/financial.py --pages 2000 --generator-dir "$scratch/cursor"
```

Render eager HTML with `nome eager.html -o out.pdf` or
`financial-go eager.html out.pdf`. In the cursor directory, run:

```sh
nome report.html -o out.pdf --generator x-ledger=file:rows.csv \
  --frame frame.html --row-template row.html
financial-go report.html out.pdf .
```

Build `financial-go` with Go 1.21 or newer and the packaged
`github.com/3sln/nome/go` module. The normal `bb cli` gate exercises the
same input preparation and compares the two PDFs byte for byte at 2,000
body rows.

Rust reports the cursor host as eligible for lazy expansion. Both staged
commands still drain the cursor at expansion, so the comparison measures
two input paths and the same ledger layout.

### Measurements

| Target | Host | Input | PDF pages | CPU s | Peak MiB | MiB/page | Rust live MiB |
| ---: | --- | --- | ---: | ---: | ---: | ---: | ---: |
| 2,000 | Rust | eager | 1,977 | 28.11 | 1886.2 | 0.954 | 1710.9 |
| 2,000 | Rust | generator | 1,977 | 29.85 | 1863.6 | 0.943 | 1714.3 |
| 2,000 | Go | eager | 1,977 | 57.68 | 3098.5 | 1.567 | — |
| 2,000 | Go | generator | 1,977 | 58.13 | 3170.1 | 1.603 | — |
| 5,000 | Rust | eager | 4,639 | 77.3 | 3501.7 | 0.755 | 3789.6 |
| 5,000 | Rust | generator | 4,639 | 68.5 | 3583.9 | 0.773 | 3808.9 |
| 5,000 | Go | eager | 4,639 | 114.09 | 6361.3 | 1.371 | — |
| 5,000 | Go | generator | 4,639 | 153.79 | 7110.5 | 1.533 | — |
| 10,000 | Rust | eager | 10,724 | 143.91 | 7050.8 | 0.657 | 7455.9 |
| 10,000 | Rust | generator | 10,724 | 161.6 | 7183.8 | 0.67 | 7493.6 |
| 10,000 | Go | eager | 10,724 | 276.51 | 12288.1 | 1.146 | — |
| 10,000 | Go | generator | 10,724 | 319.86 | 12295.0 | 1.146 | — |
| 20,000 | Rust | eager | 30,312 | 321.53 | 13556.3 | 0.447 | 15204.6 |
| 20,000 | Rust | generator | 30,312 | 305.78 | 13347.0 | 0.44 | 15234.2 |
| 20,000 | Go | eager | — | 689.68 | 17731.1 | — | — |
| 20,000 | Go | generator | — | 750.78 | 17894.6 | — | — |

A dash in the PDF pages column marks an interrupted pass. Its CPU and
footprint record the work through the stop.

The interleaved repeat at the smallest target gave these ranges.

- Rust eager 27.26–28.11 s and 1685.0–1886.2 MiB.
- Rust generator 29.35–29.85 s and 1758.0–1863.6 MiB.
- Go eager 52.55–57.68 s and 3098.5–3148.2 MiB.
- Go generator 52.36–58.13 s and 2949.6–3170.1 MiB.

| Target | PDF pages | SHA-256 shared by the completed passes |
| ---: | ---: | --- |
| 2,000 | 1,977 | `41105df6f405879530a41276e11ecf80d9429a2e3860814c9d2b051a707dffc8` |
| 5,000 | 4,639 | `bffdaf8f864d40e6919fa2bac29f6b5f24931b268fc272cf973350147086a61d` |
| 10,000 | 10,724 | `6503765b8c22b98ce562ada86a79efa6c3c597c9e17fa09036125545d8f16b9d` |
| 20,000 | 30,312 | `d7dc510fbe7b8f2a8ebc2db2aef63fe1bc6adb958134c21f3475891ccf8e4bc6` |

### Footprint and scale

All completed passes at the same row count agree byte for byte. In Rust,
the 30,312-page file took 321.53 s CPU eager and 305.78 s with the cursor.
The peaks were within 210 MiB of each other and the live heaps within
30 MiB. The two ran 3.586 and 3.670 trillion instructions respectively.
At 10,724 pages the corresponding instruction counts were 1.700 and
1.779 trillion in Rust and 3.293 and 3.407 trillion in Go. The figures
describe one loaded-machine checkpoint, with small repeats for the
shortest point.

The two largest Rust points imply 0.332 MiB of additional footprint per
page for eager and 0.315 MiB for the cursor. Linear extrapolation to
50,000 actual pages gives 21.1 GB and 20.5 GB respectively. Go's two
largest completed points in each form project about 53.0 GB eager and
48.0 GB with the cursor at 50,000 actual pages. Both Go runs at the largest
request reached the guard before finishing the PDF. The largest completed Go document was 10,724 pages.
The 50,000-page milestone remains open. This checkpoint shows that a
bounded row source can reproduce the eager document. The staged
rendering path still holds working data that grows with the ledger.

## 15. ST7 on the windowed eager route (D1894, 2026-12-25)

EW2 (D1876, D1884, D1885) windows an eager ledger above
`eager-window-pages` (128) on every native `Render`/`RenderTo` and the CLI;
EW3 (D1882, D1883, D1888, D1889) shrank the whole path. This section
re-runs ST7's workload on main `30ce931c3` through three routes: (a) the
default eager route (windowed), (b) the whole path forced
(`NOME_SETTING_EAGER_WINDOW_PAGES=1000000`, the CLI's
`--setting eager-window-pages=1000000`), and (c) the packaged Rust CLI.

### 15.1 Method

* Probes: D1876's ([data/d1876](data/d1876/)). Rust `Engine::render_to`
  with D1758's counting allocator (peak live requested bytes), Go
  `RenderTo` with `GOGC=20`, `GOMEMLIMIT=12500MiB` and live heap objects
  sampled every 5 ms; built from main's `gen/` and `host/` by
  [data/d1894/build.sh](data/d1894/build.sh). The CLI is staged and built
  as `bb cli` builds it ([buildcli.py](data/d1894/buildcli.py), `cargo build
  --release`), run `--offline`.
* [run.sh](data/d1894/run.sh): one render at a time from a sequential
  [queue](data/d1894/queue.sh); CPU = user + sys, max RSS, peak footprint
  and retired instructions from `/usr/bin/time -l`. Probe PDFs stream
  through a FIFO into [pdfsum.py](data/d1894/pdfsum.py) (SHA-256, bytes,
  page objects) and never reach the disk; the CLI's PDF is summed and
  deleted at once. A watcher kills the run past 12 GB RSS (whole) or 20 GB
  (windowed, whose RSS is mostly freed pages, §15.3); none reached it.
* The machine was loaded (load 5-28, other sessions' gates, an OCR audit
  and Chromium); CPU seconds carry that noise (the 10,724-page whole Rust
  run ran at load 27), retired instructions do not, so ratios below are by
  instructions. No other nome measurement was seen running beside these.
* Raw lines: [data/d1894/measurements.txt](data/d1894/measurements.txt);
  the table is [table.py](data/d1894/table.py)'s. MB = 10^6 bytes, MiB =
  2^20.

### 15.2 Measurements

`--pages P` asks for P pages; the pages column is what the PDF holds
(`financial.py --pages` under-counts a long single table, §11).

| Request | Widths | Host | Route | Pages | CPU s | ms/page | Pages/CPU-s | Instr G/page | Peak live MiB | Live MB/page | Footprint MiB | Max RSS MiB | SHA-256 |
|---:|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| 2,000 | auto | Rust | windowed | 1,977 | 49.8 | 25.2 | 40 | 0.414 | 119.2 | 0.063 | 70 | 372 | `41105df6f4058795` |
| 2,000 | auto | Rust | whole | 1,977 | 22.0 | 11.1 | 90 | 0.183 | 775.8 | 0.411 | 635 | 1,031 | `41105df6f4058795` |
| 2,000 | auto | Go | windowed | 1,977 | 103.2 | 52.2 | 19 | 0.805 | 182.5 | 0.097 | 228 | 287 | `41105df6f4058795` |
| 2,000 | auto | Go | whole | 1,977 | 44.5 | 22.5 | 44 | 0.355 | 958.7 | 0.508 | 1,174 | 1,278 | `41105df6f4058795` |
| 2,000 | auto | CLI | windowed | 1,977 | 50.5 | 25.5 | 39 | 0.419 | — | — | 97 | 402 | `41105df6f4058795` |
| 2,000 | auto | CLI | whole | 1,977 | 23.1 | 11.7 | 85 | 0.184 | — | — | 895 | 1,423 | `41105df6f4058795` |
| 2,000 | fixed | Rust | windowed | 1,946 | 52.1 | 26.8 | 37 | 0.339 | 119.1 | 0.064 | 78 | 351 | `d59529113e8f8371` |
| 2,000 | fixed | Rust | whole | 1,946 | 31.3 | 16.1 | 62 | 0.185 | 775.9 | 0.418 | 639 | 1,064 | `d59529113e8f8371` |
| 2,000 | fixed | Go | windowed | 1,946 | 115.9 | 59.6 | 17 | 0.666 | 186.2 | 0.100 | 218 | 280 | `d59529113e8f8371` |
| 2,000 | fixed | Go | whole | 1,946 | 58.6 | 30.1 | 33 | 0.359 | 956.5 | 0.515 | 1,047 | 1,242 | `d59529113e8f8371` |
| 2,000 | declared | Rust | windowed | 2,046 | 53.5 | 26.1 | 38 | 0.328 | 117.9 | 0.060 | 65 | 448 | `4fbd855ed28bb6b3` |
| 2,000 | declared | Rust | whole | 2,046 | 31.8 | 15.5 | 64 | 0.179 | 812.2 | 0.416 | 672 | 1,118 | `4fbd855ed28bb6b3` |
| 2,000 | declared | Go | windowed | 2,046 | 112.5 | 55.0 | 18 | 0.640 | 164.9 | 0.085 | 220 | 280 | `4fbd855ed28bb6b3` |
| 2,000 | declared | Go | whole | 2,046 | 60.1 | 29.4 | 34 | 0.346 | 1,020.3 | 0.523 | 1,161 | 1,376 | `4fbd855ed28bb6b3` |
| 10,000 | auto | Rust | windowed | 10,724 | 222.4 | 20.7 | 48 | 0.349 | 162.1 | 0.016 | 446 | 2,025 | `6503765b8c22b98c` |
| 10,000 | auto | Rust | whole | 10,724 | 122.9 | 11.5 | 87 | 0.154 | 3,516.2 | 0.344 | 3,203 | 3,799 | `6503765b8c22b98c` |
| 10,000 | auto | Go | windowed | 10,724 | 631.8 | 58.9 | 17 | 0.677 | 266.5 | 0.026 | 322 | 373 | `6503765b8c22b98c` |

Every route of a row count wrote one PDF: windowed = whole = CLI, Rust =
Go, and the auto hashes are D1786's and D1877's (`41105df6…`,
`6503765b…`). D1889's whole path is reproduced (775.8 / 3,516.2 MiB Rust
against its 774.8 / 3,515.2), and D1877's windowed peaks fell with EW3
(Rust 131.9 -> 119.2 and 174.5 -> 162.1, Go 188.6 -> 182.5 and 277.8 ->
266.5).

**Not run** (the reason is the disk, not the engine): the queue stopped at
00:00 when `/` fell to 2 GiB free, and it stayed between 2.3 and 5.2 GiB
for the rest of the session, under the 8 GiB floor every big run checks
(other sessions' use; this worker's own scratch and caches were under
0.5 GB and were cleared). Left: Go whole and the CLI at 10,724 pages;
every route at `--pages 20000` (30,312 pages) and `--pages 50000`; the
known-width forms at 10,000; `--pages 100000`. The queue that runs them is
[queue.sh](data/d1894/queue.sh) over the lines §15.6 lists.

### 15.3 What binds

**Windowed, memory.** The live peak is one window plus the resident
source. Rust's marginal live heap from 1,977 to 10,724 pages is 0.0049
MiB a page and the source grows 0.0051 MiB a page (13.4 -> 60.2 MB), so
the window itself is flat at ~106 MiB and the rest is the source string
(D1877's "streamed source" item). Go's marginal, 0.0096, is two copies of
the source (the probe's `[]byte` and its `string`). Live MB/page is
0.016 (Rust) and 0.026 (Go) at 10,724 pages, under D1760's ~0.1 target by
6x and 4x, and still falling with size.

**Windowed, the Rust allocator (new).** Rust's maximum RSS grows 0.189
MiB a page (372 -> 2,025 MiB) and its peak footprint 0.043 (70 -> 446)
while live bytes grow 0.0049: freed window arenas the system allocator
keeps. RSS counts the pages macOS malloc has marked reusable (reclaimed
without swapping under pressure), the footprint counts what stays dirty.
Go's RSS and footprint stay within 1.4x its live heap (287 -> 373). At
the same marginal rates the Rust process would show ~5,730 MiB RSS and
~1,290 MiB footprint at 30,312 pages and ~14,300 / ~3,240 MiB at ~76,000 -- flat live
data, linear process size. This is the next memory lever for the windowed
route (§15.5).

**Windowed, CPU.** The windowed route costs 2.26-2.27x the whole path's
instructions on the automatic ledger (three reads: measure, count, write)
and 1.83-1.86x with known widths (two reads: count, write) on both hosts.
Rust 20.7-25.2 ms a page (40-48 pages a CPU second), Go 52-60 (17-19).
Per page, the windowed cost falls with size (0.414 -> 0.349 G
instructions from 1,977 to 10,724 pages) because the fixed per-window
work is spread thinner; whole falls too (0.183 -> 0.154).

**Whole, memory.** The forced whole path is what binds the whole route:
Rust 0.313 MiB a page marginal (775.8 -> 3,516.2), Go 0.418 (958.7 here
to D1889's 4,612.3 MiB at 10,724). Rust's RSS grows 0.317 MiB a page (1,031 ->
3,799), so the 12 GB RSS stop (11,444 MiB) is reached near ~35,000 pages:
Rust whole should fit at 30,312 pages (~9,650 MiB live, ~10,000 RSS;
D1814 measured 0.315 MB a page there), Go whole should not (~12,800 MiB
live alone, the stop near ~28,000 pages by live heap and earlier by RSS),
and neither at `--pages 50000`.

### 15.4 Against ST7, D1760 and the perf target

| | ST7 projection (D1607) | Whole today | Windowed today | Target |
|---|---:|---:|---:|---:|
| Instructions a page (Rust, auto) | ~0.56 G | 0.154 G | 0.349 G | — |
| CPU for 30,312 pages (Rust, projected) | ~13 min (20,000 pages) | ~5.8 min | ~10.5 min | 30 s (1k pages/s) |
| Pages a CPU second (Rust) | — | 87-90 | 40-48 | ~1,000 |
| Pages a CPU second (Go) | — | 44 | 17-19 | ~1,000 |
| Live MB a page (Rust / Go, 10,724 pages) | ~6 (D1607) | 0.344 / 0.451 (Go: D1889) | 0.016 / 0.026 | ~0.1 |
| Process MB a page (Rust footprint / RSS, 10,724 pages) | — | 0.313 / 0.371 | 0.044 / 0.198 | ~0.1 |

* **0.1 MB a page**: met by the windowed route's live data (6x under at
  10,724 pages, falling with size) on both hosts and by Rust's footprint;
  missed by Rust's RSS on the windowed route (0.198, ~2x over, allocator
  retention, and growing with size) and by the whole path (3.4-4.5x
  over).
* **1k pages a CPU second (single thread)**: Rust whole is 11-11.5x short,
  Rust windowed 21-25x, Go windowed 53-59x. At ~13 G instructions a CPU
  second (1,646.7 G in 122.9 s), 1 ms a page is ~13 M instructions; the
  whole path runs 154 M, the windowed 349 M.

Projections from the measured marginal rates (estimates, not runs):

| Pages | Route | Rust CPU | Rust live | Rust footprint / RSS | Go CPU | Go live |
|---:|---|---:|---:|---:|---:|---:|
| 30,312 (`--pages 20000`) | windowed | ~630 s | ~258 MiB | ~1,290 / ~5,730 MiB | ~1,790 s | ~455 MiB |
| 30,312 | whole | ~350 s | ~9,650 MiB | ~8,950 / ~10,000 MiB | ~680 s | ~12,800 MiB (over the stop) |
| ~76,000 (`--pages 50000`, 12.8 rows a page) | windowed | ~1,570 s | ~480 MiB | ~3,240 / ~14,300 MiB | ~4,470 s | ~890 MiB |
| ~76,000 | whole | — | ~23,900 MiB (does not fit) | — | — | ~31,800 MiB |

### 15.5 Levers, in order

1. **Held pages for `counter(pages)`** (owner decision 3, EW8's held form,
   eager-windows-plan §11.2): drops the count read -- auto three reads to
   two, known widths two to one. From the ratios above the windowed route
   would fall from 2.26x to ~1.5x whole (auto) and from 1.84x to ~1.0x
   (known widths): ~-33% and ~-45% of windowed CPU, for ~0.017 MB a page
   of held pages.
2. **The window loop's freed arenas (Rust)**: keep each carried and
   per-window arena's capacity from window to window (or give a window
   one region it returns whole) so the system allocator stops spreading
   them over fresh pages; the target is RSS within ~1.5x live, as Go
   already is. Parking lot: "Rust's windowed RSS grows while its live heap
   is flat".
3. **Per-page work** (the 1k pages/s target): whole runs 154 M
   instructions a page against ~13 M for 1 ms; ST7's own next step,
   per-page parallelism, fits the windows -- each write window is a small
   document whose page offset the count pass already knows.
4. **A streamed source** (eager-windows-plan §11.5): the last thing that
   grows the windowed live heap (~5.4 KB a page); needs a reader port.

### 15.6 What is left for ST7

Run with `/` at 8 GiB free or more ([queue.sh](data/d1894/queue.sh), one
job a line): `run l10000-auto go whole`, `run l10000-auto cli win|whole`;
`gen 20000 auto`, then rust win, rust whole, go win, go whole (expected to
reach the 12 GB stop), cli win; `gen 50000 auto`, then rust win, go win,
cli win; the fixed and declared forms at 10,000 (rust win/whole, go win).
Then `--pages 100000` windowed (Rust) if the 50,000 run's ~26 min of CPU
holds. The 30,312-page whole Rust run settles whether whole Rust fits
under 12 GB; the ~76,000-page windowed runs settle the RSS growth of §15.3.

## 16. Rust's windowed RSS: the cause and the fix (D1895, D1896, 2026-12-25)

§15.3 found the Rust process's maximum RSS growing 0.189 MiB a page on the
default eager route while its live heap stayed flat. This section finds
the cause, fixes it and guards it. Probes, scripts and raw lines are in
[data/d1895](data/d1895/). The probe is D1876's Rust probe with a sampler
line after every window (live heap, RSS, footprint, the pages macOS
counts *reusable*, malloc zone statistics), on main `02c630786`. The
ledger is `financial.py --pages 2000` (1,977 pages) and `--pages 10000`
(10,724), one render a process, with the PDF streamed to a FIFO.

### 16.1 The cause

* **The reusable pages are MEDIUM-zone pages.** At the window boundaries of
  a 1,977-page render the live heap is 14-21 MiB. RSS climbs from 113 to
  431 MiB. The footprint stays at 32-54 MiB, and the *reusable* pages
  (freed, `MADV_FREE_REUSABLE`, still counted resident) climb from 66 to
  364. `vmmap` late in the run shows `MALLOC_MEDIUM` 218 MiB plus 1.0 GiB
  of empty medium regions, 344 MiB resident and 5.6 MiB dirty. The large
  zone holds 21 MiB and small/tiny/nano under 10.
* **What fills them:** the window arenas. A size histogram in the counting
  allocator (`peakhist.rs`) counts 93,853 allocations of 32 KiB to 8 MiB
  with 4-byte alignment (Cells), 25.0 GB in all, in one 1,977-page render.
  That is about 2,000 a window step against a window peak of ~106 MiB.
  Byte-aligned allocations (strings, Bytes) are 325 of them, 0.2 GB.
* **Why freed blocks are not reused:** macOS malloc serves medium blocks
  from a magazine per CPU core. The single render thread moves between
  cores on this loaded machine. A window's frees go back to the regions'
  own magazines, and the next window allocates from whichever core it runs
  on. Each magazine ends up keeping a window's worth of pages. The
  libmalloc knobs settle it (main, 1,977 pages, the same bytes):

| Run | Max RSS MiB | Footprint MiB | Live MiB |
|---|---:|---:|---:|
| main | 386.0 | 70.9 | 119.2 |
| `MallocMaxMagazines=1` (tiny/small only) | 488.4 | 87.7 | 119.2 |
| `MallocMediumSpaceEfficient=1` | 337.8 | 70.3 | 119.2 |
| `MallocMaxMediumMagazines=1` | **155.5** | 76.2 | 119.2 |
| `MallocMediumZone=0` (medium sizes to the large zone, mmap) | **147.0** | 122.7 | 119.2 |

  `malloc_zone_pressure_relief` after every window gave back 0 bytes.
  These are not the arenas' growth patterns. The arena pool's bound,
  D1884's held writer and the source string do not cause it either: the
  live heap measures all of those flat.
* **Recycling in the host did not fix it** (`stat1`-`stat7`):
  * A per-thread cache of the dropped large Cells buffers, by power-of-two
    class, taken by growth instead of `realloc`. It cut medium allocations
    93,853 -> 8,700 but left RSS at 344-609 MiB. Released and trimmed
    arenas, and the growth past 16 MiB, leak buffers out of the cache, and
    the misses still reach every magazine.
  * The same cache with exact quarter-octave classes took demand only in
    its own class and kept 1 GiB of the wrong classes: live 1,126 MiB.
  * Taking up to 8x the room gave small arenas big buffers: live 639 MiB.
  
  Any free-and-allocate of window size in the medium range reproduces
  the retention.

### 16.2 The fix (D1895)

A windowed render (EW2's `render_eager`, BG2b-4's `render_windows`) holds
`port::MappedArenas` for its window loop. While it is held, a Cells arena
that grows to 32 KiB or more gets fresh pages straight from the system
(`mmap`, rounded to 16 KiB). It gives them back whole (`munmap`) when it
is dropped, grows again, trims or is released, so no allocator keeps a
window's arenas for the next one. Smaller arenas, and every arena
outside a windowed render, stay the heap `Vec` storage they were. Hosts
without `mmap` (Windows, wasm) keep the heap. A Cells now holds a `Buf`
(a `Vec<i32>`'s parts, or mapped pages) instead of a `Vec<i32>`. Storage
changes only in `grow_to`, `shrink_to_fit` and `release`; the cells and
their order do not, so the output is the same bytes. `port::mapped_bytes`
reports the mapped bytes, now and at their peak, for any measurement
whose heap counter cannot see them. The fix lives in the host because it
is about the platform's allocator. Go, Java and C# grow through a
collector whose heap the next window reuses (Go stayed within 1.4x its
live heap, §15.3).

Measured (Rust probe, 5-20 ms sampler for the joint heap + mapped peak;
D1894's 10,724-page main row for the before):

| Pages | Build | SHA-256 | Max RSS MiB | Footprint MiB | Live MiB (heap / mapped / joint) | RSS / live | CPU s | Instr G |
|---:|---|---|---:|---:|---:|---:|---:|---:|
| 1,977 | main | `41105df6...` | 386.0 | 70.9 | 119.2 / — / 119.2 | 3.24x | 50.6 | 819.2 |
| 1,977 | D1895 | `41105df6...` | 171.2 | 132.5 | 28.7 / 109.7 / 125.5 | 1.36x | 54.7 | 842.2 |
| 10,724 | main (D1894) | `6503765b...` | 2,025 | 446 | 162.1 | 12.5x | 222.4 | 3,743 |
| 10,724 | D1895 | `6503765b...` | 255.1 | 153.8 | 129.2 / 95.8 / 157.2 | 1.62x | 250.7 | 3,849.5 |

* **RSS:** -56% at 1,977 pages and -87% at 10,724. The marginal is
  0.0096 MiB a page (was 0.189), next to a joint-live marginal of 0.0036.
  At the window boundaries of the 10,724-page run RSS levels off, from
  141 to 180 MiB over 430 window steps, while the live heap holds the
  60 MiB source. What remains above live is the heap's own medium use
  (the window and parse strings, ~1 MB each a window step) plus the
  resident source. RSS/live is 1.36x at 1,977 pages and 1.62x at 10,724,
  near the ~1.5x target but a little over it at 10,724.
* **Footprint:** 446 -> 154 MiB at 10,724 pages (0.98x live). At 1,977
  pages it rises 71 -> 133 MiB, because mapped pages are dirty while held
  where the medium zone's were reusable. It is the window's peak and
  stays flat.
* **CPU:** +2.8% instructions on both sizes (a page fault for each fresh
  16 KiB and an `mmap`/`munmap` pair for each large arena, where the
  medium zone reused warm pages).
* **Projected:** at the measured marginal, ~76,000 windowed pages hold
  ~0.9 GB RSS for ~480 MiB live, not ~14 GB (§15.4). Not run: 30,312
  pages (the disk stayed at 2.8-4.3 GiB free).
* **Bytes:** the probe's hashes equal D1894's at both sizes. The four-host
  inventory is in the D1895 row.

### 16.3 The guard (D1896)

`bb limits`' `window-rss` row (`window_rss_scenario` in
`kin/scripts/limits.rs`, Rust) renders ~300- and ~1,200-page ledgers on
the default windowed route, each in a fresh process. Each process reports
the heap's peak (the harness's counting allocator), the mapped arenas'
peak and the maximum resident set. The row fails in two cases:

* RSS grows from the smaller to the larger by more than 1.5x the live
  growth plus 32 MiB;
* the larger's RSS is over 1.5x its live data plus 64 MiB.

The 1,200-page ledger has four times the windows. On this machine:

| Tree | RSS 300 -> 1,200 MiB | Live MiB | Verdict |
|---|---:|---:|---|
| D1895 | 157 -> 158 (also 158 -> 160) | 144 -> 119 | ok (grew 1, at most 32; 1.32x live) |
| `mapped_arenas` never maps (main's storage) | 301 -> 394 | 110 -> 105 | FAIL |

The mutants are in the D1896 row. Allocators that reuse a freed window
(Linux glibc's single arena) pass either way. The no-mapping mutant
stays green on Linux (154 -> 132 MiB, 1.25x live), so the row guards the
hosts whose allocator does not reuse the window (macOS).

## 17. ST7 at 30,312 and 75,758 pages (D1901, 2026-12-25)

This section runs §15.6's queue on main `5dc087cd3` (after D1895's mapped
arenas and D1897's window loop, before D1902's held pages). The ledger
still takes EW2's byte route. The probes are D1894's Go probe and D1895's
Rust probe (counting allocator plus a 20 ms sampler of heap + mapped
arenas, the *live* column). The CLI is built as `bb cli` builds it. One
render ran at a time, each PDF streamed into a hasher or deleted after
hashing. Scripts and raw lines: [data/d1901](data/d1901/) (`build.sh`,
`run.sh`, `queue.sh` over `queue.txt`, `table.py`). The machine was loaded
(load 7-78). Ratios below are by retired instructions.

### 17.1 Measurements

| Request | Host | Route | Pages | CPU s | ms/page | Pages/CPU-s | Instr G/page | Live MiB | Live MB/page | Footprint MiB | Max RSS MiB | RSS MB/page | SHA-256 |
|---:|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| 10,000 | Rust | windowed | 10,724 | 286.1 | 26.7 | 37 | 0.359 | 156.1 | 0.015 | 202 | 244 | 0.024 | `6503765b8c22b98c` |
| 10,000 | Rust | whole | 10,724 | 130.7 | 12.2 | 82 | 0.156 | 3,516.2 | 0.344 | 2,749 | 3,923 | 0.384 | `6503765b8c22b98c` |
| 10,000 | Go | whole | 10,724 | 280.8 | 26.2 | 38 | 0.299 | 4,614.0 | 0.451 | 5,138 | 5,203 | 0.509 | `6503765b8c22b98c` |
| 10,000 | CLI | windowed | 10,724 | 337.8 | 31.5 | 32 | 0.363 | — | — | 154 | 258 | 0.025 | `6503765b8c22b98c` |
| 10,000 | CLI | whole | 10,724 | 141.4 | 13.2 | 76 | 0.156 | — | — | 4,270 | 5,976 | 0.584 | `6503765b8c22b98c` |
| 20,000 | Rust | windowed | 30,312 | 647.0 | 21.3 | 47 | 0.258 | 253.2 | 0.009 | 282 | 297 | 0.010 | `d7dc510fbe7b8f2a` |
| 20,000 | Rust | whole | 30,312 | 271.1 | 8.9 | 112 | 0.114 | 6,979.1 | 0.241 | 5,768 | 7,391 | 0.256 | `d7dc510fbe7b8f2a` |
| 20,000 | Go | windowed | 30,312 | 1,076.8 | 35.5 | 28 | 0.485 | 527.2 | 0.018 | 637 | 678 | 0.023 | `d7dc510fbe7b8f2a` |
| 20,000 | Go | whole | 30,312 | 509.1 | 16.8 | 60 | 0.220 | 8,684.8 | 0.300 | 10,757 | 11,400 | 0.394 | `d7dc510fbe7b8f2a` |
| 20,000 | CLI | windowed | 30,312 | 677.8 | 22.4 | 45 | 0.260 | — | — | 241 | 257 | 0.009 | `d7dc510fbe7b8f2a` |
| 50,000 | Rust | windowed | 75,758 | 1,734.3 | 22.9 | 44 | 0.257 | 626.0 | 0.009 | 661 | 669 | 0.009 | `58114521b20984fd` |
| 50,000 | CLI | windowed | 75,758 | 1,767.8 | 23.3 | 43 | 0.260 | — | — | 630 | 638 | 0.009 | `58114521b20984fd` |

D1894's Go windowed row at 10,724 pages (631.8 s, 266.5 MiB) is the Go
windowed point at that size. Every route that ran at a size wrote one
file: windowed = whole = CLI, Rust = Go. The 30,312-page hash is D1786's
(`d7dc510f…`). The 75,758-page hash is new (`58114521…`, 959,987,446
bytes). No run reached the RSS stop. Go whole at 30,312 pages came within
44 MiB of it (11,400 of 11,444 MiB).

**Pages per row change with the request.** `--pages 10000` writes 193,400
rows on 10,724 pages (18.0 a page), `--pages 20000` 386,800 on 30,312 and
`--pages 50000` 966,998 on 75,758 (12.8 a page). So the per-page columns
fall between 10,724 and 30,312 pages. Per row the cost is flat: Rust
windowed 19.9, 20.2 and 20.2 M instructions a row, and Rust whole 8.6 and
9.0. Memory scales the same way. Ceilings below are by rows, at the larger
sizes' 12.8 rows a page.

### 17.2 What binds

* **Whole path, memory.** Rust RSS grows 0.0179 MiB a row (3,923 -> 7,391
  between 193,400 and 386,800 rows), so the 12 GB stop (11,444 MiB) comes
  near 613,000 rows, **~48,000 pages**. D1894 projected ~35,000 from a
  per-page marginal that mixed the two row densities. Go grows 0.0320 MiB
  a row (5,203 -> 11,400), so its stop is **~30,300 pages**: 30,312 fits
  by 44 MiB (D1894: ~28,000). Neither fits `--pages 50000` (projected RSS: Rust
  ~17,800 MiB, Go ~30,000). Live MB a page at 30,312 pages: 0.241 Rust,
  0.300 Go, 2.4x and 3.0x over 0.1.
* **The CLI's whole path holds more.** When the CLI does not window, it
  renders through the staged path (`expand`, `resolve`, `project`, then
  emit; `host/cli/src/main.rs` `render_once`), not `render_to`. At
  10,724 pages that is 5,976 MiB RSS and 4,270 footprint against the
  probe's 3,923 and 2,749 (+52% / +55%), at the same instructions. D1894
  saw the same at 1,977 pages (1,423 against 1,031). This costs nothing
  on the windowed route. A CLI document that is not windowed (below the
  threshold, or one the windows decline) pays it (parking lot).
* **Windowed, memory: the source.** Rust live is 156.1, 253.2 and 626.0
  MiB at 10,724, 30,312 and 75,758 pages. The sources are 57.4, 115.1 and
  287.9 MiB. At 30,312 and 75,758 pages the joint peak equals the heap's
  own peak: the mapped arenas, which hold each window (85.5 MiB at their
  peak), were empty at that moment. So the peak comes before the window
  loop, at about twice the source plus 23-50 MiB. This is inferred from
  those figures and the code, not traced. `render_eager` builds
  `pl_lower`'s lowercased copy of the whole source next to the source to
  find the document's rows. At 10,724 pages the window (source + ~99
  MiB) is still the larger peak. Above about 25,000 pages the copy is.
  Without it the 75,758-page peak would be about source + window, ~375
  MiB (an estimate). The Go probe holds the source twice itself (`[]byte`
  and `string`), and its 527.2 MiB at 30,312 pages is consistent with three
  copies plus the window (parking lot). Even so, live is 0.009 MB a page (Rust),
  11x under 0.1 and falling.
* **Windowed, process size.** D1895's fix holds at scale: Rust RSS is 297
  MiB at 30,312 pages and 669 MiB at 75,758, 1.07x live (D1895 projected
  ~0.9 GB at ~76,000). The footprint is 661 MiB. The CLI matches the
  probe (638 MiB RSS). Process MB a page is 0.009, 11x under 0.1.
* **Windowed, CPU.** Windowed costs 2.31x whole at 10,724 pages and 2.25x
  at 30,312 (Rust instructions), and 2.20x (Go, 30,312). That is the
  three reads: measure, count, write. Rust 21-23 ms a page (44-47 pages a
  CPU second) and Go 35.5 at the larger sizes. The 75,758-page render
  took 29 min of CPU. D1902 (on main after these runs) drops the count
  read: -32% instructions at 2,000 and 10,724 pages. At the same ratio
  the 75,758-page render would be ~20 min, ~15.6 ms a page.

### 17.3 Against 0.1 MB a page and 1k pages a CPU second

| Pages | Route | Live MB/page (Rust / Go) | RSS MB/page (Rust) | Pages/CPU-s (Rust / Go) | Short of 1k pages/s |
|---:|---|---:|---:|---:|---|
| 10,724 | windowed | 0.015 / 0.026 | 0.024 | 37 / 17 | 27x / 59x |
| 10,724 | whole | 0.344 / 0.451 | 0.384 | 82 / 38 | 12x / 26x |
| 30,312 | windowed | 0.009 / 0.018 | 0.010 | 47 / 28 | 21x / 36x |
| 30,312 | whole | 0.241 / 0.300 | 0.256 | 112 / 60 | 9x / 17x |
| 75,758 | windowed | 0.009 / not run | 0.009 | 44 / not run | 23x |

* **0.1 MB a page:** met by the windowed route at every size, live and
  process, on both hosts (6-11x under). Missed by the whole path
  (2.4-4.5x over), which no longer serves a ledger this size by default.
* **1k pages a CPU second:** missed everywhere. The best single-thread
  route is Rust whole at 30,312 pages, 112 pages a second (9x short). The
  default (windowed) route is 21-27x short on Rust. Held pages (D1902)
  bring that to ~14-18x (estimate). The rest needs per-page work (Rust
  whole runs 114 M instructions a page at 12.8 rows, ~9 M a row) and
  per-window parallelism: every write window already knows its page
  offset.

### 17.4 Not run, and why

The queue stopped at 11:26 when `/` fell to 3 GiB free, under the 8 GiB
floor every run checks. Other sessions filled the disk: this worker's
scratch was under 1 GB and its caches were cleared. `/` then stayed at
3.6-5.7 GiB for an hour. Left, in [queue.txt](data/d1901/queue.txt)'s order:

* Go windowed at 75,758 pages (`--pages 50000`). Projected from the
  measured per-row rates: ~2,700 s CPU (pre-D1902) and ~1.0 GB live.
* The fixed and declared forms at `--pages 10000`: Rust windowed and
  whole, Go windowed.
* `--pages 100000` windowed, Rust and Go (~151,000 pages at 12.8 rows a
  page). Projected for Rust: ~1.2 GB live with the prelude copy, ~3,500 s
  CPU before D1902.

All of them should now run on main after D1902, where the windowed CPU
is lower by the count read.

### 17.5 Levers, in order

1. **Held pages** (D1902, landed): drops the count read, about -32% of
   windowed instructions. Re-measure the windowed rows above on it.
2. **The prelude's lowercased copy** (`pl_lower` in `render_eager`):
   above ~25,000 pages it sets the windowed live peak (about 2x the
   source). A case-folding scan without the copy, or a copy of only the
   head, puts the peak back at source + window: ~-250 MiB at 75,758 pages.
3. **Per-page work and per-window parallelism** for 1k pages a second:
   single-thread Rust is 9x short on the whole path. Windows are
   independent once the offsets are known.
4. **A streamed source**: then live is one window, flat at ~100 MiB.
5. **The CLI's staged whole path**: render through `render_to` when the
   CLI needs nothing the staged path gives (+52% RSS at 10,724 pages
   today).

## 18. The prelude's copy and the CLI's staged path (D1910, D1911, 2026-12-25)

§17.5's levers 2 and 5, on main `ae1813cc` (after D1902's held pages,
D1904-D1907). The probes are §17's: D1895's Rust probe (counting allocator
plus the 20 ms heap + mapped sampler) with three phase marks added in
`render_eager` (the heap's most live bytes before the screen, in it, and in
the window loop), D1894's Go probe, and the CLI built as `bb cli` builds it.
One render at a time, each PDF streamed into a hasher. Scripts and raw
lines: [data/d1910](data/d1910/). The machine was loaded (load 8-32), so the
ratios are by instructions.

### 18.1 The trace: the screen's copy

`render_eager` lowered the whole source into a second buffer (`pl_lower`)
for `pl-document` to find the rows. The phase marks at 30,312 pages (`--pages
20000`, a 115.1 MiB source) on main:

| Phase | Heap peak in the phase MiB | Live at its end MiB |
|---|---:|---:|
| before the screen (the source read) | 116.1 | 116.1 |
| the screen (`pl_lower`, `pl-document`) | **253.8** | 118.2 |
| the window loop and the file | 120.6 | 0.0 |

So D1901's inference holds: the heap's peak is the screen, 137.7 MiB over
the source (the lowered copy grown to 128 MiB of capacity, plus the row
ends), and the loop never comes near it. **The fix (D1910).**
`pl-document` takes the source alone and matches its tags in the source's
ASCII lowering read in place: `pl-match-f` folds a capital in the source
before it compares it with the tag, and every tag is lower case, so each
answer is the one the copy gave. The rows' grammar still reads the source as
it is. The Go host also passes the source's own bytes
(`unsafe.Slice(unsafe.StringData(source), …)`, which kin's Blob reads only)
instead of `[]byte(source)`, a second copy of its own. Java and C# need
their UTF-8 bytes anyway, so they lose only the lowered copy.

### 18.2 Before and after

| Pages | Host | Route | Tree | CPU s | Instr G | Heap peak MiB | Mapped peak MiB | Live (joint) MiB | Max RSS MiB | Footprint MiB | SHA-256 |
|---:|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| 30,312 | Rust | windowed | main | 498.6 | 5,366.3 | 253.8 | 696.6 | 816.2 | 735.9 | 849.1 | `d7dc510fbe7b8f2a` |
| 30,312 | Rust | windowed | D1910 | 489.3 | 5,362.7 | 120.6 | 696.6 | 816.2 | 818.8 | 788.8 | `d7dc510fbe7b8f2a` |
| 75,758 | Rust | windowed | D1910 | 979.9 | 13,408.0 | 296.9 | 1,682.1 | 1,976.4 | 1,971.7 | 1,930.9 | `58114521b20984fd` |
| 30,312 | Go | windowed | main | 776.7 | 10,123.4 | 1,083.2 | — | 1,083.2 | 1,242.0 | 1,320.8 | `d7dc510fbe7b8f2a` |
| 30,312 | Go | windowed | D1910 | 946.1 | 10,172.4 | 942.3 | — | 942.3 | 1,132.3 | 1,175.8 | `d7dc510fbe7b8f2a` |
| 10,724 | CLI | whole | main | 108.8 | 1,675.1 | — | — | — | 6,032.6 | 4,378.7 | `6503765b8c22b98c` |
| 10,724 | CLI | whole | D1911 | 121.7 | 1,687.7 | — | — | — | 4,020.1 | 3,165.1 | `6503765b8c22b98c` |

Every row writes §17's file for its size. The 75,758-page main row was not
run: its heap peak is the screen's, about twice the 287.9 MiB source (§17),
under its window loop's joint peak.

* **The heap peak falls to the source and a window.** -133.2 MiB at
  30,312 pages (253.8 -> 120.6), the screen's phase now its live (118.2).
  At 75,758 pages the heap peaks at 296.9 MiB for a 287.9 MiB source.
  Instructions are -0.07% (the fold against the copy's pass).
* **The joint peak does not move, because since D1902 it is not the
  screen.** D1902's held pages (every page body held for `counter(pages)`
  until the last window) live in the mapped arenas. Those are empty between
  windows until the write pass, then grow in ~1.24x steps to 351.6-360.0 MiB
  at 30,312 pages and 872.9 MiB at 75,758 (window starts; ~0.012 MB a page).
  The mapped peak is about twice that, 696.6 and 1,682.1 MiB: a regrowth or
  the finish holds two copies at once (not traced). So the windowed live peak
  is 816.2 and 1,976.4 MiB (0.027 and 0.026 MB a page). D1901 measured 253.2 and
  626.0 before held pages. Held pages bought -31% instructions (13,408 G
  against D1901's ~19,470 at 75,758 pages, 979.9 s CPU against 1,734.3) for
  3.2x the live peak. That is still 4x under 0.1 MB a page (parking lot).
  RSS and footprint at 30,312 pages moved in opposite directions (+83 /
  -60 MiB) with the same joint peak; neither is traced.
* **Go loses its second copy as well.** Go holds the held pages on its heap
  (no mapped arenas), so its heap peak is the end of the write pass, where
  the `[]byte(source)` copy was still live: 1,083.2 -> 942.3 MiB (-141),
  RSS 1,242.0 -> 1,132.3, footprint 1,320.8 -> 1,175.8, at +0.5%
  instructions (the after run met load 76). D1901's Go windowed peak before
  held pages was 527.2 MiB.

### 18.3 The CLI's whole path (D1911)

The CLI keeps the staged stages for what only they give it: the
missing-glyph, -hyphenation and -segmentation warnings, `--lazy-report` (read
from the document before the projection), and a pack answer that renders
again instead of emitting. What `render_to` had and the CLI lacked was the
document marked as the render's own (`own_as_render`, D1702): the cascade's
working arenas given back once the box tree is built, and the projection's
pages written in batches once there are more than 64 (`pj-batch-reason`'s
`owned`). The
CLI reads nothing of the document after the emit, so it now marks it. At
10,724 pages forced whole (`--setting eager-window-pages=1000000`) RSS falls
from 6,032.6 to 4,020.1 MiB (-33%) and footprint from 4,378.7 to 3,165.1
(-28%), the same file and +0.8% instructions. §17's `render_to` probe held
3,923 / 2,749 at this size; the CLI's remaining +2.5% RSS / +15% footprint
is not traced (its unit test below measures the two equal on the heap).

### 18.4 Guards

* `bb limits` `window-rss` (D1896's two ledgers, ~300 and ~1,200 pages,
  windowed through `render_to` in fresh processes) now also requires the
  heap's peak, the caller's source not counted, to grow by under half what
  the source grew: 2.4 -> 2.7 MiB for 2.1 -> 8.0 MiB. With the Rust host
  lowering a copy again (`src.to_ascii_lowercase()` into `pl_document`) it is
  2.4 -> 8.1 and the row is red.
* `bb cli` runs a CLI unit test, `peak::staged_whole_render_peaks_as_render_to`,
  alone (`--ignored --test-threads=1`) under a counting allocator on a
  300-page ledger forced whole: `render_once`'s staged render must write
  `render_to`'s file and peak at most 1.1x its peak, in both orders: 210.4
  against 209.4 MiB. Without `own_as_render` it is 271.5 against 209.6 (1.30x),
  red.
* `pulltest`'s case laws: an upper-case frame admitted, and an upper-case head
  or rest that `pl-safe` refuses, refused. A fold dropped from the `<tbody>`
  scan, or from `pl-safe-in`, turns `bb unit` red on every host.

## 19. ST7's remaining runs on current main (D1942, 2026-12-29)

This section runs what §17.4 left, and re-measures the Rust windowed route,
on main `db425ff00`. That is after D1902's held pages, D1914's held store,
EW10's cascade batches (D1912) and EW7/EW8 (D1918-D1935). The probes are
§18's: D1910's Rust probe (counting allocator plus the 20 ms heap + mapped
sampler, the *live* column) and D1894's Go probe (`GOGC=20`, live heap
sampled every 5 ms). The scripts are D1914's, and the queue is D1901's with
a 10 GiB disk floor. One render ran at a time, each PDF streamed into a
hasher. RSS stops were 12 GB whole and 20 GB windowed, and no run reached
one. `/` stayed at 166-179 GiB free. Scripts and raw lines are in
[data/d1942](data/d1942/). The machine was loaded (load 5-65 for most runs,
and 400+ during the last Go run), so ratios below are by retired
instructions. Wall times are in the table.

### 19.1 Measurements

| Request | Widths | Host | Route | Pages | CPU s | Wall s | ms/page | Pages/CPU-s | Instr G/page | Live MiB | Live MB/page | Footprint MiB | Max RSS MiB | SHA-256 |
|---:|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| 20,000 | auto | Rust | windowed | 30,312 | 369.1 | 406 | 12.2 | 82 | 0.177 | 683.9 | 0.024 | 684 | 723 | `d7dc510fbe7b8f2a` |
| 50,000 | auto | Rust | windowed | 75,758 | 897.9 | 903 | 11.9 | 84 | 0.177 | 1,672.0 | 0.023 | 1,673 | 1,710 | `58114521b20984fd` |
| 50,000 | auto | Go | windowed | 75,758 | 1,632.6 | 1,718 | 21.6 | 46 | 0.335 | 2,018.1 | 0.028 | 2,473 | 2,543 | `58114521b20984fd` |
| 100,000 | auto | Rust | windowed | 151,503 | 1,882.7 | 5,519 | 12.4 | 80 | 0.179 | 3,471.1 | 0.024 | 3,348 | 2,305 | `a5a4c1badbd05545` |
| 100,000 | auto | Go | windowed | 151,503 | 3,407.3 | 5,298 | 22.5 | 44 | 0.338 | 4,041.6 | 0.028 | 4,624 | 2,469 | `a5a4c1badbd05545` |
| 10,000 | fixed | Rust | windowed | 8,752 | 129.8 | 154 | 14.8 | 67 | 0.206 | 302.4 | 0.036 | 313 | 348 | `2f82140a140fb9bd` |
| 10,000 | fixed | Rust | whole | 8,752 | 130.3 | 156 | 14.9 | 67 | 0.189 | 3,516.3 | 0.421 | 2,775 | 4,246 | `2f82140a140fb9bd` |
| 10,000 | fixed | Go | windowed | 8,752 | 226.5 | 239 | 25.9 | 39 | 0.393 | 381.9 | 0.046 | 466 | 492 | `2f82140a140fb9bd` |
| 10,000 | declared | Rust | windowed (declined, §19.3) | 12,810 | 180.8 | 190 | 14.1 | 71 | 0.177 | 3,670.6 | 0.300 | 3,175 | 4,452 | `90ce1e221b65db7f` |
| 10,000 | declared | Rust | whole | 12,810 | 132.2 | 147 | 10.3 | 97 | 0.135 | 3,670.5 | 0.300 | 2,797 | 4,198 | `90ce1e221b65db7f` |
| 10,000 | declared | Go | windowed (declined) | 12,810 | 297.3 | 330 | 23.2 | 43 | 0.325 | 4,483.7 | 0.367 | 4,946 | 6,163 | `90ce1e221b65db7f` |

**Hashes.** Every route of a size wrote one file. Windowed = whole, Rust = Go.
The 30,312- and 75,758-page hashes are §17's (`d7dc510f…`, D1786's; `58114521…`).
The 151,503-page file is new: `a5a4c1ba…`, 1,930,707,550 bytes, the same from
Rust and Go. The known-width forms have new hashes, because D1930 changed the
declared Description to 25mm and D1931 changed what a cell's `width` means.
No mismatch was found.

**The pages limit.** `--pages 100000` writes 151,503 pages, over the default
`pages` limit (100,000). The first attempts were refused: Go said "the pages
limit is 100000 and this document reached 100053" after 2,943.4 s of CPU.
Rust's probe printed only `ok=false` after 1,340.9 s and 0 bytes. With
`NOME_LIMIT_PAGES=1000000` it completed, so Rust's refusal was inferred to
be the same limit; its error text was not captured. The rows above are the
reruns with the limit raised. This is the limit working as designed, not a
defect. The refusal does come late, though: two thirds of the CPU is spent
before the 100,001st page is made. The raw lines are marked `x-limit-`.

### 19.2 Against the earlier runs

| Pages | Host | Run | CPU s | Instr G | Live MiB | Footprint MiB |
|---:|---|---|---:|---:|---:|---:|
| 30,312 | Rust | D1901 (before held pages) | 647.0 | ~7,820 | 253.2 | 282 |
| 30,312 | Rust | D1914 | 491.1 | 5,352.3 | 683.8 | 683 |
| 30,312 | Rust | **D1942** | 369.1 | 5,376.0 | 683.9 | 684 |
| 75,758 | Rust | D1901 | 1,734.3 | ~19,470 | 626.0 | 661 |
| 75,758 | Rust | D1914 | 1,212.2 | 13,401.1 | 1,682.1 | 1,674 |
| 75,758 | Rust | **D1942** | 897.9 | 13,446.0 | 1,672.0 | 1,673 |

* **EW7, EW8 and EW10 left the ledger where D1914 put it.** The instructions
  are +0.4% / +0.3% and the live peak is the same within 0.6%. CPU seconds
  are lower than D1914's because the load was lower, not because of the code.
  Against D1901, held pages still buy -31% instructions for 2.7x the live
  peak.
* **Per row the cost is flat to 151,503 pages.** Rust windowed spends 13.9,
  13.9 and 14.0 M instructions a row at 386,800, 966,998 and ~1,934,000
  rows (12.8 rows a page). Go spends 26.3 M at 75,758 and 151,503 pages
  (1.89x Rust). On the automatic ledger the windowed route now costs ~1.56x
  D1901's whole path (5,376 G against ~3,455 G at 30,312 pages). D1894
  projected ~1.5x for held pages.
* **Live memory is linear in pages and is the held store.** The Rust
  windowed live peak is 0.023-0.024 MB a page at 30,312, 75,758 and 151,503
  pages: 683.9, 1,672.0 and 3,471.1 MiB. The mapped arenas account for
  2,879.9 MiB of it at 151,503 pages, ~0.020 MB a page, which is the held
  pages kept for `counter(pages)` until the last window. The heap peak is the
  source plus ~21 MiB (596.8 MiB for a 575.9 MiB source). Go holds the
  same on its heap at 0.028 MB a page. That is 4x under 0.1 MB a page, but
  it is no longer flat: at this rate a 1,000,000-page ledger would hold
  ~22 GiB. D1914 already lists the spill (`the held pages on the embedder's
  spill when it gives one`) as the lever.
* **RSS under the live peak at 151,503 pages.** Rust's max RSS (2,305 MiB)
  and Go's (2,469) are below their live peaks (3,471 / 4,042). That run met
  load 38-430 and macOS compressed resident pages. The footprint column,
  which counts compressed memory, is the one to read there: 3,348 / 4,624
  MiB. This is inferred from the two columns and was not traced.

### 19.3 The known-width forms

* **`--widths fixed`: windowed at whole's cost.** Since held pages a fixed
  table is read once, with no measure and no count pass, so windowed is
  1.09x whole's instructions (1,805.7 G against 1,656.0). The CPU seconds
  are equal (129.8 / 130.3) and the live peak is 11.6x lower (302.4 against
  3,516.3 MiB). D1894 measured 1.83-1.86x at ~2,000 pages before held pages,
  and §15.5 projected ~1.0x. Go windowed takes 226.5 s and 381.9 MiB.
* **`--widths declared`: the windows decline at this size (parking lot).**
  The Rust windowed row holds whole's live peak (3,670.6 MiB, no window
  sample lines), and costs 1.31x whole's instructions. That is one declined
  window plus the whole render. Go is the same (4,483.7 MiB). A probe with
  an `eprintln!` at each `eager_decline` ([builddiag.sh](data/d1942/builddiag.sh))
  shows each one at the check after the first window's projection, with
  `pl-reason` 4 (`pl-layout-feedback`), phase 2 and `pl-known` 2 (declared
  widths). That is D1931's `tl-squeezed` decline in `pj-run`: the table is
  squeezed below its max-content width. The windows admit the declared form
  at 200 pages and decline it at 500, 1,000, 2,000 and 10,000. The repeated
  footer's totals grow with the row count: an 11-digit `46,032,033,934` at
  500 pages, against the 10-digit `5,086,002,348` at 200. They outgrow the
  17mm amount columns, so the table's max-content passes the A4 landscape
  page again. With the footer totals replaced by `1`, the 500-page declared
  form windows (10 windows, no decline). So D1930's 25mm Description fits
  only small ledgers. The engine follows D1931's rule here (a squeezed table
  declines). It is the bench form that no longer measures declared widths at
  scale. The fix belongs in `financial.py`: declared widths that hold the
  largest footer total at every size, or a narrower footer. This was not
  changed here (measurement only). D1950 fixed the form (§19.6). It now
  windows at every size measured, and at 10,000 pages at whole's CPU.

### 19.4 Against the targets

| Pages | Route | Live MB/page (Rust / Go) | Pages/CPU-s (Rust / Go) | Short of 1k pages/s |
|---:|---|---:|---:|---|
| 30,312 | windowed | 0.024 / — | 82 / — | 12x |
| 75,758 | windowed | 0.023 / 0.028 | 84 / 46 | 12x / 22x |
| 151,503 | windowed | 0.024 / 0.028 | 80 / 44 | 12x / 23x |
| 8,752 (fixed) | windowed | 0.036 / 0.046 | 67 / 39 | 15x / 26x |

* **0.1 MB a page:** met at every size on both hosts (4x under). Since D1902
  it is linear (the held store), not flat.
* **1k pages a CPU second:** missed by 12x on Rust and 22-23x on Go. The rest
  needs per-page work (~14 M instructions a row, ~180 M a page) and
  per-window parallelism (§17.5 lever 3).

### 19.5 What ST7 has now

ST7's request, `financial.py --pages 20000` and 50,000 after ST1-ST4, has run
on every route of the eager ledger (D1901, D1910, D1914, this section). Both
hosts, windowed and whole where whole fits, the CLI, and one SHA-256 a size.
This section adds `--pages 100000` (151,503 pages) on both hosts and the
known-width forms. Still not run: the owner's 2026-12-15 addition, lazy (BG
generator / declarative shadow host) against eager at 50,000 pages. The DSD
form is not taken by the eager windows: a 500-page `--shadow dsd` ledger
rendered whole, with no window samples and no decline line. Its whole render
at 75,758 pages projects past the 12 GB stop (Rust whole ~17.8 GB, §17.2). It
waits for lazy windows over a shadow host.

### 19.6 Addendum: the declared form fitted to its figures (D1950, 2026-12-29)

§19.3 left `--widths declared` declining above ~200 pages: the Total row's
sums outgrew the 17mm amount columns, the table's max-content passed A4
landscape and D1931's `tl-squeezed` declined the windows. D1950 changes the
generator, not the engine. Scripts and raw lines are in
[data/d1950](data/d1950/).

**The width rule** (`declared_css` in `bench/stress/financial.py`). A nowrap
figure is its cell's min-content, so a figure wider than its column's
`width` widens the column. The generator knows every figure before it writes
the sheet, so it measures them in the sheet's sans-serif, which nome draws
in Arimo (Arial's metrics: a tabular digit 0.556 em, a comma or point 0.278,
a parenthesis 0.333, a percent sign 0.889; Helvetica's and Liberation Sans'
digits are the same).

Three rules follow. Each does nothing where the figures already fit.

* **One amount width.** The ten amount columns share one width: 17mm, or
  their widest body or subtotal figure rounded up to 0.5mm. Only Var % passes
  17mm, at 18.5mm at `--pages 100000`. Its ratio is unbounded where the prior
  year is near zero (`(48026000.0%)`). The width is shared because a rule for
  one column needs `td:nth-child(N)`, and the eager windows' screen
  (`pl-tags` in `kin/pull.kin`) refuses any `:nth` except
  `:nth-child(even)` and `(odd)`. A first version gave Var % its own
  `nth-child` width. Its 100,000-page ledger never reached the `screened`
  mark and rendered whole: 6.4 GB RSS after 646 s of CPU, stopped. A 500-page
  ledger with an inert `td:nth-child(11)` rule added rendered whole too, with
  no window and no decline line.
* **The Total row's font** is the largest tenth of a point, at or under
  7.5pt, at which every total fits that width (`tfoot td { font-size }`). It
  is 6.9pt from 3,000 rows to 500 pages, 6.4pt at 2,000 and 10,000, and 6.2pt
  at 100,000 (13-digit totals such as `7,697,716,484,044`). Wider columns
  could not hold the totals instead. At `--pages 100000` the 13-digit totals
  at 7.5pt would make the table ~298mm, against A4 landscape's 273mm.
* **The cells' side padding** (1.4mm) gives up what the page then lacks, to
  leave 1mm of the page spare. The step is a tenth of a millimetre. On A4 it
  moves only at 100,000 pages, to 1.0mm (an 18.5mm amount width, a 271mm
  table). Letter landscape (255.4mm) was 11mm too narrow for the declared
  form at every size and gets 0.9mm (253.4mm). Its 500-page form declined
  before and now windows (14 windows, windowed = whole, 853 pages).
* Up to 10,000 pages on A4 the table is 266.4mm, as before; only the Total
  row's font changed. The other columns (Account 15mm, Description 25mm,
  Entity 20mm) and every other form are unchanged. `auto`, `fixed`, the split
  and sections variants, `--shadow`, `--generator-dir`, and a declared ledger
  whose totals fit 17mm (300 rows) write the same bytes as before. The
  generator warns on stderr if a declared table still passes its page, or if
  the padding would fall under 0.5mm.

**The decline probe, before and after.** Rust (D1942's builddiag.sh) and Go
(`gobuilddiag.sh`, a line at each `eagerDecline` and each write window), at
the default 128-page windows. "Before" is a163fbbee's generator.

| `--pages` | Before | After: windows (Rust = Go) | After: pages | After: SHA-256, windowed = whole, Rust = Go |
|---:|---|---:|---:|---|
| 200 | windowed (5) | 5 | 259 | `19bfdd5fcb7f1932` |
| 500 | declined: reason 4, phase 2, known 2 | 10 | 596 | `8628cdaae1f4400f` |
| 2,000 | declined: reason 4, phase 2, known 2 (2,555 pages) | 35 | 2,224 | `5b69522304e70107` |
| 10,000 | declined: reason 4, phase 2, known 2 (12,810 pages, `90ce1e221b65db7f`) | 157 | 9,994 | `26ca0ec0c89b10ac` |

No decline after, on either host, and every route of a size wrote one file.
The page counts fall: 10,000 pages asked for 12,810 and now make 9,994. The
likely cause is that the squeezed table gave its wrapping Description less
than its declared 25mm, so descriptions took more lines. That follows from
the layout rule; it was not traced. The 200-page bytes change too, though
that form already windowed: its Total row is now 6.9pt.

**The 10,000-page declared form, windowed against whole** (D1942's run.sh
and probes, load 10-18):

| Host | Route | Pages | CPU s | Wall s | ms/page | Pages/CPU-s | Instr G/page | Live MiB | Live MB/page | Footprint MiB | Max RSS MiB | SHA-256 |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| Rust | windowed | 9,994 | 131.2 | 149 | 13.1 | 76 | 0.187 | 285.8 | 0.030 | 294 | 322 | `26ca0ec0c89b10ac` |
| Rust | whole | 9,994 | 128.6 | 132 | 12.9 | 78 | 0.170 | 3,670.5 | 0.385 | 2,812 | 4,242 | `26ca0ec0c89b10ac` |
| Go | windowed | 9,994 | 236.3 | 290 | 23.6 | 42 | 0.356 | 350.7 | 0.037 | 427 | 470 | `26ca0ec0c89b10ac` |
| Go | whole | 9,994 | 218.3 | 224 | 21.8 | 46 | 0.324 | 4,483.0 | 0.470 | 5,162 | 6,084 | `26ca0ec0c89b10ac` |

* **Windowed is whole's CPU, at a twelfth of its memory.** On Rust windowed
  costs 1.10x whole's instructions (1,868.4 G against 1,703.7) and its live
  peak is 12.8x lower (285.8 against 3,670.5 MiB). Go is the same: 1.10x
  (3,556.9 G against 3,238.3) and 12.8x (350.7 against 4,483.0 MiB). This
  replaces §19.1's declined row, where windowed cost 1.31x whole and held
  whole's peak.
* **Beside the fixed form** (§19.1, 8,752 pages), declared windowed is
  0.187 G instructions a page against 0.206, and 0.030 MB live a page against
  0.036. Both known-width forms now run windowed at whole's CPU.
* Against the targets: 0.030 / 0.037 MB a page is 3x under 0.1 MB a page,
  and 76 / 42 pages a CPU second is 13x / 24x short of 1k.

**At `--pages 100000`** (final rule: 18.5mm amounts, 1.0mm padding, a 6.2pt
Total row), the Rust probe windowed under `NOME_LIMIT_PAGES=1000000`. It
reached `screened` and ran 1,569 windows with no decline line. It wrote
100,368 pages (`d9c029d56f464cb4`, 1,684,195,401 bytes) in 1,314.1 s of CPU
and 18,893.7 G instructions (0.188 G a page, the 10,000-page rate). The live
peak was 2,888.9 MiB (0.030 MB a page; 2,299.8 MiB of it mapped arenas, the
held store), the footprint 2,802 MiB and max RSS 2,844 MiB. The whole route
and Go were not run at this size. Whole held 3.7 GiB at 9,994 pages, and its
peak grows with the document.

## 20. ST44: the shadow-host ledger windowed, lazy against eager at 75,758 pages (D1963, 2026-12-29)

D1962 (eager-windows plan note §37) made the ledger in one declarative shadow
root (`financial.py --shadow dsd`) windowed:

* EW2's byte screen now takes one `<template shadowrootmode="open">` as a
  custom element's first child.
* EW5's census walks the flat tree.
* Every refusal names a reason.

This section measures it on main `1a2b5db56` plus D1962. The probes are §19's:
D1910's Rust probe (counting allocator plus the 20 ms heap + mapped sampler,
the *live* column) and D1894's Go probe (`GOGC=20`, live heap sampled every 5 ms).
Each probe now also prints the render's last decline (`ew_take_decline` /
`ObserveDecline`). The scripts are §19's, with one render at a time and each
PDF streamed into a hasher. The RSS stops were 12 GB whole and 20 GB windowed,
and no run reached one. The machine was loaded (load 9-100), so wall times are
noisy. Scripts and raw lines are in [data/d1963](data/d1963/).

"Lazy" here is the shadow form, a ledger whose table lives in a shadow tree,
which is how a generator's rows arrive (SPEC §2.0.5). "Eager" is the plain
light ledger. Both take EW2's byte route at the default threshold (128):
held pages, no count pass.

### 20.1 Measurements

| Request | Form | Host | Route | Pages | CPU s | Wall s | Pages/CPU-s | Instr G/page | Live MiB | Footprint MiB | Max RSS MiB | Decline | SHA-256 |
|---:|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|---|
| 500 | shadow | Rust | windowed | 449 | 10.7 | 12.0 | 42 | 0.349 | 74.4 | 79 | 100 | none | `e8d2f01a688ce0c0` |
| 500 | shadow | Rust | whole | 449 | 6.8 | 7.0 | 66 | 0.222 | 258.9 | 206 | 438 | none | `e8d2f01a688ce0c0` |
| 500 | shadow | Go | windowed | 449 | 20.1 | 20.5 | 22 | 0.665 | 101.0 | 123 | 148 | none | `e8d2f01a688ce0c0` |
| 500 | shadow | Go | whole | 449 | 12.4 | 12.4 | 36 | 0.425 | 305.9 | 361 | 419 | none | `e8d2f01a688ce0c0` |
| 10,000 | shadow | Rust | windowed | 10,724 | 181.2 | 205 | 59 | 0.248 | 304.3 | 308 | 346 | none | `6503765b8c22b98c` |
| 10,000 | shadow | Rust | whole | 10,724 | 128.0 | 142 | 84 | 0.159 | 3,516.2 | 2,885 | 3,789 | none | `6503765b8c22b98c` |
| 10,000 | plain | Rust | windowed | 10,724 | 177.7 | 187 | 60 | 0.245 | 304.3 | 307 | 345 | none | `6503765b8c22b98c` |
| 10,000 | shadow | Go | windowed | 10,724 | 327.2 | 361 | 33 | 0.468 | 362.6 | 449 | 485 | none | `6503765b8c22b98c` |
| 10,000 | shadow | Go | whole | 10,724 | 225.2 | 254 | 48 | 0.305 | 4,346.4 | 5,328 | 5,499 | none | `6503765b8c22b98c` |
| **50,000** | **shadow** | Rust | windowed | 75,758 | 929.5 | 1,042 | 82 | 0.180 | 1,683.0 | 1,672 | 1,484 | none | `58114521b20984fd` |
| **50,000** | **plain** | Rust | windowed | 75,758 | 912.4 | 1,058 | 83 | 0.178 | 1,682.9 | 1,677 | 1,295 | none | `58114521b20984fd` |
| **50,000** | **shadow** | Go | windowed | 75,758 | 1,623.9 | 1,919 | 47 | 0.340 | 1,992.3 | 2,345 | 2,242 | none | `58114521b20984fd` |
| **50,000** | **plain** | Go | windowed | 75,758 | 1,672.3 | 2,327 | 45 | 0.336 | 2,026.6 | 2,474 | 2,154 | none | `58114521b20984fd` |

**Hashes.** At every size the shadow ledger's file is the light ledger's,
byte for byte, on both hosts, windowed or whole. The rows are in a shadow tree,
but their table and the rules that reach them are the same, so nothing in the
file says where they came from. The 75,758-page hash is §17's and §19's
(`58114521…`). Windowed = whole and Rust = Go at 500 and 10,000 pages. No run
declined.

**Before D1962** the 500-page shadow ledger rendered whole, as D1942 found.
The census saw four units weighing 320 and refused the document without a
reason (§37.1). Its whole render is the "whole" row above: 259 MiB live on
Rust at 449 pages, against 74 MiB windowed. At 10,724 pages it was 3.5 GiB
live on Rust and 4.3 GiB on Go, against 304 and 363 windowed.

### 20.2 ST44

ST44 asked for lazy against eager at `--pages 50000` (75,758 pages). It ran
on both hosts, windowed.

* **The same file.** SHA-256 `58114521b20984fd…`, 959,987,446 bytes.
* **The same cost.**
  * Rust: the shadow form took 929.5 CPU s against 912.4, 1.2% more
    instructions (13,622 G against 13,461; the shadow form's window documents
    each cascade one more sheet and parse one template).
  * Rust's live peak was 1,683 MiB for both forms (0.023 MB a page), within
    0.1 MiB.
  * Go: the shadow form took 1,623.9 CPU s against 1,672.3, but 1.3% more
    instructions (25,768 G against 25,448). Its live peak was 1,992 MiB
    against 2,027 (0.027 MB a page). The CPU order is the load's: the plain
    run had load 30, the shadow run load 10.

D1942 projected the shadow ledger's whole render at this size to ~17.8 GB,
past the 12 GB stop. Windowed, it holds about a tenth of that.

### 20.3 What is left

* The `--shadow expander` form, a host whose shadow root an expander answers,
  is laid out lazily (BG2b) and is a different route. It was not part of
  ST44's request as D1959 put it, and was not run at this size.
* Java and C# have no EW5. They take EW2's byte route for the shadow ledger as
  for the light one (`bb bglazy`'s four-host `dsd` rows). (D1970 ported EW5
  to both, §21.)

## 21. The 10,000-page ledger windowed on Java and C# (D1970, 2026-12-30)

D1970 (eager-windows plan note §40) ported EW5's window loop to the Java and
C# hosts. Both already had EW2's byte route. This section measures
`financial.py --pages 10000` (10,724 pages, the light ledger at its default
widths) on both hosts, three ways:

* **route** is the default configuration, `Engine.renderTo` / `RenderTo`.
  The ledger takes EW2's byte route there, as on Go and Rust (held pages, no
  count pass, §20).
* **loop** forces EW5's window loop over the resident document, at the
  production window (`ewLoopRenderTo` / `EwLoopRenderTo` with `pages` 0, the
  package-private oracle entry `bb eagerwin --loop` uses).
* **whole** is `eager-window-pages` 1000000.

The probes, the script and the raw lines are in [data/d1970](data/d1970/).
Each probe streams its PDF into SHA-256 and runs one render at a time, under
`/usr/bin/time -l`. CPU is user + sys, so Java's includes its GC threads.

The live columns are measured differently on the two hosts, so they are not
comparable with each other or with §20's:

* **Java** (OpenJDK 25, `-Xmx24g`): the most heap
  any collection left in use. Every 20 ms the probe reads each collector's
  last-GC after-usage and sums the pools.
* **C#** (.NET 10.0.400, `ConserveMemory` 7 as `kin/scripts/driver` sets it): the largest
  `GCMemoryInfo.HeapSizeBytes`, sampled every 20 ms.

The machine was loaded (load 18-63), so wall times are noisy.

| Host | Route | Pages | CPU s | Wall s | Pages/CPU-s | Live MiB | Max RSS MiB | Windows | SHA-256 |
|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| Java | route (EW2) | 10,724 | 334.2 | 453 | 32 | 451.8 | 2,117 | — | `6503765b8c22b98c` |
| Java | loop (EW5) | 10,724 | 363.3 | 450 | 30 | 2,785.3 | 7,668 | 168 | `6503765b8c22b98c` |
| Java | whole | 10,724 | 255.6 | 277 | 42 | 4,307.9 | 12,702 | — | `6503765b8c22b98c` |
| C# | route (EW2) | 10,724 | 265.0 | 289 | 40 | 632.3 | 822 | — | `6503765b8c22b98c` |
| C# | loop (EW5) | 10,724 | 317.3 | 444 | 34 | 3,153.9 | 3,074 | 168 | `6503765b8c22b98c` |
| C# | whole | 10,724 | 199.6 | 228 | 54 | 4,691.0 | 5,216 | — | `6503765b8c22b98c` |

**The same file.** All six renders write `6503765b8c22b98c…` (170,594,314
bytes). That is the hash §15, §17 and §20 give for this request on Rust and
Go, windowed and whole.

**Windowed against whole.**

* On the production route (EW2) the ledger holds about a tenth of the whole
  render's live heap: 452 against 4,308 MiB on Java, 632 against 4,691 on C#.
  Both cost about 1.3x the whole render's CPU. §20 has Rust at 304 against
  3,516 MiB (1.39x CPU) and Go at 363 against 4,346 (1.45x).
* Java's max RSS (2,117 against 12,702 MiB) is the heap the JVM chose to
  grow to under `-Xmx24g`, not what it needed.

**EW5's loop, forced onto the ledger, holds the resident document.**

* The loop cut 168 windows, one per 64 pages (`pw-pages`), on both hosts,
  and wrote the same file.
* Its live peak is 2,785 MiB on Java and 3,154 MiB on C#, 65-67% of the
  whole render's. That is the prepared resident document: its parse,
  cascade and computed tables for 10,724 pages of rows, which every window
  shares.
* This is plan note §15's EW10 (the resident's preparation binds), seen
  before on Go and Rust at 2,000 pages (ROADMAP EW5: Rust 667 MiB live
  against 776 whole).
* The ledger never takes this route in production, because EW2's bytes
  admit it first. The row is here to size the loop on these hosts, not as a
  route anyone runs.
* The loop costs 1.4-1.6x the whole render's CPU.

## 22. The declared form with per-column `td:nth-child(N)` widths (D1972, D1973, 2026-12-30)

D1950 (§19.6) gave the ten amount columns one shared width. A rule for one
column needs `td:nth-child(N)`, and EW2's byte screen refused every `:nth`
except `:nth-child(even)` and `(odd)`. D1972 lets the screen take a cell's
structural pseudo-classes. A row's stay refused (eager-windows plan note
§41).

`declared_css` (`bench/stress/financial.py`) now applies D1950's rule per
column. Each amount column is 17mm, or its own widest body or subtotal
figure rounded up to 0.5mm. Each gets a `th:nth-child(N), td:nth-child(N)`
rule, even at 17mm, so every declared ledger exercises the screen's new
path. The Total row's font is the largest tenth of a point at which every
total fits its own column.

At 200, 2,000 and 10,000 pages every column is 17mm, as before. The fonts
(6.9, 6.4, 6.4pt) and padding are unchanged, so the files are D1950's byte
for byte. At 100,000 pages (not run here) only Var % is wider (18.5mm), and
the totals must fit 17mm instead of 18.5mm. The Total font then drops from
6.2pt to 5.7pt and the padding stays 1.4mm.

`financial.py --css RULES` appends rules to the sheet. `bb bglazy` uses it
for its `tr:nth-child(3)` ledger, which must still decline.

Scripts and raw lines are in [data/d1972](data/d1972/). Each probe ran one
render at a time with 128-page windows, on a loaded machine (load 9-52).

### 22.1 Measurements (main e0eaf9088 + D1972 + D1973)

| Pages asked | Host | Form | Pages | CPU s | Instr G | Live MiB | Max RSS MiB | Windows | SHA-256 |
|---:|---|---|---:|---:|---:|---:|---:|---:|---|
| 200 | Rust | windowed | 259 | 3.6 | 55.5 | 59.0 | 75 | 5 | `19bfdd5fcb7f1932` |
| 200 | Rust | whole | 259 | 2.9 | 45.4 | 152.9 | 258 | — | `19bfdd5fcb7f1932` |
| 200 | Go | windowed | 259 | 7.0 | 106.6 | 76.5 | 125 | ✓ | `19bfdd5fcb7f1932` |
| 200 | Go | whole | 259 | 5.5 | 86.6 | 176.8 | 248 | — | `19bfdd5fcb7f1932` |
| 2,000 | Rust | windowed | 2,224 | 28.5 | 431.3 | 121.4 | 155 | 35 | `5b69522304e70107` |
| 2,000 | Rust | whole | 2,224 | 25.9 | 388.6 | 812.7 | 1,082 | — | `5b69522304e70107` |
| 2,000 | Go | windowed | 2,224 | 52.0 | 821.6 | 161.4 | 227 | ✓ | `5b69522304e70107` |
| 2,000 | Go | whole | 2,224 | 48.3 | 739.5 | 1,009.5 | 1,385 | — | `5b69522304e70107` |
| 10,000 | Rust | windowed | 9,994 | 128.8 | 1,925.3 | 265.9 | 323 | 157 | `26ca0ec0c89b10ac` |
| 10,000 | Rust | whole | 9,994 | 130.3 | 1,753.3 | 3,671.1 | 4,287 | — | `26ca0ec0c89b10ac` |
| 10,000 | Go | windowed | 9,994 | 241.8 | 3,668.4 | 351.1 | 482 | ✓ | `26ca0ec0c89b10ac` |
| 10,000 | Go | whole | 9,994 | 226.8 | 3,326.7 | 4,483.9 | 6,131 | — | `26ca0ec0c89b10ac` |

How to read the columns:

* **Live** is Rust's heap plus mapped arenas (`both_peak`) and Go's peak
  heap.
* **Windows** is Rust's window samples. Go's probe does not count windows,
  so its ✓ means "no decline reported, and the live peak a window's". At
  10,000 pages that peak is 351 MiB against whole's 4,484.
* **No render declined.** Rust's seam reported `decline=0` on every run,
  and Go's `ObserveDecline` printed nothing.

**Windowed = whole, Rust = Go.** At each size all four renders write one
file. These are the files D1950 recorded for the shared-width form
(`19bfdd5f…`, `5b695223…`, `26ca0ec0c89b10ac…`). The 200- and 2,000-page
ledgers from main's generator, rendered on this tree, wrote the same files
(`b200`, `b2000` in measurements-before-d1973.txt).

At 10,000 pages the windowed route holds 266 MiB against whole's 3,671 on
Rust (13.8x lower) and 351 against 4,484 on Go (12.8x lower). It costs
1.10x whole's instructions on both hosts. That matches D1950's figures for
the shared-width form: 1.10x, and 61.6 MiB heap on Rust.

### 22.2 The whole render it exposed

With D1972 alone, the 10,000-page ledger's whole render on Rust took
3,296.2 s of CPU (2,765.4 G instructions; D1950's form: 128.6 s). It wrote
the right file. The 2,000-page whole took 114.2 s (now 25.9 s).

The time was in `sibling-index`. ST15's sibling memo gave its four slots in
turn, so each row's cells' `td:nth-child(N)` answers pushed the row's
`tr:nth-child(even)` answer out, and every row walked back over all the
rows before it.

D1973 makes an answer replace a remembered sibling's or cousin's slot
(plan note §41.5). The 10,000-page whole is back to 130.3 s and 1,753 G
instructions, and Go's to 226.8 s, against D1950's 218.3 s.

The windowed renders were never affected: a window's `tbody` holds a few
thousand rows.

The cascade's fresh memo for each range of positions still makes the
first row of each range walk to the `tbody`'s start. That is about 6e7
steps at 193,000 rows, and it predates D1972.

## 23. The batches carry the sibling memo (D1977, 2026-12-30)

§22.2 left one term: the batched cascade (`cw-sheet-range`, EW10/D1912)
made a fresh ST15 sibling memo for every range of 4,096 positions (about
290 ledger rows). The first row of each range then walked back over every
row before it to its `tbody`'s start, and a `:nth-last-child` question walked
back to the start and forward to the end. That is O(rows² / rows a batch).

D1977 keeps each sheet's memo in the batch state `cbs` after its range
(`cw-memo-out`, kin/cascadeloop.kin). The next range of the same pass takes
it up (`cw-memo-in`), but only when its `lo` is the last range's `hi`. A
pass's first range (`lo` 0) starts fresh, and so does `cw-pseudo-batch`'s
re-match. `cw-batch-begin` empties them all. The memo is a cache of the DOM,
and no batch changes the DOM, so no answer changes. The memo also counts the
siblings its walks step over (`sib-memo-steps`, one cell after the four
questions), so the probe and the law can see the walks. The change is in kin
only, and the four hosts get it unchanged (`cbs` is already their argument).

Scripts and raw lines are in [data/d1977](data/d1977/). Each probe ran one
render at a time per host on a loaded machine (load 8-41).

### 23.1 Steps

`stepbuild.sh` builds the Go probe with `cascadeBatched` printing the sum of
`cw-memo-steps` over the sheets. "Before" is this tree with `cw-memo-in`
never carrying (main's fresh memo a range, counted the same way). The
inputs are `financial.py --pages P --widths declared`. The `nth-last` rows
add `--css 'tbody tr:nth-last-child(3n) td:nth-last-child(2) { color:
#000001 }'`, which makes the windows decline.

| Input | Form | Cascades | Elements | Steps before | Steps after | After an element |
|---|---|---:|---:|---:|---:|---:|
| 2,000 | whole | 1 | 601,933 | 3,698,708 | 558,919 | 0.93 |
| 10,000 | whole | 1 | 2,707,631 | 66,527,153 | 2,514,210 | 0.93 |
| 2,000 | windowed | 35 | 649,775 | 709,360 | 602,705 | 0.93 |
| 10,000 | windowed | 156 | 2,888,192 | 3,141,314 | 2,678,962 | 0.93 |
| 2,000 nth-last | whole | 1 | 601,933 | 11,137,703 | 1,719,728 | 2.86 |
| 10,000 nth-last | whole | 1 | 2,707,631 | not run | 7,736,008 | 2.86 |

The whole render's term was 64.0 M steps at 10,000 pages, as D1973
estimated (~6e7), against 3.1 M at 2,000 pages: 20x for 4.5x the
elements, the square. After the fix it is
0.93 steps an element at both sizes. `:nth-last-child` is linear too: 2.86
steps an element at both sizes. Its first row walks forward over the
`tbody` once a pass, not once a range. The 10,000-page nth-last probe was
stopped by the stage limit (300 s, machine load) after its cascade, so it
has a step count and no file.

**The other places a memo starts fresh are linear here.** Each window
cascades its own DOM: 0.93 steps an element over 35 and 156 windows, and
its largest cascade fell from 35,057 to 26,855 steps (a window's few
batches). A cascade that is not batched (`cw-sheet`, under 4,096 elements)
makes one memo a sheet for the whole pass. A re-cascade is a new pass over
the same list, linear like the first. Not measured: `nome.expand`'s `query`
and `closest` (an expander's `ctx.query`) and `nome.svgstyle` answer one
element at a time through the public `matches`, with a fresh memo each. A
`:nth-child` there still walks an element's siblings. No ledger reaches
them.

### 23.2 CPU and instructions (main 6258fe139 against D1977)

The Rust and Go probes are D1972's (`build.sh`, `gobuild.sh`, `run.sh`),
built from main's `gen/` and `host/` and from this tree's, run interleaved
(`qr.sh`, `qg.sh`).

| Pages asked | Host | Form | Pages | CPU s main | CPU s D1977 | Instr G main | Instr G D1977 | SHA-256 |
|---:|---|---|---:|---:|---:|---:|---:|---|
| 2,000 | Rust | whole | 2,224 | 26.7, 26.7 | 25.6, 25.8 | 388.6, 389.0 | 388.6, 388.8 | `5b69522304e70107` |
| 2,000 | Go | whole | 2,224 | 47.1 | 46.3 | 737.5 | 737.5 | `5b69522304e70107` |
| 10,000 | Rust | whole | 9,994 | 130.9 | 121.8 | 1,754.8 | 1,753.7 | `26ca0ec0c89b10ac` |
| 10,000 | Go | whole | 9,994 | 233.8 | 216.0 | 3,337.2 | 3,321.3 | `26ca0ec0c89b10ac` |
| 10,000 | Rust | windowed | 9,994 | 132.7 | 132.8 | 1,928.1 | 1,928.5 | `26ca0ec0c89b10ac` |
| 10,000 | Go | windowed | 9,994 | 240.1 | 239.8 | 3,658.4 | 3,654.6 | `26ca0ec0c89b10ac` |
| 50,000 | Rust | windowed | 49,668 | 663.9 | 656.7 | 9,596.5 | 9,595.2 | `583276ad7a559253` |
| 50,000 | Go | windowed | 49,668 | 1,174.5 | 1,153.8 | 18,167.5 | 18,143.6 | `583276ad7a559253` |

**The bytes did not change.** Main and D1977 write the same file at each
size, and windowed equals whole where both ran: `26ca0ec0…` is D1950's and §22's
10,000-page file. Rust and Go agree.

**At 10,000 pages the term was small.** The 64 M steps cost 1.1 G
instructions on Rust (0.06%) and 15.9 G on Go (0.5%). CPU time is too noisy
at this load to show it; the instruction counts are the measure. But it was
quadratic: at 50,000 pages a whole render would walk about 25 x 64 M =
1.6e9 steps (an estimate from the measured term, not run: a 50,000-page
whole render needs ~20 GB on Rust). Windowed renders never had it, since
each window's DOM holds a few thousand rows: at 50,000 pages they moved
1.3 G (Rust) and 23.9 G (Go) of 9.6 and 18.2 T instructions (0.01% and
0.13%), with the same live peak (Rust 1,400 MiB, Go heap 1,674 MiB).

### 23.3 Gates

Remote run 52739200546, on the tree rebased on cf9b74a74: every gate passed,
with no FAIL in any output (engine, unit, identity, limits, selectors,
cascade, computed, bglazy, `eagerwin:--loop` with 8 of 8 groups, the gates
`bb ci reach` names, ua, driver and check). The inventory
([summary](data/d1977/inventory-summary.json)) found all 1,915 inputs
byte-identical, and the four hosts agree. The law and its mutants are in the
D1977 decisions row.

## 24. The ledger through one slot at 75,758 pages (D2013, 2026-12-30)

`financial.py --shadow slot` keeps the tables light and gives the
`<x-ledger>` a declarative shadow root of one bare `<slot></slot>`: the rows
reach the boxes through a `display: contents` slot, the way a wrapper
component projects light content. Before D2011-D2013 (eager-windows plan
note §53) it rendered whole, refused by the census (48). Now EW2's byte
screen takes it (D2013) and EW5's census looks through the slot (D2011).
Probes and scripts: [data/d2013](data/d2013/), one render at a time, each
PDF streamed into SHA-256, `/usr/bin/time -l`, load 9-40.

`--pages 50000`, 75,758 pages, one file for both forms and for §20's
(`58114521b20984fd`), no decline:

| Form | Host | CPU s | Instr G | Max RSS MiB | Go live heap MiB |
|---|---|---:|---:|---:|---:|
| slot | Rust | 904.8 | 13,555 | 1,461 | |
| light | Rust | 902.5 | 13,376 | 1,463 | |
| slot | Go | 1,628.4 | 25,814 | 1,646 | 2,018 |
| light | Go | 1,630.4 | 25,452 | 1,760 | 2,026 |

The slot costs 1.3% (Rust) and 1.4% (Go) more instructions, §20's DSD
overhead: one more sheet and template in every window document. The CPU
times are within 0.3% and the memory is the same.

`--shadow slotted` adds a `::slotted(table)` rule to the shadow root, which
EW2's screen refuses, so it measures EW5 over the slot. At `--pages 2000`
(same hash for every row, `41105df6f4058795`):

| Build | Host | Route | CPU s | Instr G | Max RSS MiB |
|---|---|---|---:|---:|---:|
| main 567abd873 | Rust | whole (refused 48) | 28.0 | 410 | 1,045 |
| branch | Rust | EW5, 31 windows | 42.2 | 588 | 641 |
| branch | Go | EW5, 31 windows | 73.0 | 1,108 | 794 (live heap 658) |
| branch, light form | Rust | EW2 | 38.3 | 570 | 182 |

EW5 windows it, using 61% of the whole render's RSS and 3.5 times EW2's,
so the 75,758-page form was measured on EW2. EW5's `::slotted` form was not
run at that size.
